// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package attachpolicy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

const testUID = 4242

// testRecorder is the root helper over a temporary file, built the way
// niac record-approval builds it, with eth0 and eth1 as the host interfaces.
func testRecorder(t *testing.T) (ifpolicy.Recorder[attachpolicy.Policy], string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), attachpolicy.FileName)
	return ifpolicy.Recorder[attachpolicy.Policy]{
		File:       attachpolicy.File(path, ifpolicy.ProcessTrust()),
		AllowedUID: testUID,
		Interfaces: func() ([]string, error) { return []string{"eth0", "eth1"}, nil },
	}, path
}

// The root helper's decisions in niac's grammar, carried over unchanged from
// the helper niac had before it adopted foundation ifpolicy.
func TestDecide(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		uid      uint32
		line     string
		want     ifpolicy.Verdict
		wantFile string
	}{
		{
			name:     "direct is recorded",
			uid:      testUID,
			line:     "add eth0=direct",
			want:     ifpolicy.VerdictAdded,
			wantFile: "eth0=direct\n",
		},
		{
			name: "trunk is recorded", uid: testUID, line: "add eth1=trunk:200,201", want: ifpolicy.VerdictAdded,
			wantFile: "eth1=trunk:200,201\n",
		},
		{
			name:     "access beside an existing trunk",
			existing: "# lab\neth1=trunk:200\n",
			uid:      testUID,
			line:     "add eth1=access:210",
			want:     ifpolicy.VerdictAdded,
			wantFile: "# lab\neth1=trunk:200\neth1=access:210\n",
		},
		{
			name: "a policy the file holds writes nothing", existing: "eth0=direct\n", uid: testUID,
			line: "add eth0=direct", want: ifpolicy.VerdictPresent, wantFile: "eth0=direct\n",
		},
		{name: "another account is refused", uid: 0, line: "add eth0=direct", want: ifpolicy.VerdictRefused},
		{name: "an interface the host lacks", uid: testUID, line: "add wlan9=direct", want: ifpolicy.VerdictNotFound},
		{
			name: "a path is not an interface",
			uid:  testUID,
			line: "add ../../etc/shadow=direct",
			want: ifpolicy.VerdictNotFound,
		},
		{name: "garbage", uid: testUID, line: "rm -rf /", want: ifpolicy.VerdictInvalid},
		{name: "a VLAN out of range", uid: testUID, line: "add eth0=access:4095", want: ifpolicy.VerdictInvalid},
		{name: "a non-canonical line", uid: testUID, line: "add eth0=access:0200", want: ifpolicy.VerdictInvalid},
		{
			name: "direct beside an existing access approval", existing: "eth0=access:200\n", uid: testUID,
			line: "add eth0=direct", want: ifpolicy.VerdictConflict, wantFile: "eth0=access:200\n",
		},
		{name: "a bare policy has no verb", uid: testUID, line: "eth0=direct", want: ifpolicy.VerdictInvalid},
		{
			name: "replace switches the interface", existing: "# lab\neth0=access:200\n", uid: testUID,
			line: "replace eth0=direct", want: ifpolicy.VerdictChanged, wantFile: "# lab\neth0=direct\n",
		},
		{
			name: "replace with what the file holds writes nothing", existing: "eth1=trunk:200,201\n", uid: testUID,
			line: "replace eth1=trunk:200", want: ifpolicy.VerdictPresent, wantFile: "eth1=trunk:200,201\n",
		},
		{
			name: "remove leaves a commented-out approval alone", existing: "#eth0=direct\neth1=direct\n", uid: testUID,
			line: "remove #eth0=direct", want: ifpolicy.VerdictInvalid, wantFile: "#eth0=direct\neth1=direct\n",
		},
		{
			name: "remove withdraws one approval", existing: "eth0=direct\neth1=trunk:200\n", uid: testUID,
			line: "remove eth1=trunk:200", want: ifpolicy.VerdictRemoved, wantFile: "eth0=direct\n",
		},
		{
			name: "remove may name an interface the host no longer has", existing: "wlan9=direct\neth0=direct\n",
			uid: testUID, line: "remove wlan9=direct", want: ifpolicy.VerdictRemoved, wantFile: "eth0=direct\n",
		},
		{
			name: "remove of a policy the file does not hold", existing: "eth0=direct\n", uid: testUID,
			line: "remove eth0=access:200", want: ifpolicy.VerdictAbsent, wantFile: "eth0=direct\n",
		},
		{
			name: "another account may not remove", existing: "eth0=direct\n", uid: 0,
			line: "remove eth0=direct", want: ifpolicy.VerdictRefused, wantFile: "eth0=direct\n",
		},
		{
			name:     "change narrows a trunk",
			existing: "eth1=trunk:200,201\n",
			uid:      testUID,
			line:     "change eth1=trunk:200,201 eth1=trunk:200",
			want:     ifpolicy.VerdictChanged,
			wantFile: "eth1=trunk:200\n",
		},
		{
			name: "change to an interface the host lacks", existing: "wlan9=direct\n", uid: testUID,
			line: "change wlan9=direct wlan9=access:200", want: ifpolicy.VerdictNotFound, wantFile: "wlan9=direct\n",
		},
		{
			name: "change of a policy the file does not hold", existing: "eth0=direct\n", uid: testUID,
			line: "change eth0=access:200 eth0=direct", want: ifpolicy.VerdictAbsent, wantFile: "eth0=direct\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder, path := testRecorder(t)
			if tt.existing != "" {
				if err := os.WriteFile(path, []byte(tt.existing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			reply := recorder.Decide(tt.uid, tt.line)
			if reply.Verdict != tt.want {
				t.Fatalf("outcome = %s (%s), want %s", reply.Verdict, reply.Message, tt.want)
			}
			assertPolicyFile(t, path, tt.wantFile)
		})
	}
}
