package main

import (
	"errors"
	"net/http"
)

var (
	errOTPRequired    = errors.New("two-step verification code required")
	errOTPInvalid     = errors.New("invalid or expired verification code")
	errSSHCredentials = errors.New("SSH 管理员认证失败 / SSH authentication failed")
)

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
