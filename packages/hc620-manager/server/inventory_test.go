package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInventoryAcceptsAnyZBCVendor(t *testing.T) {
	root := t.TempDir()
	for address, kind := range map[string]string{"0:0:0:0": "20", "0:0:1:0": "0"} {
		base := filepath.Join(root, address, "device")
		if err := os.MkdirAll(base, 0700); err != nil {
			t.Fatal(err)
		}
		for key, value := range map[string]string{
			"type": kind, "wwid": "id-" + kind, "vendor": "OTHER", "model": "OtherSeries",
		} {
			if err := os.WriteFile(filepath.Join(base, key), []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	ds, err := inventoryAt(root, nil)
	if err != nil || len(ds) != 1 || ds[0].WWID != "id-20" || ds[0].Model != "OtherSeries" || ds[0].Bytes != 0 {
		t.Fatalf("unexpected unbound inventory: %+v, %v", ds, err)
	}
}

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
