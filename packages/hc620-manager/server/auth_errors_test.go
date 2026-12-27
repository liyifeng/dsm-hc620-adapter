package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOTPChallenge(t *testing.T) {
	for _, tc := range []struct {
		err    error
		reason string
	}{
		{errOTPRequired, "otp_required"}, {errOTPInvalid, "otp_invalid"}, {errSSHCredentials, "ssh_auth_failed"},
	} {
		rec := httptest.NewRecorder()
		authFailure(rec, tc.err, 400, tc.err)
		if rec.Code != 401 || !strings.Contains(rec.Body.String(), tc.reason) {
			t.Fatal(rec.Body.String())
		}
	}
}
