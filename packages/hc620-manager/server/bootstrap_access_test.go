package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBootstrapAccess(t *testing.T) {
	g := &gatewayState{sessions: map[string]session{"ok": {User: "admin", DesktopTag: "desktop", Expires: time.Now().Add(time.Minute)}}, adminCheck: func(name string) bool { return name == "admin" }}
	h := bootstrapAccess(g, http.NotFoundHandler())
	for _, tc := range []struct {
		path, method, cookie string
		status               int
	}{
		{"/health", "GET", "", 401}, {"/service/status", "GET", "", 401}, {"/service/control", "POST", "", 401},
		{"/api/disks", "GET", "", 401}, {"/api/login", "POST", "", 401}, {"/health", "GET", "ok", 200},
		{"/api/operations", "POST", "ok", 403},
	} {
		r := httptest.NewRequest(tc.method, "https://localhost"+tc.path, nil)
		r.Header.Set("X-HC620-Desktop-Tag", "desktop")
		r.AddCookie(&http.Cookie{Name: sessionCookieName(r), Value: tc.cookie})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s: got %d want %d", tc.path, w.Code, tc.status)
		}
	}
}
