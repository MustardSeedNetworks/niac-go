//go:build !windows

package tokenstore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestTokenStore_RejectsWorldReadableFile asserts ReadFile
// refuses to read a token file whose mode bits are wider than 0o600.
// This is the security invariant the gate enforces — a leaked token
// is worse than no auth.
func TestTokenStore_RejectsWorldReadableFile(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "tokens.json")

	body := mustEncode(t, mustEntry(t, "rw", keptToken, "read-write"))
	if writeErr := os.WriteFile(path, body, 0o644); writeErr != nil {
		t.Fatalf("write token file: %v", writeErr)
	}

	_, loadErr := ReadFile(path)
	if loadErr == nil {
		t.Fatal("ReadFile accepted a 0o644 file; expected refusal")
	}
	if !errors.Is(loadErr, ErrTokenFileWorldReadable) {
		t.Errorf("ReadFile returned %v, want ErrTokenFileWorldReadable", loadErr)
	}
}
