package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDedicatedDevice(t *testing.T) {
	dir := t.TempDir()
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.WriteFile(filepath.Join(dir, "vpd_pg80"), append([]byte{0, 128, 0, 8}, []byte(" DEMO12 ")...), 0600))
	if scsiSerial(dir) != "DEMO12" || !dedicatedZonedDevice(dir) {
		t.Fatal("unbound disk")
	}
	must(os.Symlink("/drivers/hc620_sd", filepath.Join(dir, "driver")))
	if dedicatedZonedDevice(dir) {
		t.Fatal("partial binding")
	}
	must(os.MkdirAll(filepath.Join(dir, "block", "hc620_1"), 0700))
	if !dedicatedZonedDevice(dir) {
		t.Fatal("bound device")
	}
	must(os.Mkdir(filepath.Join(dir, "block", "sata1"), 0700))
	if dedicatedZonedDevice(dir) {
		t.Fatal("foreign block accepted")
	}
}
