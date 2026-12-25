package main

import "testing"

func TestSetupRejectsInvalidIdentityBeforeSSH(t *testing.T) {
	if err := installOverSSH("../root", "secret", "", nil, func() { t.Fatal("unexpected start") }); err == nil {
		t.Fatal("accepted invalid user")
	}
	if err := installOverSSH("admin", "", "", nil, func() { t.Fatal("unexpected start") }); err == nil {
		t.Fatal("accepted empty password")
	}
}
