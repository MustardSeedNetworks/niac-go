// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package approvehelper_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/approvehelper"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

const testUID = 4242

func testRecorder(t *testing.T) (approvehelper.Recorder, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), attachpolicy.FileName)
	return approvehelper.Recorder{
		PolicyPath: path,
		Trust:      attachpolicy.ProcessTrust(),
		AllowedUID: testUID,
		Interfaces: func() ([]string, error) { return []string{"eth0", "eth1"}, nil },
	}, path
}

func TestDecide(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		uid      uint32
		line     string
		want     approvehelper.Outcome
		wantFile string
	}{
		{
			name:     "direct is recorded",
			uid:      testUID,
			line:     "add eth0=direct",
			want:     approvehelper.Added,
			wantFile: "eth0=direct\n",
		},
		{
			name: "trunk is recorded", uid: testUID, line: "add eth1=trunk:200,201", want: approvehelper.Added,
			wantFile: "eth1=trunk:200,201\n",
		},
		{
			name:     "access beside an existing trunk",
			existing: "# lab\neth1=trunk:200\n",
			uid:      testUID,
			line:     "add eth1=access:210",
			want:     approvehelper.Added,
			wantFile: "# lab\neth1=trunk:200\neth1=access:210\n",
		},
		{
			name: "a policy the file holds writes nothing", existing: "eth0=direct\n", uid: testUID,
			line: "add eth0=direct", want: approvehelper.Present, wantFile: "eth0=direct\n",
		},
		{name: "another account is refused", uid: 0, line: "add eth0=direct", want: approvehelper.Refused},
		{name: "an interface the host lacks", uid: testUID, line: "add wlan9=direct", want: approvehelper.NotFound},
		{
			name: "a path is not an interface",
			uid:  testUID,
			line: "add ../../etc/shadow=direct",
			want: approvehelper.NotFound,
		},
		{name: "garbage", uid: testUID, line: "rm -rf /", want: approvehelper.Invalid},
		{name: "a VLAN out of range", uid: testUID, line: "add eth0=access:4095", want: approvehelper.Invalid},
		{name: "a non-canonical line", uid: testUID, line: "add eth0=access:0200", want: approvehelper.Invalid},
		{
			name: "direct beside an existing access approval", existing: "eth0=access:200\n", uid: testUID,
			line: "add eth0=direct", want: approvehelper.Conflict, wantFile: "eth0=access:200\n",
		},
		{name: "a bare policy has no verb", uid: testUID, line: "eth0=direct", want: approvehelper.Invalid},
		{
			name: "replace switches the interface", existing: "# lab\neth0=access:200\n", uid: testUID,
			line: "replace eth0=direct", want: approvehelper.Changed, wantFile: "# lab\neth0=direct\n",
		},
		{
			name: "replace with what the file holds writes nothing", existing: "eth1=trunk:200,201\n", uid: testUID,
			line: "replace eth1=trunk:200", want: approvehelper.Present, wantFile: "eth1=trunk:200,201\n",
		},
		{
			name: "remove leaves a commented-out approval alone", existing: "#eth0=direct\neth1=direct\n", uid: testUID,
			line: "remove #eth0=direct", want: approvehelper.Invalid, wantFile: "#eth0=direct\neth1=direct\n",
		},
		{
			name: "remove withdraws one approval", existing: "eth0=direct\neth1=trunk:200\n", uid: testUID,
			line: "remove eth1=trunk:200", want: approvehelper.Removed, wantFile: "eth0=direct\n",
		},
		{
			name: "remove may name an interface the host no longer has", existing: "wlan9=direct\neth0=direct\n",
			uid: testUID, line: "remove wlan9=direct", want: approvehelper.Removed, wantFile: "eth0=direct\n",
		},
		{
			name: "remove of a policy the file does not hold", existing: "eth0=direct\n", uid: testUID,
			line: "remove eth0=access:200", want: approvehelper.Absent, wantFile: "eth0=direct\n",
		},
		{
			name: "another account may not remove", existing: "eth0=direct\n", uid: 0,
			line: "remove eth0=direct", want: approvehelper.Refused, wantFile: "eth0=direct\n",
		},
		{
			name: "change narrows a trunk", existing: "eth1=trunk:200,201\n", uid: testUID,
			line: "change eth1=trunk:200,201 eth1=trunk:200", want: approvehelper.Changed, wantFile: "eth1=trunk:200\n",
		},
		{
			name: "change to an interface the host lacks", existing: "wlan9=direct\n", uid: testUID,
			line: "change wlan9=direct wlan9=access:200", want: approvehelper.NotFound, wantFile: "wlan9=direct\n",
		},
		{
			name: "change of a policy the file does not hold", existing: "eth0=direct\n", uid: testUID,
			line: "change eth0=access:200 eth0=direct", want: approvehelper.Absent, wantFile: "eth0=direct\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder, path := testRecorder(t)
			if tt.existing != "" {
				if err := os.WriteFile(path, []byte(tt.existing), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			reply := recorder.Decide(tt.uid, tt.line)
			if reply.Outcome != tt.want {
				t.Fatalf("outcome = %s (%s), want %s", reply.Outcome, reply.Message, tt.want)
			}
			assertFile(t, path, tt.wantFile)
		})
	}
}

// assertFile checks path holds want, or does not exist when want is "".
func assertFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if want == "" {
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("file written for a refused request: %q, %v", data, err)
		}
		return
	}
	if err != nil || string(data) != want {
		t.Fatalf("file = %q (%v), want %q", data, err, want)
	}
}

func TestDecideRefusesAnUntrustedFile(t *testing.T) {
	recorder, path := testRecorder(t)
	if err := os.WriteFile(path, []byte("eth1=direct\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	reply := recorder.Decide(testUID, "add eth0=direct")
	if reply.Outcome != approvehelper.Untrusted {
		t.Fatalf("outcome = %s (%s), want %s", reply.Outcome, reply.Message, approvehelper.Untrusted)
	}
}

func TestParseRequest(t *testing.T) {
	tests := []struct {
		line    string
		wantErr bool
	}{
		{line: "add eth0=direct"},
		{line: "replace eth0=access:200"},
		{line: "remove eth0=trunk:200,201"},
		{line: "change eth0=direct eth0=access:200"},
		{line: "eth0=direct", wantErr: true},
		{line: "delete eth0=direct", wantErr: true},
		{line: "add eth0=direct eth1=direct", wantErr: true},
		{line: "add  eth0=direct", wantErr: true},
		{line: "change eth0=direct", wantErr: true},
		{line: "change eth0=direct eth1=direct", wantErr: true},
		{line: "change eth0=direct eth0=direct", wantErr: true},
		{line: "add eth0=access:0200", wantErr: true},
		{line: "remove /etc/shadow", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			request, err := approvehelper.ParseRequest(tt.line)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseRequest(%q) error = %v, want error %v", tt.line, err, tt.wantErr)
			}
			if err == nil && request.Line() != tt.line {
				t.Errorf("Line() = %q, want %q", request.Line(), tt.line)
			}
		})
	}
}
