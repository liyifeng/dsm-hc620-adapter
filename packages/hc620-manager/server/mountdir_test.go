package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveEmptyMountDir(t *testing.T) {
	for _, tc := range []struct {
		name string
		dirs []string
	}{
		{"missing", nil},
		{"empty", []string{""}},
		{"eaDir", []string{"@eaDir"}},
		{"DSM tmp", []string{"@eaDir/@tmp"}},
		{"DSM unlink", []string{"@eaDir/@unlink"}},
		{"both", []string{"@eaDir/@tmp", "@eaDir/@unlink"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			const name = "档案 A"
			for _, dir := range tc.dirs {
				if err := os.MkdirAll(filepath.Join(root, name, dir), 0700); err != nil {
					t.Fatal(err)
				}
			}
			// disableDisk checks before and after deleting the DSM share.
			for i := 0; i < 2; i++ {
				if err := removeEmptyMountDir(root, name); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Fatalf("path remains: %v", err)
				}
			}
		})
	}
}

func TestPreserveMountContents(t *testing.T) {
	for _, tc := range []struct{ name, kind string }{
		{"file", "file"}, {"@eaDir", "file"}, {"@eaDir/photo.jpg", "file"},
		{"@eaDir/@tmp", "file"}, {"@eaDir/@tmp/value", "file"}, {"@eaDir/@unlink/value", "file"},
		{"@eaDir/@tmp/extra", "dir"}, {"@eaDir/other", "dir"}, {"@eaDir-copy", "dir"},
		{"@eaDir/@tmp", "symlink"}, {"@eaDir", "symlink"}, {"", "symlink"}, {"", "file"},
	} {
		t.Run(tc.kind+"/"+tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "data", tc.name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(root, "external")
			if err := os.MkdirAll(filepath.Join(outside, "@tmp"), 0700); err != nil {
				t.Fatal(err)
			}
			var err error
			switch tc.kind {
			case "file":
				err = os.WriteFile(path, []byte("keep"), 0600)
			case "dir":
				err = os.Mkdir(path, 0700)
			case "symlink":
				err = os.Symlink(outside, path)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = removeEmptyMountDir(root, "data"); err == nil {
				t.Fatal("accepted non-DSM content or symlink")
			}
			if _, err = os.Lstat(path); err != nil {
				t.Fatal(err)
			}
			if _, err = os.Stat(filepath.Join(outside, "@tmp")); err != nil {
				t.Fatal("followed symlink")
			}
			if tc.kind == "file" && read(path) != "keep" {
				t.Fatal("file changed")
			}
		})
	}
}

func TestRejectInvalidMountDirName(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"", ".", "..", "x/y", "../outside"} {
		if err := removeEmptyMountDir(root, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}
