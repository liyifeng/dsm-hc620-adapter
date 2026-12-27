package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestApplicationCannotLogInOrOutOfDSM(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("session management contacted DSM Web API")
		return nil, fmt.Errorf("unexpected DSM request")
	})
	for _, scheme := range []string{"http", "https"} {
		for _, end := range []string{"logout", "expire", "switch", "revoke"} {
			t.Run(scheme+"/"+end, func(t *testing.T) {
				admin := true
				g := &gatewayState{sessions: map[string]session{}, adminCheck: func(string) bool { return admin }}
				origin := scheme + "://nas"
				sid := "borrowed"
				var cookie *http.Cookie
				var data struct{ CSRF string }
				call := func(method, path, body string) *httptest.ResponseRecorder {
					r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
					r.Header.Set("X-HC620-Scheme", scheme)
					r.Header.Set("Origin", origin)
					r.Header.Set("X-HC620-Desktop-Tag", sid)
					if cookie != nil {
						r.AddCookie(cookie)
					}
					r.Header.Set("X-CSRF-Token", data.CSRF)
					if path == "/desktop/session" {
						r.Header.Set("X-HC620-Desktop-Admin", "admin")
						r.Header.Set("X-SYNO-TOKEN", "desktop-token")
					}
					w := httptest.NewRecorder()
					g.handle(w, r)
					for _, c := range w.Result().Cookies() {
						if c.Name != sessionCookieName(r) {
							t.Fatal("modified another cookie")
						}
					}
					return w
				}
				if w := call("POST", "/api/login", `{"User":"admin","Password":"example"}`); w.Code != 401 {
					t.Fatal(w.Code)
				}
				w := call("GET", "/desktop/session", "")
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || data.CSRF == "" || strings.Contains(w.Body.String(), sid) || strings.Contains(w.Body.String(), "desktop-token") {
					t.Fatal("invalid desktop response")
				}
				cookie = w.Result().Cookies()[0]
				s := g.sessions[cookie.Value]
				if s.DesktopTag != sid || s.Binding == "" || s.Binding == sid || s.Binding == s.CSRF {
					t.Fatal("desktop credentials lost")
				}
				switch end {
				case "logout":
					w = call("POST", "/api/logout", "{}")
					if w.Code != 200 || w.Result().Cookies()[0].MaxAge >= 0 {
						t.Fatal("application cookie was not cleared")
					}
				case "expire":
					s.Expires = time.Now().Add(-time.Minute)
					g.sessions[cookie.Value] = s
				case "switch":
					sid = "another-session"
				case "revoke":
					admin = false
				}
				if w = call("GET", "/api/session", ""); w.Code != 401 || len(g.sessions) != 0 {
					t.Fatal("application session still usable")
				}
			})
		}
	}
}

func TestBridgeKeepsDSMCookiesLocal(t *testing.T) {
	var previous string
	for _, value := range []string{"desktop-secret", "other-secret"} {
		incoming := httptest.NewRequest("GET", "https://nas/api.cgi", nil)
		incoming.Header.Set("X-SYNO-TOKEN", "syno-secret")
		incoming.Header.Set("Cookie", "id="+value+"; _SSID=other; __Host-hc620=app")
		req := httptest.NewRequest("GET", "http://localhost/desktop/session", nil)
		bindDesktop(req, incoming)
		tag := req.Header.Get("X-HC620-Desktop-Tag")
		if tag == previous || len(tag) != 64 || req.Header.Get("Cookie") != "__Host-hc620=app" || strings.Contains(fmt.Sprint(req.Header), "secret") {
			t.Fatal("invalid desktop binding or forwarded DSM credential")
		}
		previous = tag
	}
}
