package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

func bootstrapDir() string {
	if p := os.Getenv("SYNOPKG_PKGVAR"); p != "" {
		return p
	}
	return "/var/packages/HC620Manager/var"
}
func bootstrapSocket() string { return filepath.Join(bootstrapDir(), "bootstrap.sock") }

func bootstrapRequest(path string) error {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", bootstrapSocket())
	}}
	defer tr.CloseIdleConnections()
	resp, err := (&http.Client{Transport: tr, Timeout: 3 * time.Second}).Post("http://localhost"+path, "application/json", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("setup unavailable")
	}
	return nil
}

func bootstrapStart() error {
	if bootstrapRequest("/status") == nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(bootstrapDir(), 0700); err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Join(bootstrapDir(), "bootstrap.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	cmd := exec.Command(exe, "bootstrap-serve")
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.SysProcAttr = detachedProcess()
	if err = cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	for i := 0; i < 50; i++ {
		if bootstrapRequest("/status") == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("setup server failed; see %s", filepath.Join(bootstrapDir(), "bootstrap.log"))
}

func setupWebSocket() string { return filepath.Join(bootstrapDir(), "setup-web.sock") }

// Require the worker that cleans empty DSM metadata directories on disable.
const workerProtocol = "6"

func installOverSSH(user, password, otp string, archive []byte, beforeStart func()) error {
	if !validUser.MatchString(user) || password == "" {
		return fmt.Errorf("invalid administrator credentials")
	}
	data, err := os.ReadFile("/etc/ssh/ssh_host_ed25519_key.pub")
	if err != nil {
		return fmt.Errorf("cannot verify local SSH host key")
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return fmt.Errorf("invalid local SSH host key")
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:22", 8*time.Second)
	if err != nil {
		return fmt.Errorf("本机 SSH 未启用或无法连接 / Local SSH is unavailable")
	}
	defer conn.Close()
	_, binaryErr := os.Stat("/usr/local/lib/hc620-manager/bin/hc620-manager")
	_, unitErr := os.Stat("/usr/local/lib/systemd/system/hc620-manager.service")
	return runSSHSetup(conn, key, user, password, otp, archive, beforeStart, binaryErr == nil && unitErr == nil && read(webMarker) == workerProtocol)
}

func runSSHSetup(conn net.Conn, key ssh.PublicKey, user, password, otp string, archive []byte, beforeStart func(), installed bool) error {
	client, err := authenticateLocalSSH(conn, key, user, password, otp)
	if err != nil {
		return err
	}
	defer client.Close()
	if !installed {
		session, err := client.NewSession()
		if err != nil {
			return fmt.Errorf("cannot open SSH session")
		}
		// The password is consumed by sudo. The archive is consumed by tar after sudo.
		session.Stdin = io.MultiReader(strings.NewReader(password+"\n"), bytes.NewReader(archive))
		command := `sudo -k -S -p '' /bin/sh -c 'umask 077; d=$(mktemp -d /root/hc620-setup.XXXXXX) || exit 1; if tar -xzf - -C "$d"; then
if [ -d /usr/local/lib/hc620-manager ]; then
sh "$d/upgrade.sh"; rc=$?
else sh "$d/install.sh" --defer-start; rc=$?; fi
else rc=1; fi; rm -rf "$d"; exit "$rc"'`
		err = session.Run(command)
		session.Close()
		if err != nil {
			return fmt.Errorf("root 服务安装失败，请检查管理员 sudo 权限及服务状态 / Root service installation failed")
		}
	}
	beforeStart()
	start, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("cannot start root service")
	}
	defer start.Close()
	start.Stdin = strings.NewReader(password + "\n")
	if err = start.Run("sudo -k -S -p '' /bin/sh -c 'systemctl start hc620-manager-guard.service hc620-manager.service'"); err != nil {
		return fmt.Errorf("root 服务启动失败，请检查 systemd 日志 / Root service start failed")
	}
	return nil
}

func authenticateLocalSSH(conn net.Conn, key ssh.PublicKey, user, password, otp string) (*ssh.Client, error) {
	otpRequested := false
	keyboard := ssh.KeyboardInteractive(func(_, _ string, prompts []string, _ []bool) ([]string, error) {
		answers := make([]string, len(prompts))
		for i, p := range prompts {
			p = strings.ToLower(p)
			switch {
			case strings.Contains(p, "password"):
				answers[i] = password
			case strings.Contains(p, "code") || strings.Contains(p, "otp") || strings.Contains(p, "验证码"):
				if otpRequested {
					return nil, errOTPInvalid
				}
				otpRequested = true
				if otp == "" {
					return nil, errOTPRequired
				}
				answers[i] = otp
			default:
				return nil, fmt.Errorf("unsupported SSH authentication prompt")
			}
		}
		return answers, nil
	})
	_ = conn.SetDeadline(time.Now().Add(4 * time.Minute))
	cc, ch, req, err := ssh.NewClientConn(conn, "127.0.0.1:22", &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.Password(password), keyboard},
		HostKeyCallback: ssh.FixedHostKey(key), HostKeyAlgorithms: []string{ssh.KeyAlgoED25519}})
	if err != nil {
		if otpRequested {
			if otp == "" {
				return nil, errOTPRequired
			}
			return nil, errOTPInvalid
		}
		return nil, errSSHCredentials
	}
	client := ssh.NewClient(cc, ch, req)
	return client, nil
}

// Service control uses a fresh, short-lived local SSH and sudo session.
func controlService(user, password, otp, action string) error {
	if !validUser.MatchString(user) || password == "" || (action != "start" && action != "stop") {
		return fmt.Errorf("invalid administrator credentials or action")
	}
	client, err := openAdminSSH(user, password, otp)
	if err != nil {
		return err
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	session.Stdin = strings.NewReader(password + "\n")
	// Stop only after the root daemon confirms all managed volumes are safely quiesced.
	command := "systemctl start hc620-manager-guard.service hc620-manager.service && /usr/local/lib/hc620-manager/bin/hc620-manager package-start"
	if action == "stop" {
		command = "if systemctl is-active --quiet hc620-manager.service; then /usr/local/lib/hc620-manager/bin/hc620-manager quiesce && systemctl stop hc620-manager.service; fi"
	}
	if err = session.Run("sudo -k -S -p '' /bin/sh -c '" + command + "'"); err != nil {
		return fmt.Errorf("服务操作失败，请检查 sudo 权限、卷占用和系统服务日志 / Service operation failed; check sudo access, busy volumes and system logs")
	}
	return nil
}

func bootstrapServe() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	archive, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(exe)), "bootstrap", "root-service.tar.gz"))
	if err != nil {
		return err
	}
	_ = os.Remove(setupWebSocket())
	listener, err := net.Listen("unix", setupWebSocket())
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(setupWebSocket(), 0600); err != nil {
		return err
	}
	_ = os.Remove(bootstrapSocket())
	control, err := net.Listen("unix", bootstrapSocket())
	if err != nil {
		return err
	}
	defer control.Close()
	defer os.Remove(bootstrapSocket())
	if err = os.Chmod(bootstrapSocket(), 0600); err != nil {
		return err
	}
	stop := make(chan struct{})
	var stopOnce sync.Once
	halt := func() { stopOnce.Do(func() { close(stop) }) }
	var mu sync.Mutex
	var attempts []time.Time
	busy := false
	ctl := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stop" {
			mu.Lock()
			defer mu.Unlock()
			if busy {
				failure(w, 409, fmt.Errorf("setup in progress"))
				return
			}
			halt()
		}
		reply(w, 200, map[string]bool{"ok": true})
	}), ReadHeaderTimeout: 5 * time.Second}
	go ctl.Serve(control)
	token := randomID()
	var web *http.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'self'; form-action 'self'")
		_, _ = io.WriteString(w, strings.Replace(setupPage, "%s", token, 1))
	})
	mux.HandleFunc("/setup", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !sameOrigin(r) || r.Header.Get("X-Setup-Token") != token {
			failure(w, 403, fmt.Errorf("invalid request"))
			return
		}
		var body struct {
			User, Password, OTP string
			Confirm             bool
		}
		if decode(r, &body) != nil || !body.Confirm {
			failure(w, 400, fmt.Errorf("confirmation required"))
			return
		}
		mu.Lock()
		now := time.Now()
		fresh := attempts[:0]
		for _, t := range attempts {
			if now.Sub(t) < time.Minute {
				fresh = append(fresh, t)
			}
		}
		attempts = fresh
		if busy || len(attempts) >= 5 {
			mu.Unlock()
			failure(w, 429, fmt.Errorf("请稍后重试 / Try again later"))
			return
		}
		busy = true
		attempts = append(attempts, now)
		mu.Unlock()
		defer func() { mu.Lock(); busy = false; mu.Unlock() }()
		err := installOverSSH(body.User, body.Password, body.OTP, archive, func() {})
		body.Password, body.OTP = "", ""
		if err != nil {
			authFailure(w, err, 400, err)
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/service/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		_, err := os.Stat("/usr/local/lib/systemd/system/hc620-manager.service")
		installed := err == nil
		state := "not-installed"
		if installed {
			out, _ := exec.Command("systemctl", "is-active", "hc620-manager.service").Output()
			state = strings.TrimSpace(string(out))
			if state == "" {
				state = "unknown"
			}
			if state == "active" && rootRequest("/package-status") != nil {
				state = "paused"
			}
		}
		reply(w, 200, map[string]any{"installed": installed, "state": state, "upgradeRequired": state == "active" && read(webMarker) != workerProtocol, "token": token, "cleanupNeeded": serviceResidue() != nil})
	})
	mux.HandleFunc("/service/control", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !sameOrigin(r) || r.Header.Get("X-Setup-Token") != token {
			failure(w, 403, fmt.Errorf("invalid request"))
			return
		}
		var body serviceAction
		if decode(r, &body) != nil || !body.valid() {
			failure(w, 400, fmt.Errorf("invalid action"))
			return
		}
		mu.Lock()
		now := time.Now()
		fresh := attempts[:0]
		for _, t := range attempts {
			if now.Sub(t) < time.Minute {
				fresh = append(fresh, t)
			}
		}
		attempts = fresh
		if busy || len(attempts) >= 5 {
			mu.Unlock()
			failure(w, 429, fmt.Errorf("try again later"))
			return
		}
		busy = true
		attempts = append(attempts, now)
		mu.Unlock()
		defer func() { mu.Lock(); busy = false; mu.Unlock() }()
		if body.Action == "preview-removal" || body.Action == "remove" {
			result, e := removeOverSSH(body)
			if e != nil {
				authFailure(w, e, 409, e)
				return
			}
			reply(w, 200, result)
			return
		}
		err := controlService(body.User, body.Password, body.OTP, body.Action)
		body.Password, body.OTP = "", ""
		if err != nil {
			authFailure(w, err, 400, err)
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	})
	g := newGateway()
	g.bootstrap = true
	web = &http.Server{Handler: bootstrapAccess(g, mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 5 * time.Minute}
	go func() {
		if e := web.Serve(listener); e != nil && e != http.ErrServerClosed && !strings.Contains(e.Error(), "closed network connection") {
			log.Print(e)
			halt()
		}
	}()
	<-stop
	_ = web.Close()
	_ = ctl.Close()
	return nil
}

const setupPage = `<!doctype html><html lang="zh-CN"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>HC620 Manager · 初始设置</title>
<style>
body{font:16px system-ui,sans-serif;background:#f2f5fa;color:#17253b;margin:0;padding:32px}
main{max-width:530px;background:white;margin:7vh auto;padding:28px;border-radius:14px;box-shadow:0 8px 30px #19325418}
label{display:block;margin:16px 0}input:not([type=checkbox]){display:block;width:100%;box-sizing:border-box;padding:10px;border:1px solid #aab7c9;border-radius:6px}
button{background:#1766b5;color:white;border:0;padding:12px 18px;border-radius:8px;cursor:pointer}
p{line-height:1.55}#error{color:#a21b29}small{color:#52647a}
</style><main><h1>HC620 Manager</h1><h2>首次设置 / Initial setup</h2>
<p>普通套件已启动。使用 DSM 管理员账号授权安装磁盘操作服务。需要启用 DSM SSH，账号须能使用 sudo。</p>
<p>Authorize the disk service with a DSM administrator account. DSM SSH and sudo access are required.</p>
<p><small>此页面使用 DSM 当前连接。<br>This page uses the current DSM connection.</small></p>
<form id="form"><label>DSM 管理员 / Administrator<input id="user" required autocomplete="username"></label>
<label>密码 / Password<input id="password" type="password" required autocomplete="current-password"></label>
<label>验证码 / SSH verification code (optional)<input id="otp" autocomplete="one-time-code"></label>
<label><input id="confirm" type="checkbox" required> 我授权安装或升级并启用 root 磁盘服务 / I authorize installing or upgrading and enabling the root disk service.</label>
<button id="submit">授权安装 / Authorize</button><p id="error" role="alert"></p></form></main>
<script>
const token="%s";
document.getElementById("form").addEventListener("submit",async e=>{
 e.preventDefault(); const el=id=>document.getElementById(id), button=el("submit");
 const body={User:el("user").value,Password:el("password").value,OTP:el("otp").value,Confirm:el("confirm").checked};
 el("password").value=el("otp").value="";button.disabled=true;el("error").textContent="正在安装 / Installing…";
 try{const tr=await fetch("/webapi/entry.cgi?api=SYNO.API.Auth&version=6&method=token",{cache:"no-store"});
 const td=await tr.json(), syno=td.data?.synotoken || td.data?.SynoToken;
 if (!td.success || !syno) throw Error("无法获取 DSM 会话令牌 / DSM session token unavailable");
 const r=await fetch("api.cgi?path=%2Fsetup",{method:"POST",headers:{"Content-Type":"application/json","X-Setup-Token":token,"X-SYNO-TOKEN":syno},body:JSON.stringify(body)});
 body.Password=body.OTP="";const data=await r.json();if(!r.ok)throw Error(data.error);el("error").textContent="安装完成 / Installed";setTimeout(()=>location.replace("index.html"),2000);
 }catch(err){el("error").textContent=err.message;button.disabled=false}
});
</script></html>`

// Only the private CGI bridge supplies the verified desktop identity.
// An application session is bound to the same desktop cookie.
func bootstrapAccess(g *gatewayState, mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			g.handle(w, r)
			return
		}
		if r.URL.Path == "/desktop/session" {
			g.handle(w, r)
			return
		}
		user := r.Header.Get("X-HC620-Desktop-Admin")
		if user == "" {
			s, ok := g.current(r)
			if !ok {
				reply(w, 401, map[string]string{"reason": "session_required", "error": "DSM administrator login required"})
				return
			}
			user = s.User
		}
		if r.URL.Path == "/health" && r.Method == "GET" {
			mode := "ready"
			if _, err := os.Stat("/usr/local/lib/systemd/system/hc620-manager.service"); os.IsNotExist(err) {
				mode = "setup"
			}
			reply(w, 200, map[string]string{"mode": mode, "user": user})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func openAdminSSH(user, password, otp string) (*ssh.Client, error) {
	if !validUser.MatchString(user) || password == "" || strings.ContainsAny(password, "\r\n") {
		return nil, errSSHCredentials
	}
	data, err := os.ReadFile("/etc/ssh/ssh_host_ed25519_key.pub")
	if err != nil {
		return nil, fmt.Errorf("cannot verify local SSH host key")
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return nil, fmt.Errorf("invalid local SSH host key")
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:22", 8*time.Second)
	if err != nil {
		return nil, fmt.Errorf("本机 SSH 不可用 / Local SSH unavailable")
	}

	client, err := authenticateLocalSSH(conn, key, user, password, otp)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return client, nil
}
