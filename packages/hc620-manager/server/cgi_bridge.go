package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

const gatewaySocket = "/run/hc620-manager-web.sock"

func dsmCGIUser() (string, error) {
	cmd := exec.Command("/usr/syno/synoman/webman/modules/authenticate.cgi")
	// Some DSM versions look for SynoToken in the CGI query. Keep it out
	// of the browser URL and server access logs.
	if token := os.Getenv("HTTP_X_SYNO_TOKEN"); token != "" {
		cmd.Env = append(os.Environ(), "QUERY_STRING=SynoToken="+url.QueryEscape(token))
	}
	out, err := cmd.Output()
	user := strings.TrimSpace(string(out))
	if err != nil || !validUser.MatchString(user) {
		return "", fmt.Errorf("DSM administrator login required")
	}
	return user, nil
}

// DSM serves this CGI on the same origin as its desktop application.
// Only the fixed application routes are forwarded to local Unix sockets.
func cgiBridge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	scheme := "http"
	if strings.EqualFold(os.Getenv("HTTPS"), "on") || os.Getenv("HTTPS") == "1" || os.Getenv("REQUEST_SCHEME") == "https" {
		scheme = "https"
	}
	if r.Method == "POST" && r.Header.Get("Origin") != scheme+"://"+r.Host {
		failure(w, 403, fmt.Errorf("invalid origin"))
		return
	}
	path := r.URL.Query().Get("path")
	var user string
	if !strings.HasPrefix(path, "/api/") {
		identity, _ := dsmCGIUser()
		if identity != "" && localAdmin(identity) {
			user = identity
		}
		if path == "/desktop/identity" && r.Method == "GET" {
			reply(w, 200, map[string]string{"user": identity})
			return
		}
		if user == "" && strings.HasPrefix(path, "/desktop/") {
			failure(w, 401, fmt.Errorf("DSM administrator login required"))
			return
		}
	}
	var socketPath string
	// Read-only desktop requests use the already authenticated DSM session.
	var desktopSID string
	if (path == "/desktop/disks" || path == "/desktop/names") && r.Method == "GET" {
		cookie, err := r.Cookie("id")
		if err != nil || cookie.Value == "" {
			failure(w, 401, fmt.Errorf("DSM session required"))
			return
		}
		desktopSID = cookie.Value
		path = strings.TrimPrefix(path, "/desktop")
		if rootRequest("/package-status") != nil {
			allowed, err := inventoryWithToken(desktopSID, r.Header.Get("X-SYNO-TOKEN"))
			if err != nil {
				failure(w, 503, err)
				return
			}
			r.URL.Path = path
			replyDisks(w, nil, allowed, r)
			return
		}
		socketPath = socket
	} else if path == "/desktop/logs" && r.Method == "GET" {
		socketPath, path = socket, "/logs"
	} else if ((path == "/" || path == "/health" || path == "/service/status") && r.Method == "GET") ||
		((path == "/setup" || path == "/service/control") && r.Method == "POST") ||
		(strings.HasPrefix(path, "/api/") && (r.Method == "GET" || r.Method == "POST") && !strings.ContainsAny(path, "?#%") && !strings.Contains(path, "..")) {
		socketPath = setupWebSocket()
	} else {
		failure(w, 404, fmt.Errorf("not found"))
		return
	}
	if r.ContentLength > 16384 {
		failure(w, 413, fmt.Errorf("request too large"))
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, "http://localhost"+path, io.LimitReader(r.Body, 16384))
	if err != nil {
		failure(w, 400, err)
		return
	}
	req.Host = r.Host
	if user != "" {
		req.Header.Set("X-HC620-Desktop-Admin", user)
	}
	if desktopSID != "" {
		req.Header.Set("X-DSM-SID", desktopSID)
		req.Header.Set("X-SYNO-TOKEN", r.Header.Get("X-SYNO-TOKEN"))
	}
	for _, name := range []string{"Content-Type", "Origin", "Cookie", "X-CSRF-Token", "X-Setup-Token", "Sec-Fetch-Site", "X-HC620-Selection"} {
		if v := r.Header.Get(name); v != "" {
			req.Header.Set(name, v)
		}
	}
	req.Header.Set("X-HC620-Scheme", scheme)
	req.Header.Set("X-HC620-Client", net.JoinHostPort(os.Getenv("REMOTE_ADDR"), "0"))
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
	}}
	defer tr.CloseIdleConnections()
	resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		failure(w, 503, fmt.Errorf("service unavailable"))
		return
	}
	defer resp.Body.Close()
	for _, name := range []string{"Content-Type", "Content-Security-Policy", "X-Frame-Options", "Referrer-Policy", "Set-Cookie"} {
		for _, v := range resp.Header.Values(name) {
			w.Header().Add(name, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 16*1024*1024))
}
