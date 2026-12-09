// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package approvehelper

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

const testUID = 4242

func testRecorder(t *testing.T) (Recorder, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), attachpolicy.FileName)
	return Recorder{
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
		want     Outcome
		wantFile string
	}{
		{name: "direct is recorded", uid: testUID, line: "eth0=direct", want: Added, wantFile: "eth0=direct\n"},
		{
			name: "trunk is recorded", uid: testUID, line: "eth1=trunk:200,201", want: Added,
			wantFile: "eth1=trunk:200,201\n",
		},
		{
			name: "access beside an existing trunk", existing: "# lab\neth1=trunk:200\n", uid: testUID,
			line: "eth1=access:210", want: Added, wantFile: "# lab\neth1=trunk:200\neth1=access:210\n",
		},
		{
			name: "a policy the file holds writes nothing", existing: "eth0=direct\n", uid: testUID,
			line: "eth0=direct", want: Present, wantFile: "eth0=direct\n",
		},
		{name: "another account is refused", uid: 0, line: "eth0=direct", want: Refused},
		{name: "an interface the host lacks", uid: testUID, line: "wlan9=direct", want: NotFound},
		{name: "a path is not an interface", uid: testUID, line: "../../etc/shadow=direct", want: NotFound},
		{name: "garbage", uid: testUID, line: "rm -rf /", want: Invalid},
		{name: "a VLAN out of range", uid: testUID, line: "eth0=access:4095", want: Invalid},
		{name: "a non-canonical line", uid: testUID, line: "eth0=access:0200", want: Invalid},
		{
			name: "direct beside an existing access approval", existing: "eth0=access:200\n", uid: testUID,
			line: "eth0=direct", want: Conflict, wantFile: "eth0=access:200\n",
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
			data, err := os.ReadFile(path)
			if tt.wantFile == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("file written for a refused request: %q, %v", data, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != tt.wantFile {
				t.Fatalf("file = %q, want %q", data, tt.wantFile)
			}
		})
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
	if reply.Outcome != Untrusted {
		t.Fatalf("outcome = %s (%s), want %s", reply.Outcome, reply.Message, Untrusted)
	}
}

func TestReadRequest(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string
	}{
		{name: "one line", input: "eth0=direct\n", want: "eth0=direct"},
		{name: "only the first line counts", input: "eth0=direct\neth1=direct\n", want: "eth0=direct"},
		{name: "no newline", input: "eth0=direct", wantErr: "newline-terminated"},
		{name: "oversize", input: strings.Repeat("a", maxRequestBytes+1), wantErr: "longer than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readRequest(strings.NewReader(tt.input))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
