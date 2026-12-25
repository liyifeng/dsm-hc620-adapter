package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	mainUnit      = "hc620-manager.service"
	guardUnit     = "hc620-manager-guard.service"
	unitDir       = "/usr/local/lib/systemd/system/"
	moduleMarker  = "/run/hc620-manager-modules"
	webMarker     = "/run/hc620-manager-ui-v2"
	removalMarker = "/usr/local/etc/hc620-manager.uninstalling"
)

var mapPattern = regexp.MustCompile("^hc620_[0-9a-f]{20}$")

// Empty installations must not depend on a running package gateway. Both
// preuninst and the UI use this check even after the daemon has stopped.
func serviceResidue() error {
	return checkResidue("/", func(unit string) (string, error) { return command("systemctl", "is-active", unit) })
}

func checkResidue(root string, state func(string) (string, error)) error {
	paths := []string{target, socket, gatewaySocket, moduleMarker, webMarker, removalMarker}
	for _, unit := range []string{mainUnit, guardUnit} {
		paths = append(paths, unitDir+unit, "/etc/systemd/system/multi-user.target.wants/"+unit)
	}
	for _, path := range paths {
		if _, err := os.Lstat(filepath.Join(root, path)); err == nil {
			return fmt.Errorf("found %s", path)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	for _, unit := range []string{mainUnit, guardUnit} {
		value, err := state(unit)
		switch value {
		case "inactive", "unknown", "failed": // systemctl returns nonzero for these
		default:
			if err != nil {
				return fmt.Errorf("cannot check %s: %w", unit, err)
			}
			return fmt.Errorf("%s: %s", unit, value)
		}
	}
	return checkDiskResidue(root)
}

func checkDiskResidue(root string) error {
	mounts, err := os.ReadFile(filepath.Join(root, "proc/mounts"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(mounts), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && (fields[0] == "hc620-offline" || mapPattern.MatchString(strings.TrimPrefix(fields[0], "/dev/mapper/"))) {
			return fmt.Errorf("remaining mount: %s", fields[1])
		}
	}
	dir := filepath.Join(root, "sys/class/block")
	blocks, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, b := range blocks {
		if !strings.HasPrefix(b.Name(), "dm-") {
			continue
		}
		name, err := os.ReadFile(filepath.Join(dir, b.Name(), "dm/name"))
		if err != nil {
			return err
		}
		if mapPattern.MatchString(strings.TrimSpace(string(name))) {
			return fmt.Errorf("remaining mapping: %s", strings.TrimSpace(string(name)))
		}
	}
	return nil
}
