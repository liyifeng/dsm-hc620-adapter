package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWorkerUsesLocalInventory(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		var calls []string
		_, err := readInventory(func(api, method string) (json.RawMessage, error) {
			calls = append(calls, api+"."+method)
			if fallback && api == "SYNO.Storage.CGI.Storage" {
				return nil, errors.New("unavailable")
			}
			return json.RawMessage(`{"disks":[],"storagePools":[],"hotSpares":[]}`), nil
		})
		expected := "SYNO.Storage.CGI.Storage.load_info,"
		if fallback {
			expected += "SYNO.Core.Storage.Disk.list,SYNO.Core.Storage.Pool.list,"
		}
		if err != nil || strings.Join(calls, ",") != expected+"SYNO.Storage.CGI.Spare.list" {
			t.Fatal(calls, err)
		}
	}
	if _, err := readInventory(func(api, method string) (json.RawMessage, error) {
		return json.RawMessage(`{"disks":[],"storagePools":[]}`), nil
	}); err == nil {
		t.Fatal("accepted an incomplete spare inventory")
	}
}

func TestPreviewIsReadOnlyAndRequiresDesktop(t *testing.T) {
	const payload = `{"storage":{"disks":[],"storagePools":[]},"spare":{"hotSpares":[]}}`
	for _, tc := range []struct {
		user, csrf, body string
		code             int
	}{
		{"admin", "csrf", payload, 200}, {"admin", "bad", payload, 403}, {"other", "csrf", payload, 401},
		{"admin", "csrf", `{"storage":{"disks":[]}}`, 400},
	} {
		// Without sysfs, inventory fails after the gateway selects its route.
		if _, err := os.Stat("/sys/class/scsi_device"); tc.code == 200 && os.IsNotExist(err) {
			tc.code = 500
		}
		g := gatewayState{bootstrap: true, adminCheck: func(string) bool { return true },
			sessions: map[string]session{"local": {User: "admin", DesktopTag: "desktop", CSRF: "csrf", Expires: time.Now().Add(time.Minute)}}}
		req := httptest.NewRequest("POST", "https://nas/api/preview/disks", strings.NewReader(tc.body))
		req.Header.Set("Origin", "https://nas")
		req.Header.Set("X-HC620-Desktop-Admin", tc.user)
		req.Header.Set("X-CSRF-Token", tc.csrf)
		req.Header.Set("X-HC620-Desktop-Tag", "desktop")
		req.AddCookie(&http.Cookie{Name: "__Host-hc620", Value: "local"})
		w := httptest.NewRecorder()
		g.handle(w, req)
		if req.URL.Path != "/api/preview/disks" {
			t.Fatalf("preview was routed to %s", req.URL.Path)
		}
		if w.Code != tc.code || g.sessions["local"].Grant != "" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestPreviewLeavesLayoutUnchecked(t *testing.T) {
	// Both disks are visible in DSM, but only the worker can open their sg devices.
	ds := []Disk{
		{Address: "missing-A", WWID: "idA", State: "available"},
		{Address: "missing-B", WWID: "idB", State: "available"},
	}
	allowed := map[string]diskInfo{
		"missing-A": {WWID: "idA", Serial: "SERIAL01"},
		"missing-B": {WWID: "idB", Serial: "SERIAL02"},
	}
	for _, tc := range []struct{ method, path, layout string }{
		{"POST", "/api/preview/disks", ""},
		{"GET", "/disks", "read_error"},
	} {
		w := httptest.NewRecorder()
		replyInventory(w, nil, allowed, httptest.NewRequest(tc.method, tc.path, nil), ds)
		var response []Disk
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response) != len(ds) {
			t.Fatalf("%s: %v %s", tc.path, err, w.Body.String())
		}
		for _, d := range response {
			if d.Layout != tc.layout || d.Fingerprint != "" || d.Serial == "" {
				t.Fatalf("%s: %+v", tc.path, d)
			}
		}
	}
}

// Opt-in read-only check for the actual DSM CLI, without installing a service.
func TestLocalDSMStorageRead(t *testing.T) {
	if os.Getenv("HC620_TEST_DSM_READ") != "1" {
		t.Skip("requires DSM administrator test host")
	}
	allowed, err := workerInventory()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("verified %d available addresses via local DSM inventory", len(allowed))
}
