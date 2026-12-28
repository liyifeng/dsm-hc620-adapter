package main

import (
	"encoding/binary"
	"testing"
)

func TestZonedGeometry(t *testing.T) {
	for _, tc := range []struct{ zones, copies, chunks, maps uint64 }{
		{52156, 2, 52136, 102}, // original HC620
		{16384, 1, 16366, 32},
		{81920, 3, 81898, 160},
	} {
		g, ok := diskGeometry(tc.zones * zoneBytes)
		if !ok || g.copyZones != tc.copies || g.chunks != tc.chunks || g.maps != tc.maps || g.bitmaps != tc.zones*2 || g.mapSectors() != tc.chunks*524288 {
			t.Fatalf("unexpected geometry: %+v", g)
		}
	}
	for _, size := range []uint64{0, 18 * zoneBytes, 52156*zoneBytes - 512, ^uint64(0)} {
		if _, ok := diskGeometry(size); ok {
			t.Fatalf("accepted %d bytes", size)
		}
	}
}

func TestNativeLogicalReads(t *testing.T) {
	const size = uint64(27344764928 * 512)
	be := binary.BigEndian
	for _, logical := range []uint32{512, 1024, 2048, 4096} {
		execute := func(cdb [16]byte, n int) []byte {
			out := make([]byte, n)
			switch cdb[0] {
			case 0x9e:
				if cdb[1] != 0x10 || be.Uint32(cdb[10:]) != 32 || n != 32 {
					t.Fatal(cdb)
				}
				be.PutUint64(out, size/uint64(logical)-1)
				be.PutUint32(out[8:], logical)
			case 0x95:
				if be.Uint32(cdb[10:]) != uint32(n) || cdb[14] != 0x80 {
					t.Fatal(cdb)
				}
				be.PutUint32(out, 64)
				out[64] = 1
				be.PutUint64(out[72:], zoneBytes/uint64(logical))
				return out[:128]
			case 0x88:
				if n != 4096 || be.Uint64(cdb[2:])*uint64(logical) != 2*zoneBytes || be.Uint32(cdb[10:])*logical != 4096 {
					t.Fatalf("logical %d read: %v", logical, cdb)
				}
			default:
				t.Fatal(cdb)
			}
			return out
		}
		called := false
		inspectSCSI(Disk{Model: "OtherVendor-ZBC"}, execute, func(g geometry, read blockReader) {
			called = true
			if g.mapSectors() != 27334279168 || len(read(2*zoneBlocks)) != 4096 || read(size/4096) != nil {
				t.Fatal(g)
			}
		})
		if !called {
			t.Fatalf("refused logical size %d", logical)
		}
		inspectSCSI(Disk{Bytes: size - 4096}, execute, func(geometry, blockReader) { t.Fatal("mismatched capacity accepted") })
		inspectSCSI(Disk{logicalBytes: logical * 2}, execute, func(geometry, blockReader) { t.Fatal("mismatched logical size accepted") })
	}
}

func TestRejectInvalidSCSIResponses(t *testing.T) {
	for _, logical := range []uint32{0, 520, 4096, 8192} {
		inspectSCSI(Disk{}, func(cdb [16]byte, n int) []byte {
			b := make([]byte, n)
			switch cdb[0] {
			case 0x9e:
				binary.BigEndian.PutUint64(b, 52156*zoneBlocks-1)
				binary.BigEndian.PutUint32(b[8:], logical)
			case 0x95:
				if logical != 4096 {
					t.Fatal("invalid block size accepted")
				}
				return b[:127]
			default:
				t.Fatal("data read after malformed report")
			}
			return b
		}, func(geometry, blockReader) { t.Fatal("unverified disk accepted") })
	}
	if _, _, ok := parseCapacity(make([]byte, 31)); ok {
		t.Fatal("short capacity")
	}
}
