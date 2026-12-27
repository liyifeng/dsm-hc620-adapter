package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFormatLayout(t *testing.T) {
	first := make([]byte, 4096)
	backup := make([]byte, 4096)
	read := func(block uint64) []byte {
		switch block {
		case 0:
			return first
		case 2 * zoneBlocks:
			return backup
		}
		return make([]byte, 4096)
	}
	check := func(want string, eligible bool) {
		t.Helper()
		got, fp := classifyLayout(read)
		if got != want || (fp != "") != eligible {
			t.Fatalf("%s: got %s fingerprint %q", want, got, fp)
		}
	}
	check("blank", true)
	_, fp := classifyLayout(read)
	if fp != fmt.Sprintf("%x", sha256.Sum256(make([]byte, 6*4096))) {
		t.Fatal("wrong fingerprint")
	}
	if layout, _ := classifyLayout(func(uint64) []byte { return nil }); layout != "unknown" {
		t.Fatal("read error accepted")
	}
	copy(first[512:], "EFI PART")
	check("unknown", false)
	clear(first)
	le := binary.LittleEndian
	copy(first[64:], "_BHRfS_M")
	le.PutUint64(first[48:], 65536)
	le.PutUint64(first[136:], 1)
	le.PutUint64(first[188:], 0x1341)
	checksum := func() { le.PutUint32(first, crc32.Checksum(first[32:], crc32.MakeTable(crc32.Castagnoli))) }
	checksum()
	check("native", true)
	first[0] ^= 1
	check("unknown", false)
	le.PutUint64(first[136:], 2)
	checksum()
	check("unknown", false)
	le.PutUint64(first[136:], 1)
	le.PutUint64(first[188:], 0x169)
	checksum()
	check("unknown", false)
	clear(first)
	copy(backup, "DBZD")
	check("unknown", false)
	for i, n := range []uint32{0x445a4244, 1, 1, 0, 2 * zoneBlocks, 0, 104415, 16, 52136, 102, 104312} {
		le.PutUint32(backup[i*4:], n)
	}
	le.PutUint32(backup[44:], ^crc32.Update(^uint32(1), crc32.IEEETable, backup))
	check("dmz", false)
}

func TestFormatSingleConfirmedDisk(t *testing.T) {
	ran := make(chan Operation, 1)
	w := &Worker{jobs: map[string]*Job{}, perform: func(op Operation, id string) error { ran <- op; return nil }, record: func(Job) {}}
	grant, _, err := w.grants.issue("admin", "session", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	op := Operation{Action: "format", Actor: "admin", IDs: []string{"disk"}, Serial: "SERIAL01", Fingerprint: strings.Repeat("a", 64)}
	submit := func(request Operation, token string, want int) {
		t.Helper()
		b, _ := json.Marshal(request)
		r := httptest.NewRequest("POST", "/operations", bytes.NewReader(b))
		r.Header.Set("X-HC620-Session", "session")
		r.Header.Set("X-Operation-Grant", token)
		out := httptest.NewRecorder()
		w.handler().ServeHTTP(out, r)
		if out.Code != want {
			t.Fatalf("got %d: %s", out.Code, out.Body.String())
		}
	}
	submit(op, "", 403)
	for _, invalid := range []func(*Operation){
		func(o *Operation) { o.IDs = []string{"a", "b"} },
		func(o *Operation) { o.Serial = "" },
		func(o *Operation) { o.Fingerprint = "" },
		func(o *Operation) { o.Names = map[string]string{"disk": "x"} },
	} {
		copy := op
		invalid(&copy)
		submit(copy, grant, 400)
	}
	submit(op, grant, 202)
	select {
	case got := <-ran:
		if got.Serial != op.Serial || got.IDs[0] != "disk" {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("format not scheduled")
	}
}
