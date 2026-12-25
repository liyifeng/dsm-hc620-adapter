package main

import (
	"strings"
	"testing"
)

func TestRemovalCommand(t *testing.T) {
	a := serviceAction{Action: "preview-removal", Password: "private"}
	cmd, err := a.removalCommand()
	if err != nil || strings.Contains(cmd, a.Password) || !strings.HasSuffix(cmd, " remove-service") {
		t.Fatal(cmd, err)
	}
	rev := revision(nil)
	for _, bad := range []serviceAction{{Action: "remove", Revision: rev}, {Action: "remove", Confirm: true}, {Action: "remove", Confirm: true, Revision: "--local-confirm"}, {Action: "remove", Confirm: true, Revision: rev + ";ls"}, {Action: "preview-removal", Revision: rev}, {Action: "stop"}} {
		if _, err := bad.removalCommand(); err == nil {
			t.Fatal(bad)
		}
	}
	a.Action = "remove"
	a.Confirm = true
	a.Revision = rev
	if got, err := a.removalCommand(); err != nil || got != cmd+" "+rev {
		t.Fatal(got, err)
	}
}
