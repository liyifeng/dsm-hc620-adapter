package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

type removalPlan struct {
	Volumes  []Disk `json:"volumes"`
	Revision string `json:"revision"`
}

func revision(cfg map[string]Volume) string {
	// JSON orders map keys. Include volume UUID and map, not just display names.
	data, _ := json.Marshal(cfg)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func previewRemoval(cfg map[string]Volume) removalPlan {
	plan := removalPlan{Revision: revision(cfg), Volumes: []Disk{}}
	live, _ := inventory(cfg)
	for id, v := range cfg {
		d := Disk{WWID: id, Name: v.Name, State: "offline"}
		for _, disk := range live {
			if disk.WWID == id {
				d = disk
				d.Serial = scsiSerial(filepath.Join("/sys/class/scsi_device", disk.Address, "device"))
				break
			}
		}
		plan.Volumes = append(plan.Volumes, d)
	}
	sort.Slice(plan.Volumes, func(i, j int) bool { return plan.Volumes[i].WWID < plan.Volumes[j].WWID })
	return plan
}

// The recovery helper runs independently of the service being removed.
// Every target is fixed here or derived from root-owned validated configs.
type cleanupHost struct {
	run       func(string, ...string) (string, error)
	request   func(string) error
	config    func() (map[string]Volume, error)
	offline   func() error
	disable   func(string) error
	unload    func() error
	diskCheck func() error
	root      string
}

func localCleanup() cleanupHost {
	return cleanupHost{command, rootRequest, configs, quiesce, disableDisk, unloadModules, func() error { return checkDiskResidue("/") }, "/"}
}
func (h cleanupHost) path(p string) string { return filepath.Join(h.root, p) }
func (h cleanupHost) state(unit string) (string, error) {
	s, err := h.run("systemctl", "is-active", unit)
	switch s {
	case "inactive", "failed", "unknown", "active":
		return s, nil
	default:
		return "", fmt.Errorf("无法安全确认服务状态 / Check service state: %s %s (%v)", unit, s, err)
	}
}
func (h cleanupHost) system(args ...string) error {
	_, err := h.run("systemctl", args...)
	return err
}
func removeFile(p string) error {
	err := os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (h cleanupHost) remove(expected string, progress func(string)) error {
	progress("check")
	cfg, err := h.config()
	if err != nil {
		return err
	}
	if revision(cfg) != expected {
		return fmt.Errorf("磁盘配置已变化，请重新确认 / Volume configuration changed")
	}
	if err := checkRemovalMounts(h.root); err != nil {
		return err
	}
	for _, v := range cfg {
		if err := h.checkShare(v); err != nil {
			return err
		}
	}
	active, err := h.state(mainUnit)
	if err != nil {
		return err
	}
	progress("unmount")
	// Do not rely on ExecStop: systemd can kill the process even if it fails.
	if active == "active" {
		if err = h.request("/package-stop"); err != nil {
			return fmt.Errorf("任务进行中或磁盘被占用，请关闭访问后重试 / Service busy: %w", err)
		}
	} else if len(cfg) > 0 {
		if err = h.offline(); err != nil {
			return fmt.Errorf("无法安全卸载，请关闭磁盘访问后重试 / Volume busy: %w", err)
		}
	}
	// A job could have finished between the first read and the worker barrier.
	cfg, err = h.config()
	if err != nil || revision(cfg) != expected {
		if active == "active" {
			_ = h.request("/package-start")
		}
		return fmt.Errorf("磁盘配置已变化，请重新确认 / Volume configuration changed")
	}
	if err = os.WriteFile(h.path(removalMarker), []byte("pending\n"), 0600); err != nil {
		return err
	}
	progress("stop")
	for _, unit := range []string{mainUnit, guardUnit} {
		state, err := h.state(unit)
		if err != nil {
			return err
		}
		if state == "active" {
			if err = h.system("stop", unit); err != nil {
				return err
			}
			if state, err = h.state(unit); err != nil || state == "active" {
				return fmt.Errorf("service did not stop: %s", unit)
			}
		}
		if _, err = os.Lstat(h.path(unitDir + unit)); err == nil {
			if err = h.system("disable", unit); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	progress("shares")
	for id, v := range cfg {
		if err = h.checkShare(v); err != nil {
			return err
		}
		if err = h.disable(id); err != nil {
			return fmt.Errorf("%s /volume1/%s: %w", id, v.Name, err)
		}
	}
	if remaining, e := h.config(); e != nil || len(remaining) != 0 {
		return fmt.Errorf("仍有未清理的卷 / Volume cleanup incomplete")
	}
	if err = h.diskCheck(); err != nil {
		return err
	}
	progress("files")
	if err = h.unload(); err != nil {
		return err
	}
	for _, unit := range []string{mainUnit, guardUnit} {
		link := h.path("/etc/systemd/system/multi-user.target.wants/" + unit)
		if dst, e := os.Readlink(link); e == nil {
			if filepath.Clean(filepath.Join(filepath.Dir(link), dst)) != h.path(unitDir+unit) && dst != unitDir+unit {
				return fmt.Errorf("unexpected unit link: %s", link)
			}
			if err = removeFile(link); err != nil {
				return err
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		if err = removeFile(h.path(unitDir + unit)); err != nil {
			return err
		}
	}
	if err = h.system("daemon-reload"); err != nil {
		return err
	}
	for _, path := range []string{socket, gatewaySocket, webMarker, stateDir + "/paused"} {
		if err = removeFile(h.path(path)); err != nil {
			return err
		}
	}
	if err = checkRemovalMounts(h.root); err != nil {
		return err
	}
	if err = os.RemoveAll(h.path(target)); err != nil {
		return err
	}
	if err = removeFile(h.path(removalMarker)); err != nil {
		return err
	}
	progress("verify")
	return checkResidue(h.root, h.state)
}

func checkRemovalMounts(root string) error {
	b, err := os.ReadFile(filepath.Join(root, "proc/mounts"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) > 1 && (f[1] == target || strings.HasPrefix(f[1], target+"/")) {
			return fmt.Errorf("unexpected mount under %s", target)
		}
	}
	return nil
}

func (h cleanupHost) checkShare(v Volume) error {
	info, err := h.run("synoshare", "--get", v.Name)
	if err == nil && ownedShare(info, v) {
		return nil
	}
	if err != nil {
		return h.checkAbsent(v)
	}
	return fmt.Errorf("无法确认共享归属 / Cannot verify share ownership: %s", v.Name)
}
func (h cleanupHost) checkAbsent(v Volume) error {
	// A previous attempt may already have deleted the share. Require a
	// successful enumeration before treating a failed lookup as absence.
	names, e := h.run("synoshare", "--enum", "ALL")
	if e == nil && !strings.Contains(strings.ToLower(names), strings.ToLower(v.Name)) {
		return nil
	}
	return fmt.Errorf("无法确认共享归属 / Cannot verify share ownership: %s", v.Name)
}

func removalCLI(args []string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("root required")
	}
	// Use the matching copy staged with this helper if the old runtime is damaged.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	mounter = filepath.Join(filepath.Dir(filepath.Dir(exe)), "runtime/hc620-sa6400-direct")
	lock, err := os.OpenFile("/run/hc620-manager-cleanup.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("cleanup in progress")
	}
	cfg, err := configs()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return json.NewEncoder(os.Stdout).Encode(previewRemoval(cfg))
	}
	if len(args) != 1 {
		return fmt.Errorf("invalid removal request")
	}
	expected := args[0]
	if expected == "--local-confirm" {
		expected = revision(cfg)
	}
	return localCleanup().remove(expected, func(stage string) { fmt.Println(stage) })
}
