package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var webFiles embed.FS

type session struct {
	User         string
	SID          string
	CSRF         string
	Expires      time.Time
	Grant        string
	GrantExpires time.Time
}
type gatewayState struct {
	sync.Mutex
	sessions   map[string]session
	attempts   map[string][]time.Time
	client     *http.Client
	adminCheck func(string) bool
	bootstrap  bool
}

func legacyInstalled() bool {
	_, err := os.Stat("/usr/local/etc/hc620-sa6400.installer")
	return err == nil || !os.IsNotExist(err)
}

func (g *gatewayState) current(r *http.Request) (session, bool) {
	cookie, err := r.Cookie(sessionCookieName(r))
	if err != nil {
		return session{}, false
	}
	g.Lock()
	defer g.Unlock()
	s, ok := g.sessions[cookie.Value]
	if !ok || time.Now().After(s.Expires) {
		delete(g.sessions, cookie.Value)
		return session{}, false
	}
	if s.Grant != "" && !time.Now().Before(s.GrantExpires) {
		s.Grant = ""
		s.GrantExpires = time.Time{}
		g.sessions[cookie.Value] = s
	}
	check := g.adminCheck
	if check == nil {
		check = localAdmin
	}
	if !check(s.User) {
		delete(g.sessions, cookie.Value)
		go logoutDSM(s.SID)
		return session{}, false
	}
	return s, true
}
func requestScheme(r *http.Request) string {
	if r.Header.Get("X-HC620-Scheme") == "http" {
		return "http"
	}
	return "https"
}
func sessionCookieName(r *http.Request) string {
	if requestScheme(r) == "http" {
		return "hc620-session"
	}
	return "__Host-hc620"
}
func sameOrigin(r *http.Request) bool {
	return r.Header.Get("Origin") == requestScheme(r)+"://"+r.Host && r.Header.Get("Sec-Fetch-Site") != "cross-site"
}
func (g *gatewayState) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if r.URL.Path == "/api/login" && r.Method == "POST" {
		if !sameOrigin(r) {
			failure(w, 403, fmt.Errorf("invalid origin"))
			return
		}
		host, _, _ := net.SplitHostPort(r.Header.Get("X-HC620-Client"))
		g.Lock()
		now := time.Now()
		recent := []time.Time{}
		for _, t := range g.attempts[host] {
			if now.Sub(t) < time.Minute {
				recent = append(recent, t)
			}
		}
		if len(recent) >= 5 {
			g.Unlock()
			failure(w, 429, fmt.Errorf("try again later"))
			return
		}
		g.attempts[host] = append(recent, now)
		g.Unlock()
		var body struct{ User, Password, OTP string }
		if decode(r, &body) != nil {
			failure(w, 400, fmt.Errorf("invalid login"))
			return
		}
		sid, err := loginDSM(body.User, body.Password, body.OTP)
		if err != nil {
			authFailure(w, err, 401, fmt.Errorf("DSM login failed or administrator access required"))
			return
		}
		token := randomID()
		s := session{User: body.User, SID: sid, CSRF: randomID(), Expires: now.Add(30 * time.Minute)}
		g.Lock()
		if len(g.sessions) >= 128 {
			g.Unlock()
			logoutDSM(sid)
			failure(w, 503, fmt.Errorf("session limit reached"))
			return
		}
		g.sessions[token] = s
		delete(g.attempts, host)
		g.Unlock()
		http.SetCookie(w, &http.Cookie{Name: sessionCookieName(r), Value: token, Path: "/", Secure: requestScheme(r) == "https", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 1800})
		reply(w, 200, map[string]any{"user": s.User, "csrf": s.CSRF, "legacy": legacyInstalled(), "grantExpires": s.GrantExpires})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s, ok := g.current(r)
		if !ok {
			failure(w, 401, fmt.Errorf("login required"))
			return
		}
		if r.URL.Path == "/api/session" && r.Method == "GET" {
			reply(w, 200, map[string]any{"user": s.User, "csrf": s.CSRF, "legacy": legacyInstalled(), "grantExpires": s.GrantExpires})
			return
		}
		if r.Method == "POST" && (!sameOrigin(r) || r.Header.Get("X-CSRF-Token") != s.CSRF) {
			failure(w, 403, fmt.Errorf("invalid request token"))
			return
		}
		if r.URL.Path == "/api/logout" && r.Method == "POST" {
			cookie, _ := r.Cookie(sessionCookieName(r))
			g.Lock()
			delete(g.sessions, cookie.Value)
			g.Unlock()
			logoutDSM(s.SID)
			http.SetCookie(w, &http.Cookie{Name: sessionCookieName(r), Path: "/", Secure: requestScheme(r) == "https", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
			reply(w, 200, map[string]bool{"ok": true})
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api")
		if g.bootstrap && rootRequest("/package-status") != nil {
			// Jobs live only in worker memory. A stopped worker has no resumable jobs.
			if path == "/jobs" && r.Method == "GET" {
				state, _ := command("systemctl", "is-active", mainUnit)
				if state == "inactive" || state == "failed" || state == "unknown" {
					reply(w, 200, []Job{})
					return
				}
			}
			if (path == "/disks" || path == "/names") && r.Method == "GET" {
				allowed, err := dsmAllowed(s.SID)
				if err != nil {
					failure(w, 503, err)
					return
				}
				r.URL.Path = path
				replyDisks(w, nil, allowed, r)
			} else {
				failure(w, 503, fmt.Errorf("service stopped"))
			}
			return
		}
		var body io.Reader
		switch {
		case r.Method == "POST" && path == "/authorize":
			var credentials struct{ Password, OTP string }
			if decode(r, &credentials) != nil || credentials.Password == "" {
				failure(w, 400, fmt.Errorf("invalid authorization request"))
				return
			}
			b, _ := json.Marshal(map[string]string{"User": s.User, "Password": credentials.Password, "OTP": credentials.OTP})
			credentials.Password, credentials.OTP = "", ""
			body = bytes.NewReader(b)
		case r.Method == "GET" && (path == "/disks" || path == "/names" || path == "/logs" || path == "/jobs" || strings.HasPrefix(path, "/jobs/") && validID.MatchString(strings.TrimPrefix(path, "/jobs/"))):
		case r.Method == "POST" && path == "/operations":
			var op Operation
			if err := decode(r, &op); err != nil {
				failure(w, 400, err)
				return
			}
			op.Actor = s.User
			b, _ := json.Marshal(op)
			body = bytes.NewReader(b)
		default:
			failure(w, 404, fmt.Errorf("not found"))
			return
		}
		req, err := http.NewRequest(r.Method, "http://localhost"+path, body)
		if err != nil {
			failure(w, 400, err)
			return
		}
		req.Header.Set("X-DSM-SID", s.SID)
		if path == "/names" {
			req.Header.Set("X-HC620-Selection", r.Header.Get("X-HC620-Selection"))
		}
		req.Header.Set("X-Operation-Grant", s.Grant)
		req.Header.Set("Content-Type", "application/json")
		resp, err := g.client.Do(req)
		if err != nil {
			failure(w, 503, fmt.Errorf("worker unavailable"))
			return
		}
		defer resp.Body.Close()
		if path == "/authorize" && resp.StatusCode == 200 {
			var result struct {
				Grant   string    `json:"grant"`
				Expires time.Time `json:"expires"`
			}
			if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result) != nil || result.Grant == "" {
				failure(w, 503, fmt.Errorf("invalid authorization response"))
				return
			}
			cookie, _ := r.Cookie(sessionCookieName(r))
			g.Lock()
			current, ok := g.sessions[cookie.Value]
			if ok && current.SID == s.SID {
				current.Grant = result.Grant
				current.GrantExpires = result.Expires
				g.sessions[cookie.Value] = current
				sessionID, token := cookie.Value, result.Grant
				time.AfterFunc(time.Until(result.Expires), func() {
					g.Lock()
					defer g.Unlock()
					if saved, exists := g.sessions[sessionID]; exists && saved.Grant == token {
						saved.Grant = ""
						saved.GrantExpires = time.Time{}
						g.sessions[sessionID] = saved
					}
				})
			}
			g.Unlock()
			reply(w, 200, map[string]any{"expires": result.Expires})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, io.LimitReader(resp.Body, 16*1024*1024))
		return
	}
	files, _ := fs.Sub(webFiles, "web")
	http.FileServer(http.FS(files)).ServeHTTP(w, r)
}
func gateway() error {
	file := os.NewFile(3, "gateway-listener")
	if file == nil {
		return fmt.Errorf("missing gateway listener")
	}
	listener, err := net.FileListener(file)
	file.Close()
	if err != nil {
		return err
	}
	defer listener.Close()
	g := newGateway()
	server := &http.Server{Handler: http.HandlerFunc(g.handle), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second,
		ErrorLog: log.New(os.Stderr, "gateway: ", log.LstdFlags)}
	return server.Serve(listener)
}

func newGateway() *gatewayState {
	tr := &http.Transport{DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
		return net.Dial("unix", socket)
	}}
	g := &gatewayState{sessions: map[string]session{}, attempts: map[string][]time.Time{},
		client: &http.Client{Transport: tr, Timeout: 30 * time.Second}}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			var expired []string
			g.Lock()
			now := time.Now()
			for token, s := range g.sessions {
				if now.After(s.Expires) {
					expired = append(expired, s.SID)
					delete(g.sessions, token)
				}
			}
			for host, times := range g.attempts {
				if len(times) == 0 || now.Sub(times[len(times)-1]) > time.Minute {
					delete(g.attempts, host)
				}
			}
			g.Unlock()
			for _, sid := range expired {
				logoutDSM(sid)
			}
		}
	}()
	return g
}
