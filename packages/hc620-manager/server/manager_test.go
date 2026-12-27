package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGatewayForwardsAuthenticatedActor(t *testing.T) {
	called := false
	g := &gatewayState{
		sessions:   map[string]session{"token": {User: "operator", DesktopTag: "dsm-session", Binding: "binding", CSRF: "csrf", Expires: time.Now().Add(time.Hour)}},
		adminCheck: func(string) bool { return true },
		client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			called = true
			if r.URL.Path != "/operations" || r.Header.Get("X-HC620-Session") != "binding" {
				t.Errorf("incorrect worker request: %s", r.URL.Path)
			}
			var op Operation
			if err := json.NewDecoder(r.Body).Decode(&op); err != nil || op.Actor != "operator" {
				t.Errorf("actor was not taken from authenticated session: %v", err)
			}
			return &http.Response{StatusCode: 202, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"job"}`))}, nil
		})},
	}
	r := httptest.NewRequest("POST", "https://nas:18443/api/operations", strings.NewReader(`{"action":"enable","ids":["abc"],"user":"operator","actor":"spoofed"}`))
	r.Header.Set("X-HC620-Desktop-Tag", "dsm-session")
	r.AddCookie(&http.Cookie{Name: "__Host-hc620", Value: "token"})
	r.Header.Set("Origin", "https://nas:18443")
	r.Header.Set("X-CSRF-Token", "csrf")
	w := httptest.NewRecorder()
	g.handle(w, r)
	if !called || w.Code != 202 {
		t.Fatalf("worker not reached: %d", w.Code)
	}
}

func TestNamesAndIdentifiers(t *testing.T) {
	for _, name := range []string{"HC620", "档案 A", "Archive-1"} {
		if !validName(name) {
			t.Errorf("rejected valid name %q", name)
		}
	}
	for _, name := range []string{"", ".", "..", "../volume1", "bad\\name", "bad\nname", " name"} {
		if validName(name) {
			t.Errorf("accepted invalid name %q", name)
		}
	}
	if validID.MatchString("../../sda") || validUser.MatchString("-a") {
		t.Fatal("accepted unsafe argument")
	}
	if mapFor("abc") != "hc620_ba7816bf8f01cfea4141" {
		t.Fatal("mapping differs from shell helper")
	}
}

func TestPoolMembersAreBlocked(t *testing.T) {
	blocked := map[string]bool{}
	collectDiskIDs(json.RawMessage(`[{"disks":["sata2"],"raids":[{"devices":[{"id":"sata4"}]}]}]`), blocked)
	if !blocked["sata2"] || !blocked["sata4"] || blocked["sata1"] {
		t.Fatalf("unexpected blocked set: %v", blocked)
	}
}

func TestGatewayAuthorization(t *testing.T) {
	g := &gatewayState{sessions: map[string]session{"token": {User: "admin", DesktopTag: "desktop", CSRF: "secret", Expires: time.Now().Add(time.Hour)}}, adminCheck: func(string) bool { return true }}
	cases := []struct {
		method, path, origin, csrf string
		cookie                     bool
		status                     int
	}{
		{"GET", "/api/disks", "", "", false, 401},
		{"POST", "/api/operations", "https://evil.example", "secret", true, 403},
		{"POST", "/api/operations", "https://nas:18443", "wrong", true, 403},
		{"GET", "/api/session", "", "", true, 200},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, "https://nas:18443"+c.path, strings.NewReader("{}"))
		r.Header.Set("Origin", c.origin)
		r.Header.Set("X-CSRF-Token", c.csrf)
		if c.cookie {
			r.Header.Set("X-HC620-Desktop-Tag", "desktop")
			r.AddCookie(&http.Cookie{Name: "__Host-hc620", Value: "token"})
		}
		w := httptest.NewRecorder()
		g.handle(w, r)
		if w.Code != c.status {
			t.Errorf("%s %s: got %d, want %d", c.method, c.path, w.Code, c.status)
		}
	}
}

func TestWorkerRejectsMalformedOperations(t *testing.T) {
	worker := &Worker{jobs: map[string]*Job{}}
	for _, body := range []string{
		`{"action":"enable","ids":["../../sda"],"user":"admin","actor":"admin"}`,
		`{"action":"disable","ids":["abc","abc"],"actor":"admin"}`,
		`{"action":"shell","ids":["abc"],"actor":"admin"}`,
	} {
		r := httptest.NewRequest("POST", "/operations", strings.NewReader(body))
		w := httptest.NewRecorder()
		worker.handler().ServeHTTP(w, r)
		if w.Code != 400 {
			t.Errorf("accepted invalid operation: %d", w.Code)
		}
	}
}
