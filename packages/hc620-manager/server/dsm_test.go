package main

import (
	"encoding/json"
	"testing"
)

func TestDiskMetadata(t *testing.T) {
	for _, tc := range []struct {
		json  string
		slot  int
		bytes uint64
	}{
		{`{"slot_id":3,"size_total":"14000519643136"}`, 3, 14000519643136},
		{`{"slot_id":"2","size_total":123}`, 2, 123},
		{`{"slot_id":null,"size_total":null}`, 0, 0},
	} {
		var record map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tc.json), &record); err != nil {
			t.Fatal(err)
		}
		info := diskMetadata("sata3", record)
		if info.ID != "sata3" || info.Slot != tc.slot || info.Bytes != tc.bytes {
			t.Errorf("unexpected metadata: %+v", info)
		}
	}
}

func TestUnusedRecordRequiresExplicitOwnership(t *testing.T) {
	for _, tc := range []struct {
		data   string
		unused bool
	}{
		{`{"used_by":"","status":"normal"}`, true},
		{`{"used_by":"pool_1","status":"normal"}`, false},
		{`{"used_by":null,"status":"normal"}`, false},
		{`{"status":"normal"}`, false},
		{`{"used_by":"","status":"unknown"}`, false},
	} {
		var record map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tc.data), &record); err != nil {
			t.Fatal(err)
		}
		if unusedRecord(record) != tc.unused {
			t.Errorf("unexpected ownership decision for %s", tc.data)
		}
	}
}

func TestUnlistedZonedIdentity(t *testing.T) {
	const id = "naa.5000cca012345678"
	if !zonedIdentityAbsent("DEMO1234", id, `{"disks":[{"id":"sata1"}]}`) {
		t.Fatal("unlisted drive rejected")
	}
	// Two drives can share a model. Only a matching serial or WWID identifies this drive.
	if !zonedIdentityAbsent("DEMO1234", id, `{"model":"HSH721414ALE6M4","serial":"DEMO5678"}`) {
		t.Fatal("a different drive with the same model blocked discovery")
	}
	for _, ref := range []string{"demo1234", "5000CCA012345678"} {
		if zonedIdentityAbsent("DEMO1234", id, ref) {
			t.Fatal("ignored DSM identity", ref)
		}
	}
	if zonedIdentityAbsent("", id, "") || zonedIdentityAbsent("DEMO1234", "naa.123", "") {
		t.Fatal("incomplete identity accepted")
	}
}
