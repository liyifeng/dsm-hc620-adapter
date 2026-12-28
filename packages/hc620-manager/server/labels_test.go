package main

import (
	"encoding/binary"
	"hash/crc32"
	"strings"
	"testing"
)

func TestNameSuggestions(t *testing.T) {
	used := map[string]bool{"hc620": true, "photos": true}
	exists := func(name string) bool { return name == "HC620-1" }
	for _, pair := range [][2]string{{"", "HC620-2"}, {"../disk", "HC620-3"}, {"Photos", "Photos-1"}, {"Photos", "Photos-2"}, {"备份", "备份"}} {
		if got := uniqueName(pair[0], used, exists); got != pair[1] {
			t.Fatalf("got %s want %s", got, pair[1])
		}
	}
	label := strings.Repeat("盘", 66) + "xx"
	used[label] = true
	if got := uniqueName(label, used, exists); !validName(got) || !strings.HasSuffix(got, "-1") {
		t.Fatal(got)
	}
}
func TestLabelFromZonedMetadata(t *testing.T) {
	g, _ := diskGeometry(27344764928 * 512)
	le := binary.LittleEndian
	blocks := map[uint64][]byte{}
	readBlock := func(i uint64) []byte { return blocks[i] }
	const base = 2 * zoneBlocks
	for _, off := range []uint64{0, base} {
		sb := make([]byte, 4096)
		gen := uint32(1 + off/base)
		for i, n := range []uint32{0x445a4244, 1, gen, 0, uint32(off), 0, 104415, 16, 52136, 102, 104312} {
			le.PutUint32(sb[i*4:], n)
		}
		sum := gen
		for _, v := range sb {
			sum ^= uint32(v)
			for k := 0; k < 8; k++ {
				if sum&1 == 1 {
					sum = sum>>1 ^ 0xedb88320
				} else {
					sum >>= 1
				}
			}
		}
		le.PutUint32(sb[44:], sum)
		blocks[off] = sb
	}
	m := make([]byte, 4096)
	le.PutUint32(m, 100)
	le.PutUint32(m[4:], 7)
	blocks[base+1] = m
	blocks[base+103+200] = make([]byte, 4096)
	bitmap := make([]byte, 4096)
	bitmap[2] = 1
	blocks[base+103+14] = bitmap
	fs := make([]byte, 4096)
	copy(fs[64:], "_BHRfS_M")
	le.PutUint64(fs[48:], 65536)
	copy(fs[299:], "照片")
	le.PutUint32(fs, crc32.Checksum(fs[32:], crc32.MakeTable(crc32.Castagnoli)))
	blocks[7*zoneBlocks+16] = fs
	if name, ok := g.zonedLabel(readBlock); !ok || name != "照片" {
		t.Errorf("label=%s, valid=%t", name, ok)
	}
	fs[299] ^= 1
	if _, ok := g.zonedLabel(readBlock); ok {
		t.Fatal("corrupt label accepted")
	}
	blocks[base][44] ^= 1
	if _, ok := g.zonedLabel(readBlock); ok {
		t.Fatal("corrupt dm-zoned header accepted")
	}
}
