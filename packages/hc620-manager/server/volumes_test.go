package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestVolumeConfigRecovery(t *testing.T) {
	id := "abc"
	base := strings.Join([]string{id, "uuid-123", "档案 A", mapFor(id)}, "\n") + "\n"
	for _, tc := range []struct {
		data string
		user string
	}{
		{base, ""},
		{base + "admin\n", "admin"},
	} {
		v, err := parseVolumeConfig(id+".conf", []byte(tc.data))
		if err != nil || v.ShareUser != tc.user || v.Name != "档案 A" {
			t.Fatalf("config recovery: %+v, %v", v, err)
		}
	}
	for _, data := range []string{base + "-root\n", base + "admin\nextra\n", strings.Replace(base, "档案 A", "../escape", 1)} {
		if _, err := parseVolumeConfig(id+".conf", []byte(data)); err == nil {
			t.Fatalf("accepted invalid config %q", data)
		}
	}
}

func TestEnsureShareRecovery(t *testing.T) {
	missing := errors.New("not found")
	for _, tc := range []struct {
		name, info, user string
		getErr, wantErr  bool
		wantCalls        []string
	}{
		{"existing", "Path .......[/volume1/data]\nComment ....[HC620 automatic SATA mount]", "admin", false, false, []string{"synoshare --get data"}},
		{"foreign", "Path .......[/volume1/data]\nComment ....[other]", "admin", false, true, []string{"synoshare --get data"}},
		{"legacy missing", "", "", true, true, []string{"synoshare --get data"}},
		{"recreate", "", "admin", true, false, []string{"synoshare --get data", "id admin", "synoshare --add data HC620 automatic SATA mount /volume1/data  admin  1 0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := []string{}
			run := func(name string, args ...string) (string, error) {
				calls = append(calls, strings.Join(append([]string{name}, args...), " "))
				if name == "synoshare" && args[0] == "--get" {
					if tc.getErr {
						return "", missing
					}
					return tc.info, nil
				}
				return "", nil
			}
			err := ensureShareWith(Volume{Name: "data", ShareUser: tc.user}, run)
			if (err != nil) != tc.wantErr || !reflect.DeepEqual(calls, tc.wantCalls) {
				t.Fatalf("error %v, calls %v", err, calls)
			}
		})
	}
}

func TestShareOwnership(t *testing.T) {
	v := Volume{Name: "档案 A"}
	info := "Path .......[/volume1/档案 A]\nComment ....[HC620 automatic SATA mount]"
	if !ownedShare(info, v) || ownedShare(strings.Replace(info, "mount]", "other]", 1), v) ||
		ownedShare(strings.Replace(info, "/volume1/", "/volume2/", 1), v) {
		t.Fatal("share ownership validation failed")
	}
}
