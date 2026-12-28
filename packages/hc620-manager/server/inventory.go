package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var validID = regexp.MustCompile(`^[a-zA-Z0-9_.:][a-zA-Z0-9_.:-]{0,199}$`)
var validUser = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@-]{0,63}$`)
var deviceNumber = regexp.MustCompile(`^[0-9]+:[0-9]+$`)

type Volume struct {
	WWID      string `json:"wwid"`
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	Map       string `json:"map"`
	ShareUser string `json:"-"`
}
type Disk struct {
	logicalBytes uint32 // verified against READ CAPACITY when mapping a bound disk
	Layout       string `json:"layout,omitempty"`
	Filesystem   string `json:"filesystem,omitempty"`
	Fingerprint  string `json:"fingerprint,omitempty"`
	Serial       string `json:"serial"`
	WWID         string `json:"wwid"`
	Address      string `json:"address"`
	Model        string `json:"model"`
	Bytes        uint64 `json:"bytes"`
	Name         string `json:"name"`
	State        string `json:"state"`
	Slot         int    `json:"slot"`
	DSMID        string `json:"dsm_id"`
}

func read(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}
func entries(path string) []os.DirEntry {
	e, _ := os.ReadDir(path)
	return e
}

// A raw block device may be mounted or used as swap without having holders.
// Compare device numbers so aliases under /dev cannot hide that use.
func rawDeviceUnused(base, sysBlock, mountInfo, swaps string) bool {
	number := read(filepath.Join(base, "dev"))
	if !deviceNumber.MatchString(number) {
		return false
	}
	mounts, err := os.ReadFile(mountInfo)
	if err != nil || len(mounts) == 0 {
		return false
	}
	for _, line := range strings.Split(strings.TrimSpace(string(mounts)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || !deviceNumber.MatchString(fields[2]) || fields[2] == number {
			return false
		}
	}
	swapData, err := os.ReadFile(swaps)
	if err != nil {
		return false
	}
	lines := strings.Split(strings.TrimSpace(string(swapData)), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "Filename") {
		return false
	}
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return false
		}
		path := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`).Replace(fields[0])
		if fields[1] == "file" {
			continue // Its backing filesystem is already covered by mountinfo.
		}
		if fields[1] != "partition" {
			return false
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return false
		}
		swapNumber := read(filepath.Join(sysBlock, filepath.Base(resolved), "dev"))
		if !deviceNumber.MatchString(swapNumber) || swapNumber == number {
			return false
		}
	}
	return true
}

// Reject disks with partitions, foreign block devices or foreign holders.
// DSM RAID, cache and storage members normally expose partitions or holders.
// An unreadable topology is an error, never evidence that a disk is free.
func freeTopology(device string, ownMap string) bool {
	blocks, err := os.ReadDir(filepath.Join(device, "block"))
	if os.IsNotExist(err) {
		return true
	} // TYPE_ZBC before our driver binds
	if err != nil || len(blocks) == 0 {
		return false
	}
	for _, block := range blocks {
		name := block.Name()
		if !strings.HasPrefix(name, "hc620_") {
			return false
		}
		base := filepath.Join("/sys/class/block", name)
		if !rawDeviceUnused(base, "/sys/class/block", "/proc/self/mountinfo", "/proc/swaps") {
			return false
		}
		children, err := os.ReadDir(base)
		if err != nil {
			return false
		}
		for _, child := range children {
			if _, err := os.Stat(filepath.Join(base, child.Name(), "partition")); err == nil {
				return false
			}
		}
		holders, err := os.ReadDir(filepath.Join(base, "holders"))
		if err != nil {
			return false
		}
		for _, holder := range holders {
			if ownMap == "" || read(filepath.Join("/sys/class/block", holder.Name(), "dm/name")) != ownMap {
				return false
			}
		}
	}
	return true
}
func inventory(config map[string]Volume) ([]Disk, error) {
	return inventoryAt("/sys/class/scsi_device", config)
}

func inventoryAt(root string, config map[string]Volume) ([]Disk, error) {
	devices, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	result := []Disk{}
	counts := map[string]int{}
	candidates := []Disk{}
	for _, entry := range devices {
		device := filepath.Join(root, entry.Name(), "device")
		if read(filepath.Join(device, "type")) != "20" {
			continue
		}
		id := read(filepath.Join(device, "wwid"))
		if !validID.MatchString(id) {
			continue
		}
		counts[id]++
		vol := config[id]
		if !freeTopology(device, vol.Map) {
			continue
		}
		var sectors uint64
		for _, b := range entries(filepath.Join(device, "block")) {
			n, _ := strconv.ParseUint(read(filepath.Join("/sys/class/block", b.Name(), "size")), 10, 64)
			sectors += n
		}
		// sysfs size is always in 512-byte units, even on a 4Kn device.
		// Leave unknown capacity at zero until DSM or READ CAPACITY supplies it.
		state := "available"
		if vol.WWID != "" {
			state = "offline"
		}
		candidates = append(candidates, Disk{WWID: id, Address: entry.Name(), Model: read(filepath.Join(device, "model")), Bytes: sectors * sectorBytes, Name: vol.Name, State: state})
	}
	for _, d := range candidates {
		if counts[d.WWID] != 1 {
			continue
		}
		if v, ok := config[d.WWID]; ok && mounted(v) {
			d.State = "mounted"
		}
		result = append(result, d)
	}
	return result, nil
}
func requireDisk(id string, config map[string]Volume) (Disk, error) {
	if !validID.MatchString(id) {
		return Disk{}, fmt.Errorf("invalid WWID")
	}
	ds, err := inventory(config)
	if err != nil {
		return Disk{}, err
	}
	for _, d := range ds {
		if d.WWID == id {
			return d, nil
		}
	}
	return Disk{}, fmt.Errorf("disk absent, ambiguous or in use: %s", id)
}
func diskPresent(id string) bool {
	for _, entry := range entries("/sys/class/scsi_device") {
		if read(filepath.Join("/sys/class/scsi_device", entry.Name(), "device", "wwid")) == id {
			return true
		}
	}
	return false
}
