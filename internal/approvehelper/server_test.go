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
			line:     "eth0=direct",
			want:     approvehelper.Added,
			wantFile: "eth0=direct\n",
		},
		{
			name: "trunk is recorded", uid: testUID, line: "eth1=trunk:200,201", want: approvehelper.Added,
			wantFile: "eth1=trunk:200,201\n",
		},
		{
			name: "access beside an existing trunk", existing: "# lab\neth1=trunk:200\n", uid: testUID,
			line: "eth1=access:210", want: approvehelper.Added, wantFile: "# lab\neth1=trunk:200\neth1=access:210\n",
		},
		{
			name: "a policy the file holds writes nothing", existing: "eth0=direct\n", uid: testUID,
			line: "eth0=direct", want: approvehelper.Present, wantFile: "eth0=direct\n",
		},
		{name: "another account is refused", uid: 0, line: "eth0=direct", want: approvehelper.Refused},
		{name: "an interface the host lacks", uid: testUID, line: "wlan9=direct", want: approvehelper.NotFound},
		{
			name: "a path is not an interface",
			uid:  testUID,
			line: "../../etc/shadow=direct",
			want: approvehelper.NotFound,
		},
		{name: "garbage", uid: testUID, line: "rm -rf /", want: approvehelper.Invalid},
		{name: "a VLAN out of range", uid: testUID, line: "eth0=access:4095", want: approvehelper.Invalid},
		{name: "a non-canonical line", uid: testUID, line: "eth0=access:0200", want: approvehelper.Invalid},
		{
			name: "direct beside an existing access approval", existing: "eth0=access:200\n", uid: testUID,
			line: "eth0=direct", want: approvehelper.Conflict, wantFile: "eth0=access:200\n",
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
	reply := recorder.Decide(testUID, "eth0=direct")
	if reply.Outcome != approvehelper.Untrusted {
		t.Fatalf("outcome = %s (%s), want %s", reply.Outcome, reply.Message, approvehelper.Untrusted)
	}
}
