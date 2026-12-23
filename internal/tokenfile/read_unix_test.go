//go:build !windows

package tokenfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

// TestReadFileRefusesAWorldReadableFile asserts ReadFile
// refuses to read a token file whose mode bits are wider than 0o600.
// This is the security invariant the gate enforces — a leaked token
// is worse than no auth.
func TestReadFileRefusesAWorldReadableFile(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "tokens.json")

	body := mustEncode(t, mustEntry(t, "rw", keptToken, "read-write"))
	if writeErr := os.WriteFile(path, body, 0o644); writeErr != nil {
		t.Fatalf("write token file: %v", writeErr)
	}

	_, loadErr := tokenfile.ReadFile(path)
	if loadErr == nil {
		t.Fatal("ReadFile accepted a 0o644 file; expected refusal")
	}
	if !errors.Is(loadErr, tokenfile.ErrWorldReadable) {
		t.Errorf("ReadFile returned %v, want tokenfile.ErrWorldReadable", loadErr)
	}
}
