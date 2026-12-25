package main

import (
	"encoding/json"
	"errors"
	"net/http"
)

var (
	errOTPRequired    = errors.New("two-step verification code required")
	errOTPInvalid     = errors.New("invalid or expired verification code")
	errSSHCredentials = errors.New("SSH 管理员认证失败 / SSH authentication failed")
)

// Only interpret login-specific DSM codes. Other APIs reuse these numbers.
func loginChallenge(api, method string, raw json.RawMessage) error {
	if api != "SYNO.API.Auth" || method != "login" {
		return nil
	}
	var detail struct {
		Code int `json:"code"`
	}
	if json.Unmarshal(raw, &detail) != nil {
		return nil
	}
	switch detail.Code {
	case 403:
		return errOTPRequired
	case 404:
		return errOTPInvalid
	}
	return nil
}

func authFailure(w http.ResponseWriter, err error, status int, fallback error) {
	switch err {
	case errOTPRequired, errOTPInvalid:
		reason := "otp_required"
		if err == errOTPInvalid {
			reason = "otp_invalid"
		}
		reply(w, 401, map[string]string{"reason": reason, "error": err.Error()})
	case errSSHCredentials:
		reply(w, 401, map[string]string{"reason": "ssh_auth_failed", "error": err.Error()})
	default:
		failure(w, status, fallback)
	}
}
