package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGrantBoundToIdentityAndFiveMinutes(t *testing.T) {
	var store grantStore
	now := time.Now()
	token, expires, err := store.issue("admin", "sid", now)
	if err != nil || expires.Sub(now) != 5*time.Minute {
		t.Fatal("invalid grant lifetime", err)
	}
	if !store.valid(token, "admin", "sid", now) || store.valid(token, "other", "sid", now) ||
		store.valid(token, "admin", "other", now) || store.valid(token, "admin", "sid", expires) {
		t.Fatal("grant identity or expiry check failed")
	}
}

func TestAuthorizationRequiresPassword(t *testing.T) {
	w := &Worker{jobs: map[string]*Job{}, verifyPassword: func(user, password, otp string) (string, error) {
		if user != "admin" || password != "correct" {
			return "", fmt.Errorf("rejected")
		}
		return "temporary", nil
	}}
	request := func(path, body, grant string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("X-DSM-SID", "sid")
		r.Header.Set("X-Operation-Grant", grant)
		out := httptest.NewRecorder()
		w.handler().ServeHTTP(out, r)
		return out
	}
	if out := request("/authorize", `{"User":"admin","Password":"wrong"}`, ""); out.Code != 401 {
		t.Fatal(out.Code)
	}
	out := request("/authorize", `{"User":"admin","Password":"correct"}`, "")
	var grant struct {
		Grant string `json:"grant"`
	}
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &grant) != nil || grant.Grant == "" {
		t.Fatal("grant not issued")
	}
	if !w.grants.valid(grant.Grant, "admin", "sid", time.Now()) {
		t.Fatal("grant rejected")
	}
	if out := request("/operations", `{"action":"disable","ids":["abc"],"actor":"admin"}`, ""); out.Code != 403 {
		t.Fatal(out.Code)
	}
}
