package config_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

func TestAnInvalidLegacyLineIsLoggedByItsNumber(t *testing.T) {
	var logs bytes.Buffer
	logging.SetErrorOutput(&logs)
	t.Cleanup(func() { logging.SetErrorOutput(nil) })

	path := filepath.Join(t.TempDir(), "old.cfg")
	if err := os.WriteFile(path, []byte("device edge-1 {\nsnmp_community planted\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadLegacy(path); err != nil {
		t.Fatal(err)
	}
	if got := logs.String(); !strings.Contains(got, "invalid line 2") || strings.Contains(got, "planted") {
		t.Errorf("logged %q, want the line's number without its text", got)
	}
}
