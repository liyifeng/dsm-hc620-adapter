package main

import (
	"os"
	"testing"
)

// Optional read-only integration check on DSM. Never prepares or maps a disk.
func TestDSMFormattedVolume(t *testing.T) {
	id := os.Getenv("HC620_CHECK_WWID")
	if id == "" {
		t.Skip("requires a preformatted, unmounted DSM test disk")
	}
	cfg, err := configs()
	if err != nil {
		t.Fatal(err)
	}
	d, err := requireDisk(id, cfg)
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := workerInventory()
	if err != nil {
		t.Fatal(err)
	}
	serial := scsiSerial(scsiPath(d))
	if serial == "" || allowed[d.Address].Serial != serial || d.State != "available" {
		t.Fatal("not confirmed unused")
	}
	layout, fp := diskLayout(d)
	label, ok := deviceLabel(d)
	t.Log(serial, layout, label, d.State)
	if layout != "dmz" || fp != "" || !ok || label != serial {
		t.Fatal("format detection failed")
	}
}
