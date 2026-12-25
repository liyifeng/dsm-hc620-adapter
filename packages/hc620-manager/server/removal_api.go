package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type serviceAction struct {
	User, Password, OTP, Action, Revision string
	Confirm                               bool
}

var revisionPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func (a serviceAction) valid() bool {
	switch a.Action {
	case "start", "stop", "preview-removal":
		return a.Revision == "" && !a.Confirm
	case "remove":
		return a.Confirm && revisionPattern.MatchString(a.Revision)
	}
	return false
}

// Run the SPK's helper, even if the independent service is old or missing.
// The only permitted argument is the exact digest of the reviewed volumes.
func (a serviceAction) removalCommand() (string, error) {
	if !a.valid() || (a.Action != "preview-removal" && a.Action != "remove") {
		return "", fmt.Errorf("invalid removal request")
	}
	const cmd = "sudo -k -S -p '' /var/packages/HC620Manager/target/bin/hc620-manager remove-service"
	if a.Action == "remove" {
		return cmd + " " + a.Revision, nil
	}
	return cmd, nil
}

func removeOverSSH(a serviceAction) (any, error) {
	cmd, err := a.removalCommand()
	if err != nil {
		return nil, err
	}
	client, err := openAdminSSH(a.User, a.Password, a.OTP)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	session.Stdin = strings.NewReader(a.Password + "\n")
	var diagnostic bytes.Buffer
	session.Stderr = &diagnostic
	out, err := session.Output(cmd)
	if err != nil {
		msg := strings.TrimSpace(diagnostic.String())
		if len(msg) > 1024 {
			msg = msg[:1024]
		}
		return nil, fmt.Errorf("请检查 sudo 权限及卷占用后重试 / Check sudo access and busy volumes: %s", msg)
	}
	if a.Action == "preview-removal" {
		var plan removalPlan
		if json.Unmarshal(out, &plan) != nil || !revisionPattern.MatchString(plan.Revision) || plan.Volumes == nil {
			return nil, fmt.Errorf("无法读取受影响卷 / Invalid removal preview")
		}
		return plan, nil
	}
	if err := serviceResidue(); err != nil {
		return nil, fmt.Errorf("清理未完成，请重试 / Cleanup incomplete: %w", err)
	}
	return map[string]bool{"ok": true}, nil
}
