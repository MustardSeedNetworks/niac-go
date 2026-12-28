package support_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

func TestRestoreReadsTheManifestBeforeItChangesAnything(t *testing.T) {
	content := member{name: "networks/new.yaml", body: "devices: []\n"}
	for name, tc := range map[string]struct {
		members []member
		want    error
	}{
		"a later version":    {[]member{{name: "backup.json", body: `{"format":2,"parts":[]}`}, content}, support.ErrLaterBackup},
		"no manifest":        {[]member{content}, supportbundle.ErrArchive},
		"manifest not first": {[]member{content, {name: "backup.json", body: `{"format":1}`}}, supportbundle.ErrArchive},
		"damaged manifest":   {[]member{{name: "backup.json", body: `{"format":`}, content}, supportbundle.ErrArchive},
		"no number":          {[]member{{name: "backup.json", body: `{}`}, content}, supportbundle.ErrArchive},
	} {
		t.Run(name, func(t *testing.T) {
			library := libraryFixture(t)
			want := treeContents(t, library)
			if _, err := support.Restore(
				bytes.NewReader(bareArchive(t, tc.members...)),
				library,
			); !errors.Is(
				err,
				tc.want,
			) {
				t.Errorf("Restore = %v, want %v", err, tc.want)
			}
			assertTree(t, library, want)
		})
	}
}

// A profile this version cannot use is backed up and comes back as it was.
func TestABackupLeavesNoProfileOut(t *testing.T) {
	library := libraryFixture(t)
	const later = `{"format":2,"roles":[]}`
	writeFile(t, library, "profiles/later.json", later)
	target := filepath.Join(t.TempDir(), "library")
	if _, err := support.Restore(bytes.NewReader(backupOf(t, library)), target); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(target, "profiles", "later.json")); err != nil || string(got) != later {
		t.Errorf("profile = %q, %v", got, err)
	}
}

// The number of a backup covers the files in it: whoever raises the number of the
// device profiles raises backupFormat too.
func TestTheBackupNumberFollowsTheProfiles(t *testing.T) {
	if backup, profile := support.BackupFormat().Number, scenario.ProfileFormat().Number; backup < profile {
		t.Errorf("a backup has number %d, lower than the %d of the device profiles in it", backup, profile)
	}
}
