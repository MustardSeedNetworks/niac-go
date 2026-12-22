//go:build unix

package daemon

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func formatted(policies []fabric.PhysicalAttachmentPolicy) []string {
	out := make([]string, len(policies))
	for i, policy := range policies {
		out[i] = attachpolicy.Format(policy)
	}
	return out
}

func reloadingDaemon(t *testing.T, file string) (*Daemon, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), attachpolicy.FileName)
	if file != "" {
		if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	flags := []fabric.PhysicalAttachmentPolicy{{Interface: "lo0", Mode: fabric.ModeDirect}}
	return &Daemon{cfg: Config{
		AttachmentPolicies:    flags,
		AttachmentPolicyFlags: flags,
		AttachmentPolicyFile:  path,
		AttachmentPolicyTrust: ifpolicy.ProcessTrust(),
	}}, path
}

// Owner report 2026-12-09: a change made with `niac attachment-policy` needed
// a daemon restart, which stops every running scenario.
func TestReloadAttachmentPolicies(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		want    []string
		wantErr bool
	}{
		{
			name: "the file merged with the flags",
			file: "en10=trunk:200\n",
			want: []string{"lo0=direct", "en10=trunk:200"},
		},
		{name: "a missing file leaves the flags", want: []string{"lo0=direct"}},
		{name: "a broken file changes nothing", file: "en10=bridge\n", want: []string{"lo0=direct"}, wantErr: true},
		{
			name: "a file contradicting the flags changes nothing", file: "lo0=access:200\n",
			want: []string{"lo0=direct"}, wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _ := reloadingDaemon(t, tt.file)
			err := d.ReloadAttachmentPolicies()
			if (err != nil) != tt.wantErr {
				t.Fatalf("ReloadAttachmentPolicies() = %v, want error %v", err, tt.wantErr)
			}
			if got := formatted(d.AttachmentPolicies()); !slices.Equal(got, tt.want) {
				t.Fatalf("approved = %v, want %v", got, tt.want)
			}
		})
	}
}

func addAccessPolicy(t *testing.T, path string) {
	t.Helper()
	policy := fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: 200}
	if _, err := attachpolicy.File(path, ifpolicy.ProcessTrust()).Add(policy); err != nil {
		t.Fatal(err)
	}
}

func waitForAccessPolicy(t *testing.T, d *Daemon) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Equal(formatted(d.AttachmentPolicies()), []string{"lo0=direct", "en10=access:200"}) {
		if time.Now().After(deadline) {
			t.Fatalf("approved = %v after the edit, want en10=access:200 applied", formatted(d.AttachmentPolicies()))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWatchAppliesAnEditWithoutARestart(t *testing.T) {
	d, path := reloadingDaemon(t, "")
	go d.watchAttachmentPolicyFile(t.Context(), 10*time.Millisecond)
	addAccessPolicy(t, path)
	waitForAccessPolicy(t, d)
}

// The file changed after the daemon loaded it but before the watcher's first
// stamp, which then already describes the edited file (#3498).
func TestWatchAppliesAnEditMadeBeforeItsFirstStamp(t *testing.T) {
	d, path := reloadingDaemon(t, "")
	addAccessPolicy(t, path)
	go d.watchAttachmentPolicyFile(t.Context(), 10*time.Millisecond)
	waitForAccessPolicy(t, d)
}
