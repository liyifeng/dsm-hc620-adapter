package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var formatSerial = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{3,31}$")
var fingerprintPattern = regexp.MustCompile("^[0-9a-f]{64}$")
var rawPath = regexp.MustCompile("^/dev/hc620_[0-9]+$")
var fsType = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]{0,63}$`)

func scsiPath(d Disk) string { return filepath.Join("/sys/class/scsi_device", d.Address, "device") }

func validFormatRequest(op Operation) bool {
	return op.Action == "format" && len(op.IDs) == 1 && len(op.Names) == 0 &&
		formatSerial.MatchString(op.Serial) && fingerprintPattern.MatchString(op.Fingerprint)
}

func diskLayout(d Disk) (string, string) {
	layout, fp := "read_error", ""
	withDiskReader(d, func(g geometry, read blockReader) { layout, fp, _ = g.classifyLayout(read) })
	return layout, fp
}

// Use the same sampled blocks for identification and confirmation, even before
// the private block driver binds. A filesystem name never authorizes a write.
func (g geometry) classifyLayout(read blockReader) (string, string, string) {
	if _, ok := g.metadataBase(read); ok {
		return "dmz", "", ""
	}
	sum := sha256.New()
	var first, second, at64K []byte
	var zero [4096]byte
	empty := true
	// Keep in sync with initialize-dmz.py's final check under O_EXCL.
	for _, i := range []uint64{0, 1, 16, 16384, zoneBlocks, max(2, g.copyZones) * zoneBlocks} {
		b := read(i)
		if len(b) != 4096 {
			return "read_error", "", ""
		}
		if (i == 0 || i >= zoneBlocks) && string(b[:4]) == "DBZD" {
			return "unknown", "", ""
		}
		switch i {
		case 0:
			first = b
		case 1:
			second = b
		case 16:
			at64K = b
		}
		empty = empty && bytes.Equal(b, zero[:])
		sum.Write(b)
	}
	fp := fmt.Sprintf("%x", sum.Sum(nil))
	if empty {
		return "blank", fp, ""
	}
	le := binary.LittleEndian
	if string(first[64:72]) == "_BHRfS_M" && le.Uint64(first[48:]) == 65536 &&
		le.Uint64(first[136:]) == 1 && le.Uint64(first[188:])&(1<<12) != 0 &&
		le.Uint16(first[196:]) == 0 && crc32.Checksum(first[32:], crc32.MakeTable(crc32.Castagnoli)) == le.Uint32(first) {
		return "native", fp, "Btrfs"
	}
	var fs string
	switch {
	case le.Uint32(first[1024:]) == 0xf2f52010 || le.Uint32(second[1024:]) == 0xf2f52010:
		fs = "F2FS"
	case string(first[64:72]) == "_BHRfS_M" || string(at64K[64:72]) == "_BHRfS_M":
		fs = "Btrfs"
	case string(first[:4]) == "XFSB":
		fs = "XFS"
	case string(first[3:11]) == "NTFS    ":
		fs = "NTFS"
	case string(first[3:11]) == "EXFAT   ":
		fs = "exFAT"
	case string(first[:6]) == "LUKS\xba\xbe":
		fs = "LUKS"
	}
	return "foreign", fp, fs
}

// For other signatures ask DSM's read-only probe, never a browser-supplied path.
func probeFilesystem(d Disk) string {
	blocks := entries(filepath.Join(scsiPath(d), "block"))
	if len(blocks) != 1 {
		return ""
	}
	name := blocks[0].Name()
	path := "/dev/" + name
	if !rawPath.MatchString(path) || read("/sys/block/"+name+"/device/wwid") != d.WWID {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "blkid", "-p", "-s", "TYPE", "-o", "value", path).Output()
	if typ := strings.TrimSpace(string(out)); err == nil && fsType.MatchString(typ) {
		return typ
	}
	return ""
}

func formatAllowed(op Operation, layout, fp string) bool {
	if !validFormatRequest(op) || fp != op.Fingerprint {
		return false
	}
	if op.Force {
		return layout == "foreign"
	}
	return layout == "native" || layout == "blank"
}

func formatDisk(d Disk, op Operation) (retErr error) {
	if !validFormatRequest(op) || op.IDs[0] != d.WWID || d.State != "available" ||
		scsiSerial(scsiPath(d)) != op.Serial {
		return fmt.Errorf("disk unavailable or serial mismatch")
	}
	if err := checkRuntime(); err != nil {
		return err
	}
	const script = target + "/runtime/initialize-dmz.py"
	const python = "/usr/bin/python3"
	const mkfs = "/usr/sbin/mkfs.btrfs"
	if _, err := command(mkfs, "-V"); err != nil {
		return err
	}
	if _, err := command(python, "-I", "-B", script, "--help"); err != nil {
		return err
	}
	name := mapFor(d.WWID)
	path := "/dev/mapper/" + name
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("mapping already exists or is inaccessible")
	}
	raw, err := command(helper, "prepare", d.WWID)
	if err != nil {
		return err
	}
	if err = markRuntime(); err != nil {
		return err
	}
	cfg, err := configs()
	if err != nil {
		return err
	}
	current, err := requireDisk(d.WWID, cfg)
	if err != nil {
		return err
	}
	g, supported := diskGeometry(current.Bytes)
	if !supported || !rawPath.MatchString(raw) || current.Address != d.Address || current.State != "available" ||
		read("/sys/block/"+filepath.Base(raw)+"/device/wwid") != d.WWID || scsiSerial(scsiPath(current)) != op.Serial {
		return fmt.Errorf("disk changed or in use")
	}
	layout, fp := diskLayout(current)
	if !formatAllowed(op, layout, fp) {
		return fmt.Errorf("disk layout changed, refresh the list")
	}
	args := []string{"-I", "-B", script, "--disk", raw, "--wwid", d.WWID, "--serial", op.Serial, "--fingerprint", fp, "--reset", "--write"}
	if op.Force {
		args = append(args, "--force-foreign")
	}
	if _, err = command(python, args...); err != nil {
		return fmt.Errorf("dm-zoned initialization failed: %w", err)
	}
	// Only create a new filesystem on the mapping of this freshly initialized disk.
	// Do not use mkfs -f, reuse a previous mapping, register a share or enable automount.
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("unexpected mapping after initialization")
	}
	if _, err = command(helper, "map", d.WWID); err != nil {
		return fmt.Errorf("dm-zoned created, mapping failed: %w", err)
	}
	defer func() {
		if _, e := command("dmsetup", "remove", name); e != nil {
			retErr = errors.Join(retErr, e)
		}
	}()
	table, err := command("dmsetup", "table", name)
	dev := read("/sys/block/" + filepath.Base(raw) + "/dev")
	if err != nil || !deviceNumber.MatchString(dev) || table != fmt.Sprintf("0 %d hc620-zoned %s", g.mapSectors(), dev) ||
		read("/sys/block/"+filepath.Base(raw)+"/device/wwid") != d.WWID || scsiSerial(scsiPath(d)) != op.Serial {
		return fmt.Errorf("mapping verification failed, refusing mkfs")
	}
	if _, err = command(mkfs, "-K", "-m", "single", "-d", "single", "-L", op.Serial, path); err != nil {
		return fmt.Errorf("dm-zoned created, Btrfs creation failed: %w", err)
	}
	fs, err := command("blkid", "-p", "-s", "TYPE", "-o", "value", path)
	if err != nil || fs != "btrfs" {
		return fmt.Errorf("could not verify new Btrfs volume")
	}
	return nil
}
