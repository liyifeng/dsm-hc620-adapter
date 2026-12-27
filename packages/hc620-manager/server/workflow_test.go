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

// Exercise the authenticated browser API through the gateway and worker.
// Disk changes are replaced with a deterministic implementation.
func TestAuthenticatedBatchWorkflow(t *testing.T) {
	records := make(chan Job, 1)
	worker := &Worker{jobs: map[string]*Job{},
		verifyPassword: func(user, password, otp string) error {
			if user != "operator" || password != "correct" {
				return fmt.Errorf("invalid credentials")
			}
			return nil
		},
		perform: func(op Operation, id string) error {
			if op.Actor != "operator" {
				return fmt.Errorf("invalid identity")
			}
			if id == "busy" {
				return fmt.Errorf("disk busy")
			}
			return nil
		},
		record: func(job Job) { records <- job },
	}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-HC620-Session") != "binding" || r.Header.Get("X-DSM-SID") != "" || r.Header.Get("X-SYNO-TOKEN") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("worker must receive only the independent application binding")
		}
		response := httptest.NewRecorder()
		worker.handler().ServeHTTP(response, r)
		return response.Result(), nil
	})}
	gateway := &gatewayState{
		sessions:   map[string]session{"token": {User: "operator", DesktopTag: "dsm-sid", Binding: "binding", CSRF: "csrf", Expires: time.Now().Add(time.Hour)}},
		adminCheck: func(string) bool { return true }, client: client,
	}
	authorize := httptest.NewRequest("POST", "https://nas:18443/api/authorize", strings.NewReader(`{"Password":"correct"}`))
	authorize.Header.Set("X-HC620-Desktop-Tag", "dsm-sid")
	authorize.AddCookie(&http.Cookie{Name: "__Host-hc620", Value: "token"})
	authorize.Header.Set("Origin", "https://nas:18443")
	authorize.Header.Set("X-CSRF-Token", "csrf")
	authResult := httptest.NewRecorder()
	gateway.handle(authResult, authorize)
	if authResult.Code != 200 || strings.Contains(authResult.Body.String(), "grant") || strings.Contains(authResult.Body.String(), "correct") {
		t.Fatalf("authorization response: %d %s", authResult.Code, authResult.Body.String())
	}
	r := httptest.NewRequest("POST", "https://nas:18443/api/operations", strings.NewReader(`{"action":"enable","ids":["first","busy","last"],"user":"operator"}`))
	r.Header.Set("X-HC620-Desktop-Tag", "dsm-sid")
	r.AddCookie(&http.Cookie{Name: "__Host-hc620", Value: "token"})
	r.Header.Set("Origin", "https://nas:18443")
	r.Header.Set("X-CSRF-Token", "csrf")
	response := httptest.NewRecorder()
	gateway.handle(response, r)
	if response.Code != 202 {
		t.Fatalf("submit: %d %s", response.Code, response.Body.String())
	}
	var submitted Job
	if err := json.Unmarshal(response.Body.Bytes(), &submitted); err != nil {
		t.Fatal(err)
	}
	select {
	case job := <-records:
		if len(job.Results) != 3 || job.Results[0].Error != "" || job.Results[1].Error != "disk busy" || job.Results[2].Error != "" {
			t.Fatalf("unexpected results: %+v", job.Results)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("batch did not complete")
	}
	lookup := httptest.NewRequest("GET", "https://nas:18443/api/jobs/"+submitted.ID, nil)
	lookup.Header.Set("X-HC620-Desktop-Tag", "dsm-sid")
	lookup.AddCookie(&http.Cookie{Name: "__Host-hc620", Value: "token"})
	result := httptest.NewRecorder()
	gateway.handle(result, lookup)
	if result.Code != 200 {
		t.Fatalf("lookup: %d %s", result.Code, result.Body.String())
	}
}
