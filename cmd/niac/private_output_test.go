package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/sanitize"
)

const readableByAll os.FileMode = 0o644

// The mapping and the capture hold what the operator would not share. A file
// already at the path, open to everyone, must not lend them its access.
func TestOperatorFilesArePrivateOverALooserFile(t *testing.T) {
	stub := daemonStub(t, `{"sessions":[{"sessionId":"hospital"}]}`, samplePcapng(t), nil)
	for name, write := range map[string]func(path string) error{
		"mapping": func(path string) error { return saveMapping(path, sanitize.NewMapping()) },
		"capture": func(path string) error {
			return runDump(context.Background(), &dumpOptions{api: stub.URL, pcapFile: path})
		},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "out")
			if err := os.WriteFile(path, []byte("old"), readableByAll); err != nil {
				t.Fatal(err)
			}
			if err := write(path); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
				t.Errorf("mode = %o, want 600", perm)
			}
			if info.Size() == int64(len("old")) {
				t.Error("the old file is still there")
			}
		})
	}
}

func TestDumpPcapKeepsTheOldCaptureWhenTheExportFails(t *testing.T) {
	stub := daemonStub(t, "", nil, nil)
	path := filepath.Join(t.TempDir(), "out.pcapng")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	stub.Close()
	err := runDump(context.Background(), &dumpOptions{api: stub.URL, session: "hospital", pcapFile: path})
	if err == nil {
		t.Fatal("the export succeeded against a closed daemon")
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != "old" {
		t.Errorf("old capture = %q, %v", got, readErr)
	}
}
