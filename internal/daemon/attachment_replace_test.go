//go:build unix

package daemon

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

// replaceDaemon is a daemon whose policy file holds file and whose
// --attachment-policy flags are flags, approving both as at start.
func replaceDaemon(t *testing.T, file string, flagValues []string) (*Daemon, string) {
	t.Helper()
	d, path := approvingDaemon(t)
	if file != "" {
		if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	flags, err := attachpolicy.ParseAll(flagValues)
	if err != nil {
		t.Fatal(err)
	}
	fromFile, err := attachpolicy.File(path, ifpolicy.ProcessTrust()).Load()
	if err != nil {
		t.Fatal(err)
	}
	d.cfg.AttachmentPolicyFlags = flags
	d.cfg.AttachmentPolicies = attachpolicy.Merge(flags, fromFile)
	return d, path
}

func replacing(policy string) api.AttachmentApproval {
	parsed, err := attachpolicy.Parse(policy)
	if err != nil {
		panic(err)
	}
	approval := wire(parsed)
	approval.Replace = true
	return approval
}

// D-NIAC-86: picking another mode in the connection picker switches an
// approved interface, live, replacing only what the new mode contradicts.
func TestReplaceApproval(t *testing.T) {
	tests := []struct {
		name         string
		file         string
		flags        []string
		approve      string
		wantReplaced []string
		wantFile     string
		wantApproved []string
		wantCode     apierr.Code
	}{
		{
			name: "direct to access", file: "# lab\nen10=direct\n", approve: "en10=access:200",
			wantReplaced: []string{"en10=direct"}, wantFile: "# lab\nen10=access:200\n",
			wantApproved: []string{"en10=access:200"},
		},
		{
			name: "trunk widens", file: "en10=trunk:200\n", approve: "en10=trunk:201",
			wantReplaced: []string{"en10=trunk:200"}, wantFile: "en10=trunk:200,201\n",
			wantApproved: []string{"en10=trunk:200,201"},
		},
		{
			name: "first approval replaces nothing", approve: "en10=direct",
			wantFile: "en10=direct\n", wantApproved: []string{"en10=direct"},
		},
		{
			name: "flags are kept and merged", file: "en10=direct\n", flags: []string{"lo0=direct"},
			approve: "en10=trunk:200", wantReplaced: []string{"en10=direct"}, wantFile: "en10=trunk:200\n",
			wantApproved: []string{"lo0=direct", "en10=trunk:200"},
		},
		{
			name: "a flag's approval cannot be replaced", flags: []string{"en10=direct"},
			approve: "en10=access:200", wantCode: apierr.Conflict,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, path := replaceDaemon(t, tt.file, tt.flags)
			replaced, err := d.ApproveAttachment(replacing(tt.approve))
			if tt.wantCode != "" {
				if refusal, ok := apierr.As(err); !ok || refusal.Code != tt.wantCode ||
					!strings.Contains(refusal.Message, "--attachment-policy") {
					t.Fatalf("ApproveAttachment() = %v, want %s naming the flag", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("ApproveAttachment() = %v", err)
			}
			if !slices.Equal(replaced, tt.wantReplaced) {
				t.Errorf("replaced = %v, want %v", replaced, tt.wantReplaced)
			}
			assertReplaced(t, d, path, tt.wantFile, tt.wantApproved)
		})
	}
}

// assertReplaced checks what the file holds and what the daemon now approves.
func assertReplaced(t *testing.T, d *Daemon, path, wantFile string, wantApproved []string) {
	t.Helper()
	if data, _ := os.ReadFile(path); string(data) != wantFile {
		t.Errorf("file = %q, want %q", data, wantFile)
	}
	approved := make([]string, 0)
	for _, policy := range d.AttachmentPolicies() {
		approved = append(approved, attachpolicy.Format(policy))
	}
	if !slices.Equal(approved, wantApproved) {
		t.Errorf("approved = %v, want %v", approved, wantApproved)
	}
}
