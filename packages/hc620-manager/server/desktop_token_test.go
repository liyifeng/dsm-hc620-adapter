package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDesktopInventoryToken(t *testing.T) {
	original := dsmClient
	defer func() { dsmClient = original }()
	for _, token := range []string{"desktop-token", ""} {
		calls := 0
		dsmClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			header := r.Header.Get("X-SYNO-TOKEN")
			var data string
			if r.Form.Get("api") == "SYNO.API.Info" {
				if header != "" || r.Form.Get("_sid") != "" {
					t.Fatal("credentials in discovery")
				}
				data = `{"` + r.Form.Get("query") + `":{"path":"entry.cgi"}}`
			} else {
				if header != token || r.Form.Get("_sid") != "session" || r.URL.RawQuery != "" {
					t.Fatal("wrong desktop credentials")
				}
				calls++
				data = `{"disks":[],"storagePools":[],"hotSpares":[]}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true,"data":` + data + `}`))}, nil
		})}
		if _, err := inventoryWithToken("session", token); err != nil || calls != 2 {
			t.Fatal(err, calls)
		}
	}
}
