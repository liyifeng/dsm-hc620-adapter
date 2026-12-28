package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const socket = "/run/hc620-manager.sock"

type Operation struct {
	Force       bool              `json:"force,omitempty"`
	Serial      string            `json:"serial,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	Action      string            `json:"action"`
	IDs         []string          `json:"ids"`
	User        string            `json:"user"`
	Actor       string            `json:"actor"`
	Names       map[string]string `json:"names,omitempty"`
}
type Result struct {
	ID    string `json:"id"`
	Error string `json:"error,omitempty"`
}
type Job struct {
	ID      string    `json:"id"`
	Action  string    `json:"action"`
	Actor   string    `json:"actor"`
	Started time.Time `json:"started"`
	Done    bool      `json:"done"`
	Results []Result  `json:"results"`
}
type Worker struct {
	mu             sync.Mutex
	lifecycle      sync.Mutex
	jobs           map[string]*Job
	stopping       bool
	quiesced       bool
	starting       bool
	perform        func(Operation, string) error
	record         func(Job)
	grants         grantStore
	verifyPassword func(string, string, string) error
	packageUID     uint32
}

func randomID() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, code int, err error) {
	reply(w, code, map[string]string{"error": err.Error()})
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, 16385))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return fmt.Errorf("invalid JSON")
	}
	return nil
}
func performDisk(op Operation, id string) error {
	allowed, err := workerInventory()
	if err != nil {
		return err
	}
	cfg, err := configs()
	if err != nil {
		return err
	}
	d, err := requireDisk(id, cfg)
	if err != nil {
		if op.Action == "disable" && cfg[id].WWID != "" && !diskPresent(id) {
			return disableDisk(id)
		}
		return err
	}
	info, confirmed := allowed[d.Address]
	if !confirmed || (info.WWID != "" && info.WWID != id) {
		return fmt.Errorf("DSM has not confirmed this disk is unused")
	}
	if op.Action == "format" {
		if info.Serial != op.Serial || !validFormatRequest(op) {
			return fmt.Errorf("disk serial or confirmation mismatch")
		}
		return formatDisk(d, op)
	}
	if op.Action == "enable" {
		return enableDisk(id, op.User, op.Names[id])
	}
	return disableDisk(id)
}

func (s *Worker) run(j *Job, op Operation) {
	perform := s.perform
	if perform == nil {
		perform = performDisk
	}
	// Only one job may change mounts at a time.
	for _, id := range op.IDs {
		err := perform(op, id)
		res := Result{ID: id}
		if err != nil {
			res.Error = err.Error()
		}
		s.mu.Lock()
		j.Results = append(j.Results, res)
		s.mu.Unlock()
	}
	s.mu.Lock()
	snapshot := *j
	snapshot.Done = true
	s.mu.Unlock()
	record := s.record
	if record == nil {
		record = appendLog
	}
	record(snapshot)
	s.mu.Lock()
	j.Done = true
	s.stopping = false
	s.mu.Unlock()
}
func appendLog(j Job) {
	b, err := json.Marshal(j)
	if err != nil {
		return
	}
	f, err := os.OpenFile(stateDir+"/operations.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		log.Print(err)
		return
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	if err != nil {
		log.Print(err)
	}
}
func logs() []Job {
	out := []Job{}
	f, err := os.Open(stateDir + "/operations.jsonl")
	if err != nil {
		return out
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 4096), 1024*1024)
	for scan.Scan() {
		var j Job
		if json.Unmarshal(scan.Bytes(), &j) == nil {
			out = append(out, j)
		}
		if len(out) > 100 {
			out = out[1:]
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

type peerKey struct{}

func (s *Worker) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/package-"):
			uid, ok := r.Context().Value(peerKey{}).(uint32)
			if !ok || (uid != 0 && (s.packageUID == 0 || uid != s.packageUID)) {
				failure(w, 403, fmt.Errorf("package account required"))
				return
			}
			s.lifecycle.Lock()
			defer s.lifecycle.Unlock()
			switch r.URL.Path {
			case "/package-status":
				s.mu.Lock()
				active := !s.quiesced
				s.mu.Unlock()
				if !active {
					failure(w, 503, fmt.Errorf("package stopped"))
					return
				}
			case "/package-stop":
				s.mu.Lock()
				if s.quiesced {
					s.mu.Unlock()
					if err := os.WriteFile(stateDir+"/paused", []byte("stopped\n"), 0600); err != nil {
						failure(w, 500, err)
						return
					}
					break
				}
				if s.stopping {
					s.mu.Unlock()
					failure(w, 409, fmt.Errorf("operation in progress"))
					return
				}
				s.stopping = true
				s.mu.Unlock()
				if err := quiesce(); err != nil {
					s.mu.Lock()
					s.stopping = false
					s.mu.Unlock()
					failure(w, 409, err)
					return
				}
				s.mu.Lock()
				s.quiesced = true
				s.mu.Unlock()
				if err := os.WriteFile(stateDir+"/paused", []byte("stopped\n"), 0600); err != nil {
					failure(w, 500, err)
					return
				}
			case "/package-start":
				s.mu.Lock()
				if !s.quiesced {
					s.mu.Unlock()
					reply(w, 200, map[string]bool{"ok": true})
					return
				}
				if s.starting {
					s.mu.Unlock()
					failure(w, 409, fmt.Errorf("start in progress"))
					return
				}
				s.starting = true
				s.mu.Unlock()
				if err := os.Remove(stateDir + "/paused"); err != nil && !os.IsNotExist(err) {
					s.mu.Lock()
					s.starting = false
					s.mu.Unlock()
					failure(w, 500, err)
					return
				}
				if err := restore(); err != nil {
					log.Printf("restore: %v", err)
				}
				s.mu.Lock()
				s.starting = false
				s.stopping = false
				s.quiesced = false
				s.mu.Unlock()
			default:
				failure(w, 404, fmt.Errorf("not found"))
				return
			}
			reply(w, 200, map[string]bool{"ok": true})
		case r.Method == "POST" && r.URL.Path == "/ready":
			uid, ok := r.Context().Value(peerKey{}).(uint32)
			if !ok || uid != 0 {
				failure(w, 403, fmt.Errorf("root required"))
				return
			}
			tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", "/run/hc620-manager-web.sock")
			}}
			defer tr.CloseIdleConnections()
			resp, err := (&http.Client{Transport: tr, Timeout: 3 * time.Second}).Get("http://localhost/")
			if err != nil {
				failure(w, 503, err)
				return
			}
			resp.Body.Close()
			if resp.StatusCode != 200 {
				failure(w, 503, fmt.Errorf("gateway not ready"))
				return
			}
			reply(w, 200, map[string]bool{"ok": true})
		case r.Method == "GET" && (r.URL.Path == "/disks" || r.URL.Path == "/names"):
			allowed, err := workerInventory()
			if err != nil {
				failure(w, 503, err)
				return
			}
			cfg, err := configs()
			if err != nil {
				failure(w, 500, err)
				return
			}
			replyDisks(w, cfg, allowed, r)
		case r.Method == "GET" && r.URL.Path == "/logs":
			reply(w, 200, logs())
		case r.Method == "POST" && r.URL.Path == "/authorize-ssh":
			var body struct{ User, Password, OTP string }
			if decode(r, &body) != nil || !validUser.MatchString(body.User) || body.Password == "" || r.Header.Get("X-HC620-Session") == "" {
				failure(w, 400, fmt.Errorf("invalid authorization request"))
				return
			}
			if !s.grants.permitAttempt(body.User, time.Now()) {
				failure(w, 429, fmt.Errorf("try again later"))
				return
			}
			var err error
			if s.verifyPassword == nil {
				client, authErr := openAdminSSH(body.User, body.Password, body.OTP)
				if authErr == nil {
					client.Close()
				}
				err = authErr
			} else {
				err = s.verifyPassword(body.User, body.Password, body.OTP)
			}
			body.Password, body.OTP = "", ""
			if err != nil {
				authFailure(w, err, 401, fmt.Errorf("administrator verification failed"))
				return
			}
			s.grants.clearAttempts(body.User)
			token, expires, err := s.grants.issue(body.User, r.Header.Get("X-HC620-Session"), time.Now())
			if err != nil {
				failure(w, 503, err)
				return
			}
			reply(w, 200, map[string]any{"grant": token, "expires": expires})
		case r.Method == "GET" && r.URL.Path == "/jobs":
			s.mu.Lock()
			jobs := make([]Job, 0, len(s.jobs))
			for _, job := range s.jobs {
				jobs = append(jobs, *job)
			}
			s.mu.Unlock()
			sort.Slice(jobs, func(i, j int) bool { return jobs[i].Started.After(jobs[j].Started) })
			reply(w, 200, jobs)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/jobs/"):
			s.mu.Lock()
			defer s.mu.Unlock()
			j := s.jobs[strings.TrimPrefix(r.URL.Path, "/jobs/")]
			if j == nil {
				failure(w, 404, fmt.Errorf("job not found"))
				return
			}
			reply(w, 200, j)
		case r.Method == "POST" && r.URL.Path == "/operations":
			var op Operation
			if err := decode(r, &op); err != nil {
				failure(w, 400, err)
				return
			}
			validAction := op.Action == "enable" || op.Action == "disable" || validFormatRequest(op)
			if !validAction || (op.Force && op.Action != "format") || len(op.IDs) == 0 || len(op.IDs) > 64 ||
				!validUser.MatchString(op.Actor) || (op.Action == "enable" && !validUser.MatchString(op.User)) {
				failure(w, 400, fmt.Errorf("invalid operation"))
				return
			}
			seen := map[string]bool{}
			for _, id := range op.IDs {
				if !validID.MatchString(id) || seen[id] {
					failure(w, 400, fmt.Errorf("invalid or duplicate WWID"))
					return
				}
				seen[id] = true
			}
			names := map[string]bool{}
			for id, name := range op.Names {
				if name != "" && names[strings.ToLower(name)] {
					failure(w, 400, fmt.Errorf("duplicate mount directory"))
					return
				}
				names[strings.ToLower(name)] = true
				if !seen[id] || (name != "" && !validName(name)) {
					failure(w, 400, fmt.Errorf("invalid mount directory"))
					return
				}
			}
			if !s.grants.valid(r.Header.Get("X-Operation-Grant"), op.Actor, r.Header.Get("X-HC620-Session"), time.Now()) {
				failure(w, 403, fmt.Errorf("administrator verification required"))
				return
			}
			s.mu.Lock()
			if s.stopping {
				s.mu.Unlock()
				failure(w, 409, fmt.Errorf("another operation is running"))
				return
			}
			s.stopping = true
			j := &Job{ID: randomID(), Action: op.Action, Actor: op.Actor, Started: time.Now(), Results: []Result{}}
			if len(s.jobs) > 100 {
				for id := range s.jobs {
					delete(s.jobs, id)
					break
				}
			}
			s.jobs[j.ID] = j
			reply(w, 202, j)
			s.mu.Unlock()
			go s.run(j, op)
		case r.Method == "POST" && r.URL.Path == "/quiesce":
			uid, ok := r.Context().Value(peerKey{}).(uint32)
			if !ok || uid != 0 {
				failure(w, 403, fmt.Errorf("root required"))
				return
			}
			s.mu.Lock()
			if s.quiesced {
				s.mu.Unlock()
				reply(w, 200, map[string]bool{"ok": true})
				return
			}
			if s.stopping {
				s.mu.Unlock()
				failure(w, 409, fmt.Errorf("operation in progress"))
				return
			}
			s.stopping = true
			s.mu.Unlock()
			if err := quiesce(); err != nil {
				s.mu.Lock()
				s.stopping = false
				s.mu.Unlock()
				failure(w, 409, err)
				return
			}
			s.mu.Lock()
			s.quiesced = true
			s.mu.Unlock()
			reply(w, 200, map[string]bool{"ok": true})
		default:
			failure(w, 404, fmt.Errorf("not found"))
		}
	})
}
func serve() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("root required")
	}
	if err := os.MkdirAll(volumeDir, 0700); err != nil {
		return err
	}
	account, err := user.Lookup("HC620Manager")
	if err != nil {
		return err
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil || uid == 0 {
		return fmt.Errorf("invalid package uid")
	}
	gid, err := strconv.Atoi(account.Gid)
	if err != nil {
		return err
	}
	if err = os.Remove(socket); err != nil && !os.IsNotExist(err) {
		return err
	}
	ln, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer ln.Close()
	defer os.Remove(socket)
	if err = os.Chown(socket, uid, gid); err != nil {
		return err
	}
	if err = os.Chmod(socket, 0600); err != nil {
		return err
	}
	s := &Worker{jobs: map[string]*Job{}, packageUID: uint32(uid)}
	if _, e := os.Stat(stateDir + "/paused"); e == nil {
		s.quiesced, s.stopping = true, true
	} else if !os.IsNotExist(e) {
		return e
	} else if err = restore(); err != nil {
		log.Printf("restore: %v", err)
	}
	// The DSM CGI connects to the unprivileged gateway over this socket.
	webSocket := "/run/hc620-manager-web.sock"
	if err = os.Remove(webSocket); err != nil && !os.IsNotExist(err) {
		return err
	}
	webListener, err := net.Listen("unix", webSocket)
	if err != nil {
		return err
	}
	defer webListener.Close()
	defer os.Remove(webSocket)
	if err = os.Chown(webSocket, uid, gid); err != nil {
		return err
	}
	if err = os.Chmod(webSocket, 0600); err != nil {
		return err
	}
	if err = os.WriteFile(webMarker, []byte(workerProtocol+"\n"), 0644); err != nil {
		return err
	}
	defer os.Remove(webMarker)
	webFile, err := webListener.(*net.UnixListener).File()
	if err != nil {
		return err
	}
	defer webFile.Close()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(exe, "gateway")
	child.ExtraFiles = []*os.File{webFile}
	child.SysProcAttr = childCredential(uint32(uid), uint32(gid))
	child.Stdout = os.Stdout
	child.Stderr = os.Stderr
	if err = child.Start(); err != nil {
		return err
	}
	server := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			if uid, ok := peerUID(c); ok {
				return context.WithValue(ctx, peerKey{}, uid)
			}
			return ctx
		}}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	go func() {
		err := server.Serve(ln)
		if err != nil && err != http.ErrServerClosed {
			log.Print(err)
		}
	}()
	err = <-done
	_ = server.Close()
	if err == nil {
		return fmt.Errorf("gateway exited")
	}
	return err
}
func rootRequest(path string) error {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer tr.CloseIdleConnections()
	timeout := 10 * time.Minute
	if path == "/package-status" {
		timeout = 3 * time.Second
	}
	client := &http.Client{Transport: tr, Timeout: timeout}
	resp, err := client.Post("http://localhost"+path, "application/json", strings.NewReader("{}"))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s: %s", resp.Status, string(b))
	}
	return nil
}

func replyDisks(w http.ResponseWriter, cfg map[string]Volume, allowed map[string]diskInfo, r *http.Request) {
	ds, err := inventory(cfg)
	if err != nil {
		failure(w, 500, err)
		return
	}
	replyInventory(w, cfg, allowed, r, ds)
}

func replyInventory(w http.ResponseWriter, cfg map[string]Volume, allowed map[string]diskInfo, r *http.Request, ds []Disk) {
	filtered := []Disk{}
	for _, d := range ds {
		if info, confirmed := allowed[d.Address]; confirmed && (info.WWID == "" || info.WWID == d.WWID) {
			d.Serial = info.Serial
			if d.State == "available" && r.URL.Path == "/disks" {
				d.Layout = "read_error"
				withDiskReader(d, func(g geometry, read blockReader) {
					d.Bytes = g.zones * zoneBytes
					d.Layout, d.Fingerprint, d.Filesystem = g.classifyLayout(read)
				})
				if d.Layout == "foreign" && d.Filesystem == "" {
					d.Filesystem = probeFilesystem(d)
				}
				if d.Fingerprint != "" && (!formatSerial.MatchString(d.Serial) || scsiSerial(scsiPath(d)) != d.Serial) {
					d.Layout, d.Fingerprint = "unknown", ""
				}
			}
			d.Slot, d.DSMID = info.Slot, info.ID
			if d.Bytes == 0 {
				d.Bytes = info.Bytes
			}
			if d.State == "mounted" {
				v := cfg[d.WWID]
				info, e := command("synoshare", "--get", v.Name)
				if e != nil || !ownedShare(info, v) {
					d.State = "attention"
				}
			}
			filtered = append(filtered, d)
		}
	}
	for id, v := range cfg {
		if !diskPresent(id) {
			filtered = append(filtered, Disk{WWID: id, Address: "—", Name: v.Name, State: "offline"})
		}
	}
	if r.URL.Path == "/names" || r.URL.Path == "/api/preview/names" {
		reply(w, 200, suggestNames(filtered, cfg, r.Header.Get("X-HC620-Selection"), r.URL.Path == "/names"))
		return
	}
	reply(w, 200, filtered)
}
