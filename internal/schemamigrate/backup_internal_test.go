// SPDX-License-Identifier: BUSL-1.1

package schemamigrate

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEachVolumeHasItsFolder(t *testing.T) {
	for volume, want := range map[string]string{
		"":                     "",
		"C:":                   "C",
		"D:":                   "D",
		`\\server\share`:       "UNC/server/share",
		"//server/share":       "UNC/server/share",
		`\\C\share`:            "UNC/C/share",
		`\\?\C:`:               "C",
		`\\.\C:`:               "C",
		`\\?\UNC\server\share`: "UNC/server/share",
	} {
		if got := filepath.ToSlash(volumeFolder(volume)); got != want {
			t.Errorf("%q: %q, want %q", volume, got, want)
		}
	}
}

// Windows resolves these paths without the drive or the share being there.
func TestTheSamePathOnTwoVolumesIsKeptTwice(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows has drives and shares")
	}
	backups := t.TempDir()
	for path, folder := range map[string]string{
		`C:\niac\clinic.yaml`:             "C",
		`D:\niac\clinic.yaml`:             "D",
		`\\server\share\niac\clinic.yaml`: `UNC\server\share`,
	} {
		if err := Backup(path, []byte(path), 0o600, backups); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if got, err := os.ReadFile(filepath.Join(backups, folder, "niac", "clinic.yaml")); string(got) != path {
				t.Errorf("the copy of %s holds %q, %v", path, got, err)
			}
		}()
	}
}

func TestAnEarlierCopyIsKept(t *testing.T) {
	backups := t.TempDir()
	path := filepath.Join(t.TempDir(), "clinic.yaml")
	for _, content := range []string{"first", "second", "first", "second", "third"} {
		if err := Backup(path, []byte(content), 0o600, backups); err != nil {
			t.Fatal(err)
		}
	}
	volume := filepath.VolumeName(path)
	folder := filepath.Join(backups, volumeFolder(volume), filepath.Dir(path[len(volume):]))
	copies, err := os.ReadDir(folder)
	if err != nil || len(copies) != 3 {
		t.Errorf("%v, %v; want three copies", copies, err)
	}
	for name, want := range map[string]string{
		"clinic.yaml": "first", "clinic-2.yaml": "second", "clinic-3.yaml": "third",
	} {
		if got, readErr := os.ReadFile(filepath.Join(folder, name)); string(got) != want {
			t.Errorf("%s holds %q, %v; want %q", name, got, readErr, want)
		}
	}
}

func TestAScenarioWithoutACopyIsNotChanged(t *testing.T) {
	const old = "dhcp:\n  domain_name_server: 10.0.0.10\n"
	path := filepath.Join(t.TempDir(), "clinic.yaml")
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	volume := filepath.VolumeName(path)
	backups := t.TempDir()
	// A folder where the copy belongs can be neither read nor replaced.
	if err := os.MkdirAll(filepath.Join(backups, volumeFolder(volume), path[len(volume):]), 0o700); err != nil {
		t.Fatal(err)
	}
	if changed, err := File(path, backups); err == nil || changed {
		t.Errorf("changed %t, %v", changed, err)
	}
	if got, err := os.ReadFile(path); string(got) != old {
		t.Errorf("the scenario holds %q, %v", got, err)
	}
}
