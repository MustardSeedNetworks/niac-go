// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package attachpolicy_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

func mustParse(t *testing.T, values ...string) []attachpolicy.Policy {
	t.Helper()
	policies := make([]attachpolicy.Policy, len(values))
	for i, value := range values {
		policy, err := attachpolicy.Parse(value)
		if err != nil {
			t.Fatal(err)
		}
		policies[i] = policy
	}
	return policies
}

func formats(policies []attachpolicy.Policy) []string {
	out := make([]string, len(policies))
	for i, policy := range policies {
		out[i] = attachpolicy.Format(policy)
	}
	return out
}

// D-NIAC-86: switching an approved interface to another mode replaces only
// what the new mode contradicts.
func TestTransition(t *testing.T) {
	tests := []struct {
		name         string
		existing     []string
		approve      string
		wantResult   string
		wantReplaced []string
	}{
		{name: "first approval", approve: "en10=direct", wantResult: "en10=direct"},
		{name: "already held", existing: []string{"en10=direct"}, approve: "en10=direct", wantResult: "en10=direct"},
		{
			name: "direct to trunk", existing: []string{"en10=direct", "en11=direct"}, approve: "en10=trunk:200",
			wantResult: "en10=trunk:200", wantReplaced: []string{"en10=direct"},
		},
		{
			name:         "tagged to direct",
			existing:     []string{"en10=trunk:200,201", "en10=access:210"},
			approve:      "en10=direct",
			wantResult:   "en10=direct",
			wantReplaced: []string{"en10=trunk:200,201", "en10=access:210"},
		},
		{
			name: "access moves VLAN", existing: []string{"en10=access:200"}, approve: "en10=access:210",
			wantResult: "en10=access:210", wantReplaced: []string{"en10=access:200"},
		},
		{
			name: "trunk widens", existing: []string{"en10=trunk:200,202"}, approve: "en10=trunk:201",
			wantResult: "en10=trunk:200,201,202", wantReplaced: []string{"en10=trunk:200,202"},
		},
		{
			name: "trunk already carries the VLAN", existing: []string{"en10=trunk:200,201"}, approve: "en10=trunk:201",
			wantResult: "en10=trunk:200,201",
		},
		{
			name:       "access beside trunk is the native VLAN",
			existing:   []string{"en10=trunk:200"},
			approve:    "en10=access:210",
			wantResult: "en10=access:210",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			approval := attachpolicy.Transition(mustParse(t, tt.existing...), mustParse(t, tt.approve)[0])
			if got := attachpolicy.Format(approval.Result); got != tt.wantResult {
				t.Errorf("Result = %s, want %s", got, tt.wantResult)
			}
			if got := formats(
				approval.Replaced,
			); !slices.Equal(got, tt.wantReplaced) &&
				len(got)+len(tt.wantReplaced) > 0 {
				t.Errorf("Replaced = %v, want %v", got, tt.wantReplaced)
			}
		})
	}
}

func TestReplaceKeepsCommentsAndOtherInterfaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), attachpolicy.FileName)
	if err := os.WriteFile(path, []byte("# lab\nen10=direct\neth0=access:200\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	approval, err := attachpolicy.Replace(path, trustSelf(), mustParse(t, "en10=trunk:200")[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := formats(approval.Replaced); !slices.Equal(got, []string{"en10=direct"}) {
		t.Errorf("Replaced = %v", got)
	}
	if data, _ := os.ReadFile(path); string(data) != "# lab\neth0=access:200\nen10=trunk:200\n" {
		t.Errorf("file = %q", data)
	}
}
