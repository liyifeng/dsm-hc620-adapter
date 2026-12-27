package main

import (
	"context"
	"crypto/sha256"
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

const maxPreviewBytes = 2 << 20

func isPreview(path string) bool {
	return path == "/api/preview/disks" || path == "/api/preview/names"
}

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

// The gateway only needs to detect a change of desktop session. Keep the
// original DSM cookies and SynoToken inside the authenticated CGI request.
func bindDesktop(req, r *http.Request) {
	if cookie, err := r.Cookie("id"); err == nil && cookie.Value != "" {
		req.Header.Set("X-HC620-Desktop-Tag", fmt.Sprintf("%x", sha256.Sum256([]byte(cookie.Value))))
	}
	if cookie, err := r.Cookie(sessionCookieName(req)); err == nil {
		req.AddCookie(cookie)
	}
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
	user, _ := dsmCGIUser()
	if !localAdmin(user) {
		failure(w, 401, fmt.Errorf("DSM administrator login required"))
		return
	}
	socketPath := setupWebSocket()
	if !(((path == "/" || path == "/health" || path == "/service/status" || path == "/desktop/session") && r.Method == "GET") ||
		((path == "/setup" || path == "/service/control") && r.Method == "POST") ||
		(strings.HasPrefix(path, "/api/") && (r.Method == "GET" || r.Method == "POST") && !strings.ContainsAny(path, "?#%") && !strings.Contains(path, ".."))) {
		failure(w, 404, fmt.Errorf("not found"))
		return
	}
	limit := int64(16384)
	if isPreview(path) {
		limit = maxPreviewBytes
	}
	if r.ContentLength > limit {
		failure(w, 413, fmt.Errorf("request too large"))
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, "http://localhost"+path, io.LimitReader(r.Body, limit+1))
	if err != nil {
		failure(w, 400, err)
		return
	}
	req.Host = r.Host
	req.Header.Set("X-HC620-Desktop-Admin", user)
	req.Header.Set("X-HC620-Scheme", scheme)
	bindDesktop(req, r)
	for _, name := range []string{"Content-Type", "Origin", "X-CSRF-Token", "X-Setup-Token", "Sec-Fetch-Site", "X-HC620-Selection"} {
		if v := r.Header.Get(name); v != "" {
			req.Header.Set(name, v)
		}
	}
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
	for _, name := range []string{"Content-Type", "Content-Security-Policy", "X-Frame-Options", "Referrer-Policy"} {
		for _, v := range resp.Header.Values(name) {
			w.Header().Add(name, v)
		}
	}
	// The CGI shares DSM's origin. Only the application cookie may be changed.
	for _, cookie := range resp.Cookies() {
		if cookie.Name == sessionCookieName(req) {
			http.SetCookie(w, cookie)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 16*1024*1024))
}
