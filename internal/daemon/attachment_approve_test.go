//go:build unix

package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/approvehelper"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func approvingDaemon(t *testing.T, policies ...fabric.PhysicalAttachmentPolicy) (*Daemon, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), attachpolicy.FileName)
	return &Daemon{
		cfg: Config{
			AttachmentPolicies:    policies,
			AttachmentPolicyFile:  path,
			AttachmentPolicyTrust: attachpolicy.ProcessTrust(),
		},
		listInterfaces: func() ([]string, error) { return []string{"en10", "lo0"}, nil },
	}, path
}

func TestApproveAttachment(t *testing.T) {
	direct := fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeDirect}
	tests := []struct {
		name     string
		existing []fabric.PhysicalAttachmentPolicy
		policy   fabric.PhysicalAttachmentPolicy
		wantCode apierr.Code
		wantFile string
	}{
		{name: "direct is recorded and applied", policy: direct, wantFile: "en10=direct\n"},
		{
			name:     "access with its VLAN",
			policy:   fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: 200},
			wantFile: "en10=access:200\n",
		},
		{
			name:     "an interface the host does not have",
			policy:   fabric.PhysicalAttachmentPolicy{Interface: "../../etc/passwd", Mode: fabric.ModeDirect},
			wantCode: apierr.InterfaceNotFound,
		},
		{
			name:     "a name smuggling a second line",
			policy:   fabric.PhysicalAttachmentPolicy{Interface: "en10\nlo0", Mode: fabric.ModeDirect},
			wantCode: apierr.InterfaceNotFound,
		},
		{
			name:     "an unknown mode",
			policy:   fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: "bridge"},
			wantCode: apierr.InvalidInput,
		},
		{
			name:     "a VLAN out of range",
			policy:   fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: 4095},
			wantCode: apierr.InvalidInput,
		},
		{
			name:     "direct beside an existing access approval",
			existing: []fabric.PhysicalAttachmentPolicy{{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: 200}},
			policy:   direct,
			wantCode: apierr.Conflict,
		},
		{
			name:     "an approval the daemon already holds writes nothing",
			existing: []fabric.PhysicalAttachmentPolicy{direct},
			policy:   direct,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, path := approvingDaemon(t, tt.existing...)
			err := d.ApproveAttachment(wire(tt.policy))
			if tt.wantCode != "" {
				assertRefused(t, err, tt.wantCode, path)
				return
			}
			if err != nil {
				t.Fatalf("ApproveAttachment() = %v", err)
			}
			if !slices.ContainsFunc(d.AttachmentPolicies(), func(p fabric.PhysicalAttachmentPolicy) bool {
				return attachpolicy.Format(p) == attachpolicy.Format(tt.policy)
			}) {
				t.Errorf("AttachmentPolicies() = %v, want it to hold %v", d.AttachmentPolicies(), tt.policy)
			}
			assertPolicyFile(t, path, tt.wantFile)
		})
	}
}

func wire(policy fabric.PhysicalAttachmentPolicy) api.AttachmentPolicy {
	return api.AttachmentPolicy{
		Interface: policy.Interface, Mode: string(policy.Mode),
		AccessVLAN: policy.AccessVLAN, AllowedVLANs: policy.AllowedVLANs,
	}
}

// assertRefused checks a refusal is typed, says what to do, and wrote nothing.
func assertRefused(t *testing.T, err error, want apierr.Code, path string) {
	t.Helper()
	refusal, ok := apierr.As(err)
	if !ok || refusal.Code != want {
		t.Fatalf("ApproveAttachment() = %v, want code %s", err, want)
	}
	if refusal.Hint == "" {
		t.Errorf("refusal %q has no hint", refusal.Message)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("a refused approval wrote %s", path)
	}
}

// assertPolicyFile checks the file holds want, or does not exist when want is "".
func assertPolicyFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if want == "" {
		if !os.IsNotExist(err) {
			t.Errorf("approval already held wrote %q", data)
		}
		return
	}
	if err != nil || string(data) != want {
		t.Errorf("policy file = %q (%v), want %q", data, err, want)
	}
}

// The approval must survive a restart: a daemon that loads the file it wrote
// approves the same binding.
func TestApprovedAttachmentIsWhatTheNextDaemonLoads(t *testing.T) {
	d, path := approvingDaemon(t)
	policy := fabric.PhysicalAttachmentPolicy{
		Interface:    "lo0",
		Mode:         fabric.ModeTrunk,
		AllowedVLANs: []uint16{200, 201},
	}
	if err := d.ApproveAttachment(wire(policy)); err != nil {
		t.Fatal(err)
	}
	loaded, err := attachpolicy.Load(path, attachpolicy.ProcessTrust())
	if err != nil || len(loaded) != 1 || attachpolicy.Format(loaded[0]) != "lo0=trunk:200,201" {
		t.Fatalf("Load() = %v, %v; want lo0=trunk:200,201", loaded, err)
	}
}

func TestApproveAttachmentRefusesAFileItWouldNotTrust(t *testing.T) {
	d, _ := approvingDaemon(t)
	d.cfg.AttachmentPolicyTrust = attachpolicy.TrustUID(uint32(os.Geteuid()) + 1)
	err := d.ApproveAttachment(api.AttachmentPolicy{Interface: "en10", Mode: "direct"})
	refusal, ok := apierr.As(err)
	if !ok || refusal.Code != apierr.PermissionDenied ||
		!strings.Contains(refusal.Hint, "niac attachment-policy add en10=direct") {
		t.Fatalf("ApproveAttachment() = %v, want permission_denied naming the root command", err)
	}
	if len(d.AttachmentPolicies()) != 0 {
		t.Errorf("an unrecorded approval was applied: %v", d.AttachmentPolicies())
	}
}

func TestConcurrentApprovalsAllLand(t *testing.T) {
	d, path := approvingDaemon(t)
	var wg sync.WaitGroup
	for vlan := uint16(1); vlan <= 8; vlan++ {
		wg.Go(func() {
			policy := fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeAccess, AccessVLAN: vlan}
			_ = d.ApproveAttachment(wire(policy))
			_ = d.AttachmentPolicies()
		})
	}
	wg.Wait()
	loaded, err := attachpolicy.Load(path, attachpolicy.ProcessTrust())
	if err != nil {
		t.Fatal(err)
	}
	// Only one access approval per interface is consistent; the rest conflict.
	if len(loaded) != 1 || len(d.AttachmentPolicies()) != 1 {
		t.Fatalf("file holds %v, daemon holds %v; want the one approval that won", loaded, d.AttachmentPolicies())
	}
}

// The Linux service account cannot write the root-owned file, so it records
// through the helper; every verdict the helper can give becomes an answer the
// administrator can act on, and only a recorded approval is applied.
func TestApproveAttachmentThroughTheHelper(t *testing.T) {
	direct := fabric.PhysicalAttachmentPolicy{Interface: "en10", Mode: fabric.ModeDirect}
	tests := []struct {
		name      string
		reply     approvehelper.Reply
		err       error
		wantCode  apierr.Code
		wantHint  string
		wantFault bool
	}{
		{name: "added", reply: approvehelper.Reply{Outcome: approvehelper.Added}},
		{name: "already in the file", reply: approvehelper.Reply{Outcome: approvehelper.Present}},
		{
			name: "no helper listening", err: fmt.Errorf("%w: missing", approvehelper.ErrUnavailable),
			wantCode: apierr.PermissionDenied, wantHint: "systemctl enable --now niac-attachment-approve.socket",
		},
		{
			name: "interface gone by the time the helper looked", wantCode: apierr.InterfaceNotFound,
			reply: approvehelper.Reply{Outcome: approvehelper.NotFound, Message: "gone"}, wantHint: "en10",
		},
		{
			name: "contradicts the file", wantCode: apierr.Conflict, wantHint: "niac attachment-policy",
			reply: approvehelper.Reply{Outcome: approvehelper.Conflict, Message: "duplicate"},
		},
		{
			name: "file not root-owned", wantCode: apierr.PermissionDenied, wantHint: "regular file owned by",
			reply: approvehelper.Reply{Outcome: approvehelper.Untrusted, Message: "mode 0666"},
		},
		{
			name: "helper refuses this account", wantCode: apierr.PermissionDenied,
			reply:    approvehelper.Reply{Outcome: approvehelper.Refused, Message: "uid 1000"},
			wantHint: "niac attachment-policy add en10=direct",
		},
		{
			name: "malformed", wantCode: apierr.InvalidInput, wantHint: "ascending order",
			reply: approvehelper.Reply{Outcome: approvehelper.Invalid, Message: "bad"},
		},
		{
			name:      "helper failed",
			reply:     approvehelper.Reply{Outcome: approvehelper.Failed, Message: "disk"},
			wantFault: true,
		},
		{name: "broken transport", err: errors.New("reset by peer"), wantFault: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, path := approvingDaemon(t)
			d.cfg.AttachmentPolicyTrust = attachpolicy.TrustUID(uint32(os.Geteuid()) + 1)
			var asked []string
			d.cfg.AttachmentRecorder = func(policy attachpolicy.Policy) (approvehelper.Reply, error) {
				asked = append(asked, attachpolicy.Format(policy))
				return tt.reply, tt.err
			}
			err := d.ApproveAttachment(wire(direct))
			if !slices.Equal(asked, []string{"en10=direct"}) {
				t.Fatalf("helper asked %v, want [en10=direct]", asked)
			}
			if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
				t.Errorf("the daemon wrote %s itself", path)
			}
			assertHelperAnswer(t, d, err, tt.wantCode, tt.wantHint, tt.wantFault)
		})
	}
}

// assertHelperAnswer checks the daemon's answer to one helper verdict: an
// internal fault, a typed refusal with a hint naming wantHint, or success,
// and that only a success applied the approval.
func assertHelperAnswer(t *testing.T, d *Daemon, err error, wantCode apierr.Code, wantHint string, wantFault bool) {
	t.Helper()
	applied := len(d.AttachmentPolicies()) == 1
	if !wantFault && wantCode == "" {
		if err != nil || !applied {
			t.Fatalf("ApproveAttachment() = %v, applied = %v; want a recorded, applied approval", err, applied)
		}
		return
	}
	if applied {
		t.Errorf("an unrecorded approval was applied: %v", d.AttachmentPolicies())
	}
	refusal, typed := apierr.As(err)
	if wantFault {
		if err == nil || typed {
			t.Fatalf("ApproveAttachment() = %v, want an internal fault", err)
		}
		return
	}
	if !typed || refusal.Code != wantCode || !strings.Contains(refusal.Hint, wantHint) {
		t.Fatalf("ApproveAttachment() = %v, want %s with a hint naming %q", err, wantCode, wantHint)
	}
}
