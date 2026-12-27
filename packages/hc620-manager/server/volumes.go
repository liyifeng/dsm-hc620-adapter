package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
)

const (
	target    = "/usr/local/lib/hc620-manager"
	stateDir  = "/usr/local/etc/hc620-manager"
	volumeDir = stateDir + "/volumes"
	helper    = target + "/runtime/hc620-sa6400"
)

var mounter = target + "/runtime/hc620-sa6400-direct"

var commandPath = "/usr/sbin:/usr/bin:/sbin:/bin:/usr/syno/bin:/usr/syno/sbin"

func checkRuntime() error {
	if _, err := os.Stat("/usr/local/etc/hc620-sa6400.installer"); err == nil {
		return fmt.Errorf("legacy HC620 installation is active; migrate it before managing disks")
	} else if !os.IsNotExist(err) {
		return err
	}
	profile := map[string]string{}
	for _, line := range strings.Split(read(target+"/modules/target.env"), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok {
			profile[key] = value
		}
	}
	version := map[string]string{}
	for _, line := range strings.Split(read("/etc.defaults/VERSION"), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok {
			version[key] = strings.Trim(value, "\"")
		}
	}
	update := version["smallfixnumber"]
	if update == "" {
		update = "0"
	}
	if profile["DSM_VERSION"] == "" || profile["DSM_BUILD"] == "" || profile["DSM_UPDATE"] == "" ||
		version["productversion"] != profile["DSM_VERSION"] || version["buildnumber"] != profile["DSM_BUILD"] || update != profile["DSM_UPDATE"] {
		return fmt.Errorf("DSM version or build does not match this package")
	}
	arch, err := command("uname", "-m")
	if err != nil || arch != profile["CPU_ARCH"] {
		return fmt.Errorf("architecture mismatch")
	}
	kernel, err := command("uname", "-r")
	if err != nil || kernel != profile["KERNEL_RELEASE"] {
		return fmt.Errorf("kernel mismatch")
	}
	machine, err := command("uname", "-a")
	if err != nil || profile["DSM_PLATFORM"] == "" ||
		!strings.Contains(machine, "synology_"+profile["DSM_PLATFORM"]+"_") {
		return fmt.Errorf("Synology platform mismatch")
	}
	expected := read(target + "/modules/SHA256SUMS")
	var sums strings.Builder
	for _, name := range []string{"hc620-sd.ko", "dm-hc620-zoned.ko"} {
		f, err := os.Open(target + "/modules/" + name)
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, f)
		f.Close()
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", hash.Sum(nil), name)
	}
	if strings.TrimSpace(sums.String()) != expected || expected == "" {
		return fmt.Errorf("module checksum mismatch")
	}
	loaded := false
	for _, name := range []string{"hc620_sd", "dm_hc620_zoned"} {
		if _, err := os.Stat("/sys/module/" + name); err == nil {
			loaded = true
		}
	}
	if loaded && read("/run/hc620-manager-modules") != expected {
		return fmt.Errorf("HC620 modules are already loaded by another installation")
	}
	return nil
}

func markRuntime() error {
	b, err := os.ReadFile(target + "/modules/SHA256SUMS")
	if err != nil {
		return err
	}
	return os.WriteFile("/run/hc620-manager-modules", []byte(strings.TrimSpace(string(b))), 0600)
}

func unloadModules() error {
	marker := read("/run/hc620-manager-modules")
	if marker == "" {
		return nil
	}
	if marker != read(target+"/modules/SHA256SUMS") {
		return fmt.Errorf("loaded module ownership does not match this package")
	}
	for _, name := range []string{"dm_hc620_zoned", "hc620_sd"} {
		if _, err := os.Stat("/sys/module/" + name); err == nil {
			if _, err = command("rmmod", name); err != nil {
				return err
			}
		}
	}
	return os.Remove("/run/hc620-manager-modules")
}

func command(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = []string{"PATH=" + commandPath, "LC_ALL=C"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
func mapFor(id string) string {
	sum := sha256.Sum256([]byte(id))
	return fmt.Sprintf("hc620_%x", sum[:10])
}
func validName(name string) bool {
	return name != "" && name != "." && name != ".." && len([]byte(name)) <= 200 &&
		strings.TrimSpace(name) == name && !regexp.MustCompile(`[/\\\x00-\x1f\x7f]`).MatchString(name)
}

func parseVolumeConfig(filename string, data []byte) (Volume, error) {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) < 4 || len(lines) > 5 || !validID.MatchString(lines[0]) || lines[0]+".conf" != filename ||
		!validID.MatchString(lines[1]) || !validName(lines[2]) || lines[3] != mapFor(lines[0]) {
		return Volume{}, fmt.Errorf("invalid volume configuration: %s", filename)
	}
	v := Volume{WWID: lines[0], UUID: lines[1], Name: lines[2], Map: lines[3]}
	if len(lines) == 5 {
		if !validUser.MatchString(lines[4]) {
			return Volume{}, fmt.Errorf("invalid share user: %s", filename)
		}
		v.ShareUser = lines[4]
	}
	return v, nil
}
func configs() (map[string]Volume, error) {
	result := map[string]Volume{}
	files, err := os.ReadDir(volumeDir)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".conf") {
			continue
		}
		path := filepath.Join(volumeDir, f.Name())
		if !f.Type().IsRegular() {
			return nil, fmt.Errorf("invalid config file")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		v, err := parseVolumeConfig(f.Name(), b)
		if err != nil {
			return nil, err
		}
		result[v.WWID] = v
	}
	return result, nil
}
func save(v Volume) error {
	if err := os.MkdirAll(volumeDir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(volumeDir, ".pending-")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	_, err = fmt.Fprintf(f, "%s\n%s\n%s\n%s\n", v.WWID, v.UUID, v.Name, v.Map)
	if err == nil && v.ShareUser != "" {
		_, err = fmt.Fprintf(f, "%s\n", v.ShareUser)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(path, filepath.Join(volumeDir, v.WWID+".conf"))
}
func mounted(v Volume) bool {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[2] != "btrfs" {
			continue
		}
		decode := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, "\\")
		if decode.Replace(fields[1]) == "/volume1/"+v.Name {
			source, _ := filepath.EvalSymlinks(fields[0])
			expected, _ := filepath.EvalSymlinks("/dev/mapper/" + v.Map)
			return source != "" && source == expected
		}
	}
	return false
}

func ownedShare(info string, v Volume) bool {
	return strings.Contains(info, "Path .......[/volume1/"+v.Name+"]") &&
		strings.Contains(info, "Comment ....[HC620 automatic SATA mount]")
}

func ensureShare(v Volume) error {
	return ensureShareWith(v, command)
}

func ensureShareWith(v Volume, run func(string, ...string) (string, error)) error {
	info, err := run("synoshare", "--get", v.Name)
	if err == nil {
		if !ownedShare(info, v) {
			return fmt.Errorf("share ownership changed; manual review required")
		}
		return nil
	}
	if !validUser.MatchString(v.ShareUser) {
		return fmt.Errorf("share missing and no saved DSM user; manual review required")
	}
	if _, err = run("id", v.ShareUser); err != nil {
		return fmt.Errorf("unknown DSM share user")
	}
	_, err = run("synoshare", "--add", v.Name, "HC620 automatic SATA mount", "/volume1/"+v.Name, "", v.ShareUser, "", "1", "0")
	return err
}

func enableDisk(id, user, requestedName string) (retErr error) {
	cfg, err := configs()
	if err != nil {
		return err
	}
	if _, ok := cfg[id]; ok {
		return fmt.Errorf("already enabled")
	}
	d, err := requireDisk(id, cfg)
	if err != nil {
		return err
	}
	switch layout, _ := diskLayout(d); layout {
	case "dmz":
	case "native", "blank":
		return fmt.Errorf("该盘需要初始格式化，请刷新列表并确认已备份。Initialization required after backup.")
	default:
		return fmt.Errorf("无法确认 dm-zoned 卷，请检查磁盘。Unrecognized disk layout.")
	}
	if err = checkRuntime(); err != nil {
		return err
	}
	if !validUser.MatchString(user) {
		return fmt.Errorf("invalid DSM user")
	}
	if _, err = command("id", user); err != nil {
		return fmt.Errorf("unknown DSM user")
	}
	mapName := mapFor(id)
	if _, e := command("dmsetup", "info", mapName); e == nil {
		return fmt.Errorf("mapping already exists without a registered volume")
	}
	if _, err = command(helper, "map", id); err != nil {
		return err
	}
	if err = markRuntime(); err != nil {
		return err
	}
	path := "/dev/mapper/" + mapName
	cleanup := true
	defer func() {
		if cleanup {
			_, _ = command("dmsetup", "remove", mapName)
		}
	}()
	fs, err := command("blkid", "-p", "-s", "TYPE", "-o", "value", path)
	if err != nil || fs != "btrfs" {
		return fmt.Errorf("existing Btrfs volume required; initialization is not supported")
	}
	uuid, err := command("blkid", "-p", "-s", "UUID", "-o", "value", path)
	if err != nil || !validID.MatchString(uuid) {
		return fmt.Errorf("invalid Btrfs UUID")
	}
	label, _ := command("blkid", "-p", "-s", "LABEL", "-o", "value", path)
	if !validName(label) {
		label = "HC620"
	}
	if requestedName != "" {
		if !validName(requestedName) {
			return fmt.Errorf("invalid mount directory")
		}
		label = requestedName
	}
	name := label
	for n := 1; ; n++ {
		used := false
		for _, v := range cfg {
			if v.Name == name {
				used = true
			}
		}
		if _, e := os.Lstat("/volume1/" + name); e == nil {
			used = true
		}
		if _, e := command("synoshare", "--get", name); e == nil {
			used = true
		}
		if !used {
			break
		}
		if requestedName != "" {
			return fmt.Errorf("mount directory already exists: %s", requestedName)
		}
		if n > 1000 {
			return fmt.Errorf("no available mount name")
		}
		name = fmt.Sprintf("%s-%d", label, n)
		if !validName(name) {
			return fmt.Errorf("generated mount directory is too long")
		}
	}
	v := Volume{WWID: id, UUID: uuid, Name: name, Map: mapName, ShareUser: user}
	if err = save(v); err != nil {
		return err
	}
	cleanup = false
	defer func() {
		if retErr != nil {
			if e := disableDisk(id); e != nil {
				retErr = fmt.Errorf("%w; rollback incomplete, configuration retained: %v", retErr, e)
			}
		}
	}()
	if _, err = command(mounter, "guard", id); err != nil {
		return err
	}
	if _, err = command(mounter, "start", id); err != nil {
		return err
	}
	if !mounted(v) {
		return fmt.Errorf("mount verification failed")
	}
	return ensureShare(v)
}
func disableDisk(id string) error {
	cfg, err := configs()
	if err != nil {
		return err
	}
	v, ok := cfg[id]
	if !ok {
		return fmt.Errorf("not enabled")
	}
	// A missing disk may still have a guarded mount. The mounter verifies ownership.
	if _, err = command(mounter, "stop", id); err != nil {
		return err
	}
	info, e := command("synoshare", "--get", v.Name)
	if e == nil {
		if !ownedShare(info, v) {
			return fmt.Errorf("share ownership changed; manual review required")
		}
	} else if err = localCleanup().checkAbsent(v); err != nil {
		return err
	}
	if _, err = command(mounter, "unguard", id); err != nil {
		return err
	}
	// Remove the empty mountpoint before deleting the DSM share record. With
	// synoshare --del FALSE, DSM can recreate a share at startup if its path
	// still exists when DSM scans shared folders.
	if err = removeEmptyMountDir("/volume1", v.Name); err != nil {
		return err
	}
	if e == nil {
		if _, err = command("synoshare", "--del", "FALSE", v.Name); err != nil {
			return err
		}
	}
	// synoshare may recreate the path while removing the share. Check it again
	// so a successful disable never leaves a directory DSM can restore later.
	if err = removeEmptyMountDir("/volume1", v.Name); err != nil {
		return err
	}
	return os.Remove(filepath.Join(volumeDir, id+".conf"))
}

// Keep the same allowlist as prepare_guard in hc620-sa6400-direct. DSM may
// create this empty skeleton on /volume1 underneath the offline guard.
func removeEmptyMountDir(root, name string) error {
	if !validName(name) {
		return fmt.Errorf("invalid mount directory")
	}
	path := filepath.Join(root, name)
	err := removeGuardDir(path, 0)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.ENOTEMPTY), errors.Is(err, syscall.EEXIST):
		return fmt.Errorf("挂载目录非空，已保留其中内容 / mount directory is not empty; contents were preserved: %s", path)
	case errors.Is(err, syscall.ENOTDIR), errors.Is(err, syscall.ELOOP):
		return fmt.Errorf("挂载目录路径类型已变化，未删除 / mount directory path changed; preserved: %s", path)
	default:
		return fmt.Errorf("cannot clean mount directory %s: %w", path, err)
	}
}

// Rmdir cannot unlink files or symlinks. A live mount returns EBUSY, so we
// never descend into it. Only the two known levels may contain subdirectories.
func removeGuardDir(path string, depth int) error {
	err := syscall.Rmdir(path)
	if err == nil || err == syscall.ENOENT {
		return nil
	}
	if depth >= 2 || (err != syscall.ENOTEMPTY && err != syscall.EEXIST) {
		return err
	}

	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	// Pin each parent on DSM so a concurrent rename or symlink replacement
	// cannot redirect child removal into another directory.
	parent := path
	if runtime.GOOS == "linux" {
		parent = fmt.Sprintf("/proc/self/fd/%d", dir.Fd())
	}
	entries, err := dir.ReadDir(3)
	if err != nil && err != io.EOF {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		allowed := depth == 0 && name == "@eaDir" || depth == 1 && (name == "@tmp" || name == "@unlink")
		if !allowed || !entry.IsDir() {
			return syscall.ENOTEMPTY
		}
	}
	for _, entry := range entries {
		if err = removeGuardDir(filepath.Join(parent, entry.Name()), depth+1); err != nil {
			return err
		}
	}
	if err = syscall.Rmdir(path); err == syscall.ENOENT {
		return nil
	}
	return err
}

func restore() error {
	cfg, err := configs()
	if err != nil {
		return err
	}
	var problems []string
	for id := range cfg {
		if _, err = command(mounter, "guard", id); err != nil {
			problems = append(problems, err.Error())
			continue
		}
	}
	if len(cfg) > 0 {
		if err := checkRuntime(); err != nil {
			return err
		}
	}
	for id := range cfg {
		if _, err = requireDisk(id, cfg); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if _, err = command(mounter, "start", id); err != nil {
			problems = append(problems, err.Error())
		} else if err = markRuntime(); err != nil {
			problems = append(problems, err.Error())
		} else if !mounted(cfg[id]) {
			problems = append(problems, "mount verification failed: "+id)
		} else if err = ensureShare(cfg[id]); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}
func quiesce() error {
	cfg, err := configs()
	if err != nil {
		return err
	}
	stopped := []string{}
	recoverStopped := func(cause error) error {
		for _, id := range stopped {
			if _, e := requireDisk(id, cfg); e != nil {
				cause = fmt.Errorf("%w; cannot restore %s: %v", cause, id, e)
				continue
			}
			if _, e := command(mounter, "start", id); e != nil {
				cause = fmt.Errorf("%w; cannot restore %s: %v", cause, id, e)
			}
		}
		return cause
	}
	for id := range cfg {
		wasMounted := mounted(cfg[id])
		if _, err = command(mounter, "stop", id); err != nil {
			if wasMounted && !mounted(cfg[id]) {
				stopped = append(stopped, id)
			}
			return recoverStopped(fmt.Errorf("%s /volume1/%s: %w", id, cfg[id].Name, err))
		}
		if wasMounted {
			stopped = append(stopped, id)
		}
		if _, err = command(mounter, "guard", id); err != nil {
			return recoverStopped(fmt.Errorf("%s /volume1/%s: %w", id, cfg[id].Name, err))
		}
	}
	return nil
}
