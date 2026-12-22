//go:build unix

package daemon

import (
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func mustPolicy(t *testing.T, entry string) attachpolicy.Policy {
	t.Helper()
	policy, err := attachpolicy.Parse(entry)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

// editingDaemon is approvingDaemon with file already holding entries and the
// daemon approving them, plus any --attachment-policy flags.
func editingDaemon(t *testing.T, file string, flags ...string) (*Daemon, string) {
	t.Helper()
	d, path := approvingDaemon(t)
	if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, flag := range flags {
		d.cfg.AttachmentPolicyFlags = append(d.cfg.AttachmentPolicyFlags, mustPolicy(t, flag))
	}
	if err := d.ReloadAttachmentPolicies(); err != nil {
		t.Fatal(err)
	}
	return d, path
}

func approvedEntries(d *Daemon) []string {
	var entries []string
	for _, policy := range d.AttachmentPolicies() {
		entries = append(entries, attachpolicy.Format(policy))
	}
	return entries
}

func assertCode(t *testing.T, err error, want apierr.Code) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("err = %v, want none", err)
		}
		return
	}
	refusal, ok := apierr.As(err)
	if !ok || refusal.Code != want || refusal.Hint == "" {
		t.Fatalf("err = %v, want %s with a hint", err, want)
	}
}

func TestRemoveAttachment(t *testing.T) {
	tests := []struct {
		name         string
		file         string
		flags        []string
		remove       api.AttachmentPolicy
		wantCode     apierr.Code
		wantFile     string
		wantApproved []string
	}{
		{
			name: "withdrawn from the file and at once",
			file: "# lab\nen10=trunk:200\nen10=access:210\n",
			remove: wirePol(
				fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: 210},
			),
			wantFile:     "# lab\nen10=trunk:200\n",
			wantApproved: []string{"en10=trunk:200"},
		},
		{
			name: "an approval the daemon does not hold",
			file: "en10=direct\n",
			remove: wirePol(
				fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: 210},
			),
			wantCode:     apierr.NotFound,
			wantFile:     "en10=direct\n",
			wantApproved: []string{"en10=direct"},
		},
		{
			name: "an approval from a flag", file: "", flags: []string{"lo0=direct"},
			remove:   wirePol(fabric.PhysicalAttachmentPolicy{Interface: "lo0", Mode: fabric.ModeDirect}),
			wantCode: apierr.Conflict, wantFile: "", wantApproved: []string{"lo0=direct"},
		},
		{
			name: "malformed", file: "en10=direct\n", remove: api.AttachmentPolicy{Interface: "en10", Mode: "bridge"},
			wantCode: apierr.InvalidInput, wantFile: "en10=direct\n", wantApproved: []string{"en10=direct"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, path := editingDaemon(t, tt.file, tt.flags...)
			assertCode(t, d.RemoveAttachment(tt.remove), tt.wantCode)
			if data, _ := os.ReadFile(path); string(data) != tt.wantFile {
				t.Errorf("file = %q, want %q", data, tt.wantFile)
			}
			if got := approvedEntries(d); !slices.Equal(got, tt.wantApproved) {
				t.Errorf("approved = %v, want %v", got, tt.wantApproved)
			}
		})
	}
}

func TestChangeAttachment(t *testing.T) {
	access := func(vlan uint16) api.AttachmentPolicy {
		return wirePol(fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: vlan})
	}
	direct := wirePol(fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeDirect})
	tests := []struct {
		name         string
		file         string
		flags        []string
		change       api.AttachmentChange
		wantCode     apierr.Code
		wantReplaced []string
		wantApproved []string
	}{
		{
			name:         "access moves VLAN",
			file:         "en10=access:200\n",
			change:       api.AttachmentChange{From: access(200), To: access(300)},
			wantReplaced: []string{"en10=access:200"},
			wantApproved: []string{"en10=access:300"},
		},
		{
			name: "to direct takes the trunk too", file: "en10=trunk:200\nen10=access:210\n",
			change:       api.AttachmentChange{From: access(210), To: direct},
			wantReplaced: []string{"en10=access:210", "en10=trunk:200"}, wantApproved: []string{"en10=direct"},
		},
		{
			name: "another interface", file: "en10=direct\n",
			change: api.AttachmentChange{
				From: direct, To: wirePol(fabric.PhysicalAttachmentPolicy{Interface: "lo0", Mode: fabric.ModeDirect}),
			},
			wantCode: apierr.InvalidInput, wantApproved: []string{"en10=direct"},
		},
		{
			name: "to itself", file: "en10=direct\n", change: api.AttachmentChange{From: direct, To: direct},
			wantCode: apierr.InvalidInput, wantApproved: []string{"en10=direct"},
		},
		{
			name: "an approval the daemon does not hold", file: "en10=direct\n",
			change:   api.AttachmentChange{From: access(200), To: access(300)},
			wantCode: apierr.NotFound, wantApproved: []string{"en10=direct"},
		},
		{
			name: "it would replace a flag's approval", file: "en10=access:210\n", flags: []string{"en10=trunk:200"},
			change:   api.AttachmentChange{From: access(210), To: direct},
			wantCode: apierr.Conflict, wantApproved: []string{"en10=trunk:200", "en10=access:210"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _ := editingDaemon(t, tt.file, tt.flags...)
			replaced, err := d.ChangeAttachment(tt.change)
			assertCode(t, err, tt.wantCode)
			if tt.wantCode == "" && !slices.Equal(replaced, tt.wantReplaced) {
				t.Errorf("replaced = %v, want %v", replaced, tt.wantReplaced)
			}
			if got := approvedEntries(d); !slices.Equal(got, tt.wantApproved) {
				t.Errorf("approved = %v, want %v", got, tt.wantApproved)
			}
		})
	}
}

// On the Linux package the daemon cannot write the root-owned file, so every
// edit goes to the helper as one request line, and applies once it answers.
func TestEditsGoThroughTheHelper(t *testing.T) {
	direct := wirePol(fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeDirect})
	access := wirePol(fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: 200})
	tests := []struct {
		name     string
		edit     func(*Daemon) error
		wantLine string
		reply    ifpolicy.Reply
		wantCode apierr.Code
		wantFile string
	}{
		{
			name: "remove", edit: func(d *Daemon) error { return d.RemoveAttachment(direct) },
			wantLine: "remove en10=direct", reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictRemoved}, wantFile: "\n",
		},
		{
			name: "change", wantLine: "change en10=direct en10=access:200",
			edit: func(d *Daemon) error {
				_, err := d.ChangeAttachment(api.AttachmentChange{From: direct, To: access})
				return err
			},
			reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictChanged}, wantFile: "en10=access:200\n",
		},
		{
			name: "replace from the Simulation page", wantLine: "replace en10=access:200",
			edit: func(d *Daemon) error {
				_, err := d.ApproveAttachment(api.AttachmentApproval{AttachmentPolicy: access, Replace: true})
				return err
			},
			reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictChanged}, wantFile: "en10=access:200\n",
		},
		{
			name: "someone removed it first", edit: func(d *Daemon) error { return d.RemoveAttachment(direct) },
			wantLine: "remove en10=direct", reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictAbsent, Message: "gone"},
			wantCode: apierr.NotFound, wantFile: "en10=direct\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, path := editingDaemon(t, "en10=direct\n")
			var asked []string
			d.cfg.AttachmentHelper = func(request attachpolicy.Request) (ifpolicy.Reply, error) {
				asked = append(asked, request.Line(attachpolicy.Codec{}))
				// Stand in for the root helper: apply the request to the file.
				if tt.reply.Done() {
					if err := editPolicyFile(attachpolicy.File(path, ifpolicy.ProcessTrust()), request); err != nil {
						t.Fatal(err)
					}
				}
				return tt.reply, nil
			}
			// The daemon no longer trusts itself to write the file.
			d.cfg.AttachmentPolicyTrust = ifpolicy.TrustUID(uint32(os.Geteuid()) + 1)
			assertCode(t, tt.edit(d), tt.wantCode)
			if !slices.Equal(asked, []string{tt.wantLine}) {
				t.Fatalf("helper asked %v, want [%s]", asked, tt.wantLine)
			}
			if data, _ := os.ReadFile(path); string(data) != tt.wantFile {
				t.Errorf("file = %q, want %q", data, tt.wantFile)
			}
		})
	}
}

func wirePol(policy fabric.PhysicalAttachmentPolicy) api.AttachmentPolicy {
	return wire(policy).AttachmentPolicy
}

// TestChangeAttachmentSurvivesReload covers #3734: the watcher read the file,
// the change landed, and the watcher then put the old approval back, so the
// change was answered with the approval it had replaced.
func TestChangeAttachmentSurvivesReload(t *testing.T) {
	access := func(vlan uint16) api.AttachmentPolicy {
		return wirePol(fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: vlan})
	}
	d, _ := editingDaemon(t, "en10=access:200\n")
	from, to := uint16(200), uint16(300)
	for range 100 {
		var watcher sync.WaitGroup
		watcher.Go(func() {
			if err := d.ReloadAttachmentPolicies(); err != nil {
				t.Error(err)
			}
		})
		_, err := d.ChangeAttachment(api.AttachmentChange{From: access(from), To: access(to)})
		watcher.Wait()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{fmt.Sprintf("en10=access:%d", to)}
		if got := approvedEntries(d); !slices.Equal(got, want) {
			t.Fatalf("approved = %v, want %v", got, want)
		}
		from, to = to, from
	}
}
