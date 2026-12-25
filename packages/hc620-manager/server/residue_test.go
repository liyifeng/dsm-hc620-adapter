package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRemovalGate(t *testing.T) {
	root := t.TempDir()
	put := func(path, value string) string {
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	put("proc/mounts", "/dev/md1 /volume1 btrfs rw 0 0")
	put("sys/class/block/dm-0/dm/name", "foreign")
	state := "inactive"
	check := func() error {
		return checkResidue(root, func(string) (string, error) { return state, errors.New("status") })
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{target, socket, gatewaySocket, unitDir + mainUnit, unitDir + guardUnit, removalMarker, moduleMarker, webMarker} {
		name := put(p, "")
		if check() == nil {
			t.Fatal(p)
		}
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, state = range []string{"active", "activating", "deactivating", ""} {
		if check() == nil {
			t.Fatal(state)
		}
	}
	state = "inactive"
	put("proc/mounts", "hc620-offline /volume1/test tmpfs ro 0 0")
	if check() == nil {
		t.Fatal("remaining guard")
	}
	put("proc/mounts", "")
	put("sys/class/block/dm-0/dm/name", mapFor("test"))
	if check() == nil {
		t.Fatal("remaining mapping")
	}
}
