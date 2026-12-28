package main

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strconv"
)

// SCSI uses native LBAs, sysfs and device-mapper count 512-byte sectors,
// and the dm-zoned v1 metadata is addressed in 4 KiB blocks.
const (
	sectorBytes         = 512
	blockBytes          = 4096
	zoneBlocks          = 65536 // 256 MiB zones
	zoneBytes           = zoneBlocks * blockBytes
	reservedZones       = 16
	bitmapBlocksPerZone = zoneBlocks / (blockBytes * 8)
)

type geometry struct {
	zones, copyZones, chunks, maps, bitmaps uint64
}

func diskGeometry(size uint64) (geometry, bool) {
	n := size / zoneBytes
	if size%zoneBytes != 0 || n <= reservedZones+2 {
		return geometry{}, false
	}
	// Keep the two metadata copies and the reclaim reserve out of the map.
	bitmaps := n * bitmapBlocksPerZone
	ceil := func(x, d uint64) uint64 { return (x + d - 1) / d }
	estimate := n - ceil(bitmaps, zoneBlocks) - reservedZones
	copies := ceil(1+ceil(estimate, blockBytes/8)+bitmaps, zoneBlocks)
	if n <= 2*copies+reservedZones {
		return geometry{}, false
	}
	chunks := n - 2*copies - reservedZones
	maps := ceil(chunks, blockBytes/8)
	if ceil(1+maps+bitmaps, zoneBlocks) != copies || 1+maps+bitmaps > 0xffffffff {
		return geometry{}, false
	}
	return geometry{n, copies, chunks, maps, bitmaps}, true
}

func (g geometry) mapSectors() uint64 { return g.chunks * (zoneBytes / sectorBytes) }

// READ CAPACITY(16) reports the last LBA, not a block count. This is also
// available via sg before the private block driver has bound to the device.
func parseCapacity(data []byte) (size uint64, logical uint32, ok bool) {
	if len(data) != 32 {
		return 0, 0, false
	}
	logical = binary.BigEndian.Uint32(data[8:])
	count := binary.BigEndian.Uint64(data) + 1
	if logical < sectorBytes || blockBytes%logical != 0 || count == 0 || count > ^uint64(0)/uint64(logical) {
		return 0, 0, false
	}
	return count * uint64(logical), logical, true
}

func readBlockCDB(block uint64, logical uint32) [16]byte {
	var cdb [16]byte
	cdb[0] = 0x88 // READ(16)
	count := blockBytes / logical
	binary.BigEndian.PutUint64(cdb[2:], block*uint64(count))
	binary.BigEndian.PutUint32(cdb[10:], count)
	return cdb
}

// Both initial activation and boot-time restore use this read-only check.
// Never trust an unverified chunk count from the disk as a dm table length.
func mappingSectors(path, id string) (uint64, error) {
	if !rawPath.MatchString(path) || !validID.MatchString(id) {
		return 0, fmt.Errorf("invalid mapping device")
	}
	base := "/sys/block/" + filepath.Base(path)
	if read(base+"/device/type") != "20" || read(base+"/device/wwid") != id {
		return 0, fmt.Errorf("mapping device identity mismatch")
	}
	n, err := strconv.ParseUint(read(base+"/size"), 10, 64)
	device, linkErr := filepath.EvalSymlinks(base + "/device")
	if err != nil || n == 0 || n > ^uint64(0)/sectorBytes || linkErr != nil {
		return 0, fmt.Errorf("cannot resolve zoned disk capacity or SCSI address")
	}
	logical, err := strconv.ParseUint(read(base+"/queue/logical_block_size"), 10, 32)
	if err != nil || logical == 0 {
		return 0, fmt.Errorf("cannot resolve logical block size")
	}
	var length uint64
	d := Disk{WWID: id, Address: filepath.Base(device), Bytes: n * sectorBytes, logicalBytes: uint32(logical)}
	withDiskReader(d, func(g geometry, read blockReader) {
		if _, valid := g.metadataBase(read); valid {
			length = g.mapSectors()
		}
	})
	if length == 0 {
		return 0, fmt.Errorf("unrecognized dm-zoned metadata for this device")
	}
	return length, nil
}

// Inspect the same sg descriptor throughout. Do not guess 512 bytes if
// READ CAPACITY fails or disagrees with the bound block device.
func inspectSCSI(d Disk, execute func([16]byte, int) []byte, inspect func(geometry, blockReader)) {
	rc := [16]byte{0x9e, 0x10, 13: 32}
	size, logical, ok := parseCapacity(execute(rc, 32))
	if !ok || d.Bytes != 0 && d.Bytes != size || d.logicalBytes != 0 && d.logicalBytes != logical {
		return
	}
	g, ok := diskGeometry(size)
	if !ok {
		return
	}
	// A partial REPORT ZONES must start with a conventional 256 MiB zone.
	report := [16]byte{0x95, 12: 2, 14: 0x80}
	z := execute(report, 512)
	if len(z) < 128 || binary.BigEndian.Uint32(z) < 64 || z[64]&15 != 1 ||
		binary.BigEndian.Uint64(z[80:]) != 0 || binary.BigEndian.Uint64(z[72:]) != zoneBytes/uint64(logical) {
		return
	}
	inspect(g, func(block uint64) []byte {
		if block >= size/blockBytes {
			return nil
		}
		b := execute(readBlockCDB(block, logical), blockBytes)
		if len(b) != blockBytes {
			return nil
		}
		return b
	})
}
