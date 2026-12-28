package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"strings"
	"unicode/utf8"
)

// Read only the 4KiB blocks needed to resolve Btrfs's 64KiB superblock.
// Geometry is specific to the two dm-zoned v1 metadata copies produced by
// initialize-dmz.py. Never activate a writable mapping just to inspect a label.
type blockReader func(uint64) []byte

func deviceLabel(d Disk) (label string, ok bool) {
	withDiskReader(d, func(g geometry, read blockReader) { label, ok = g.zonedLabel(read) })
	return
}

func (g geometry) metadataBase(readBlock blockReader) (uint64, bool) {
	le := binary.LittleEndian
	var base, gen uint64
	found := false
	for _, offset := range []uint64{0, g.copyZones * zoneBlocks} {
		b := readBlock(offset)
		if len(b) != 4096 || le.Uint32(b) != 0x445a4244 || le.Uint32(b[4:]) != 1 ||
			le.Uint64(b[16:]) != offset || uint64(le.Uint32(b[24:])) != 1+g.maps+g.bitmaps || le.Uint32(b[28:]) != reservedZones ||
			uint64(le.Uint32(b[32:])) != g.chunks || uint64(le.Uint32(b[36:])) != g.maps || uint64(le.Uint32(b[40:])) != g.bitmaps {
			continue
		}
		generation := le.Uint64(b[8:])
		sum := le.Uint32(b[44:])
		data := bytes.Clone(b)
		le.PutUint32(data[44:], 0)
		if ^crc32.Update(^uint32(generation), crc32.IEEETable, data) != sum {
			continue
		}
		if !found || generation > gen {
			base, gen, found = offset, generation, true
		}
	}
	return base, found
}

func (g geometry) zonedLabel(readBlock blockReader) (string, bool) {
	le := binary.LittleEndian
	base, found := g.metadataBase(readBlock)
	if !found {
		return "", false
	}
	m := readBlock(base + 1)
	if len(m) != 4096 {
		return "", false
	}
	// Logical block 16 belongs to chunk zero. Exactly one zone must own it.
	var physical uint64
	for _, zone := range []uint32{le.Uint32(m), le.Uint32(m[4:])} {
		if zone == 0xffffffff {
			continue
		}
		if uint64(zone) < 2*g.copyZones || uint64(zone) >= g.zones {
			return "", false
		}
		bitmap := readBlock(base + 1 + g.maps + bitmapBlocksPerZone*uint64(zone))
		if len(bitmap) != 4096 {
			return "", false
		}
		if bitmap[2]&1 != 0 {
			if physical != 0 {
				return "", false
			}
			physical = uint64(zone)*zoneBlocks + 16
		}
	}
	if physical == 0 {
		return "", false
	}
	b := readBlock(physical)
	if len(b) != 4096 || string(b[64:72]) != "_BHRfS_M" || le.Uint64(b[48:]) != 65536 {
		return "", false
	}
	if le.Uint16(b[196:]) != 0 || crc32.Checksum(b[32:], crc32.MakeTable(crc32.Castagnoli)) != le.Uint32(b) {
		return "", false
	}
	label, _, _ := bytes.Cut(b[299:555], []byte{0})
	if !utf8.Valid(label) {
		return "", false
	}
	return string(label), true
}

type suggestion struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Readable bool   `json:"readable"`
}

func uniqueName(label string, used map[string]bool, exists func(string) bool) string {
	if !validName(label) {
		label = "HC620"
	}
	for i := 0; i <= 1000; i++ {
		name := label
		if i > 0 {
			suffix := fmt.Sprintf("-%d", i)
			for len(label)+len(suffix) > 200 {
				_, n := utf8.DecodeLastRuneInString(label)
				label = label[:len(label)-n]
			}
			name = label + suffix
		}
		key := strings.ToLower(name)
		if !used[key] && !exists(name) {
			used[key] = true
			return name
		}
	}
	return ""
}

func suggestNames(disks []Disk, cfg map[string]Volume, selection string, readLabels bool) map[string]suggestion {
	result := map[string]suggestion{}
	used := map[string]bool{}
	for _, v := range cfg {
		used[strings.ToLower(v.Name)] = true
	}
	for _, entry := range entries("/volume1") {
		used[strings.ToLower(entry.Name())] = true
	}
	ids := strings.Split(selection, ",")
	if len(ids) > 64 {
		return result
	}
	for _, id := range ids {
		if _, ok := result[id]; ok {
			continue
		}
		for _, d := range disks {
			if d.WWID != id || d.State != "available" {
				continue
			}
			var label string
			var ok bool
			if readLabels {
				label, ok = deviceLabel(d)
			}
			name := uniqueName(label, used, func(name string) bool {
				if _, err := os.Lstat("/volume1/" + name); err == nil {
					return true
				}
				_, err := command("synoshare", "--get", name)
				return err == nil
			})
			result[id] = suggestion{name, label, ok}
		}
	}
	return result
}
