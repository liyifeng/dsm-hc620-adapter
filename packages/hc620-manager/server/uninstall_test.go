package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cleanupFixture(t *testing.T) (cleanupHost, map[string]Volume, map[string]string, *[]string) {
	t.Helper()
	root := t.TempDir()
	for _, p := range []string{"proc/mounts", "sys/class/block/dm-0/dm/name", target + "/bin/program", unitDir + mainUnit, unitDir + guardUnit, stateDir + "/operations.jsonl", "volume1/Archive/keep.txt"} {
		path := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := map[string]Volume{"disk": {WWID: "disk", UUID: "uuid", Map: mapFor("disk"), Name: "Archive"}}
	states := map[string]string{mainUnit: "active", guardUnit: "active"}
	calls := []string{}
	h := cleanupHost{root: root,
		config:    func() (map[string]Volume, error) { return cfg, nil },
		request:   func(path string) error { calls = append(calls, path); return nil },
		offline:   func() error { calls = append(calls, "offline"); return nil },
		disable:   func(id string) error { calls = append(calls, "disable "+id); delete(cfg, id); return nil },
		unload:    func() error { calls = append(calls, "unload"); return nil },
		diskCheck: func() error { return checkDiskResidue(root) },
		run: func(cmd string, args ...string) (string, error) {
			if cmd == "synoshare" {
				return "Path .......[/volume1/Archive]\nComment ....[HC620 automatic SATA mount]", nil
			}
			if args[0] == "is-active" {
				return states[args[1]], nil
			}
			calls = append(calls, strings.Join(args, " "))
			if args[0] == "stop" {
				states[args[1]] = "inactive"
			}
			return "", nil
		}}
	return h, cfg, states, &calls
}
func TestRemovalLifecycle(t *testing.T) {
	for _, state := range []string{"active", "inactive", "failed", "unknown"} {
		t.Run(state, func(t *testing.T) {
			h, cfg, states, calls := cleanupFixture(t)
			states[mainUnit] = state
			if state == "unknown" {
				os.Remove(h.path(unitDir + mainUnit))
				os.RemoveAll(h.path(target))
			}
			steps := []string{}
			if err := h.remove(revision(cfg), func(s string) { steps = append(steps, s) }); err != nil {
				t.Fatal(err)
			}
			first := "offline"
			if state == "active" {
				first = "/package-stop"
			}
			if (*calls)[0] != first || len(cfg) != 0 || steps[len(steps)-1] != "verify" {
				t.Fatal(*calls, steps)
			}
			for _, p := range []string{stateDir + "/operations.jsonl", "/volume1/Archive/keep.txt"} {
				if read(h.path(p)) != "keep" {
					t.Fatal("lost", p)
				}
			}
			if err := h.remove(revision(cfg), func(string) {}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRemovalFailsClosed(t *testing.T) {
	for _, mode := range []string{"busy", "offline-busy", "changed", "share", "mounted-base", "stale", "interrupted"} {
		t.Run(mode, func(t *testing.T) {
			h, cfg, states, calls := cleanupFixture(t)
			expected := revision(cfg)
			fail := errors.New("busy")
			switch mode {
			case "busy":
				h.request = func(string) error { return fail }
			case "offline-busy":
				states[mainUnit] = "inactive"
				h.offline = func() error { return fail }
			case "changed":
				h.request = func(path string) error {
					if path == "/package-stop" {
						cfg["extra"] = Volume{WWID: "extra"}
					}
					return nil
				}
			case "share":
				h.run = func(string, ...string) (string, error) { return "foreign", nil }
			case "mounted-base":
				if err := os.WriteFile(h.path("proc/mounts"), []byte("foreign "+target+"/data ext4 rw"), 0600); err != nil {
					t.Fatal(err)
				}
			case "stale":
				expected = "old"
			case "interrupted":
				h.unload = func() error { return fail }
			}
			if err := h.remove(expected, func(string) {}); err == nil {
				t.Fatal("unsafe success")
			}
			if read(h.path(target+"/bin/program")) != "keep" {
				t.Fatal("program removed")
			}
			if mode == "interrupted" {
				if read(h.path(removalMarker)) == "" {
					t.Fatal("missing marker")
				}
				h.unload = func() error { return nil }
				if err := h.remove(revision(cfg), func(string) {}); err != nil {
					t.Fatal(err)
				}
			} else if len(*calls) != 0 || cfg["disk"].Name != "Archive" {
				t.Fatal("unexpected changes", *calls)
			}
		})
	}
}
