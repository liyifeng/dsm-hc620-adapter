package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRawDeviceUnused(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "hc620_test")
	other := filepath.Join(root, "sda")
	for _, dir := range []string{base, other} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(base, "dev"), "240:0\n")
	write(filepath.Join(other, "dev"), "8:0\n")
	mounts := filepath.Join(root, "mountinfo")
	swaps := filepath.Join(root, "swaps")
	write(mounts, "1 0 8:1 / / rw - ext4 /dev/root rw\n")
	write(swaps, "Filename Type Size Used Priority\n")
	if !rawDeviceUnused(base, root, mounts, swaps) {
		t.Fatal("unused disk rejected")
	}
	write(mounts, "1 0 240:0 / /data rw - btrfs /dev/alias rw\n")
	if rawDeviceUnused(base, root, mounts, swaps) {
		t.Fatal("mounted disk accepted")
	}
	write(mounts, "malformed\n")
	if rawDeviceUnused(base, root, mounts, swaps) {
		t.Fatal("malformed mountinfo accepted")
	}
	write(mounts, "1 0 8:1 / / rw - ext4 /dev/root rw\n")
	write(swaps, "Filename Type Size Used Priority\n/missing partition 1 0 -1\n")
	if rawDeviceUnused(base, root, mounts, swaps) {
		t.Fatal("unresolved swap device accepted")
	}
	write(swaps, "Filename Type Size Used Priority\n")
	if err := os.Remove(filepath.Join(base, "dev")); err != nil {
		t.Fatal(err)
	}
	if rawDeviceUnused(base, root, mounts, swaps) {
		t.Fatal("unknown device number accepted")
	}
}

func TestJSONArray(t *testing.T) {
	for _, raw := range []string{"", "null", "{}", `"[]"`, "false"} {
		if jsonArray(json.RawMessage(raw)) {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, raw := range []string{"[]", `[{"id":"sata1"}]`} {
		if !jsonArray(json.RawMessage(raw)) {
			t.Errorf("rejected %q", raw)
		}
	}
}
