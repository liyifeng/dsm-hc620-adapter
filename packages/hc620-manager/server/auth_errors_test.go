package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOTPChallenge(t *testing.T) {
	for _, tc := range []struct{ raw, reason string }{
		{`{"code":403}`, "otp_required"}, {`{"code":404}`, "otp_invalid"}, {`{"code":400}`, ""}, {`{"code":402}`, ""},
	} {
		raw := json.RawMessage(tc.raw)
		if loginChallenge("SYNO.Storage.CGI.Storage", "load_info", raw) != nil {
			t.Fatal("storage error misclassified")
		}
		err := loginChallenge("SYNO.API.Auth", "login", raw)
		if tc.reason == "" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		rec := httptest.NewRecorder()
		authFailure(rec, err, 400, err)
		if rec.Code != 401 || !strings.Contains(rec.Body.String(), tc.reason) {
			t.Fatal(rec.Body.String())
		}
	}
}
