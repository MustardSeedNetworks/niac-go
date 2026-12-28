package daemon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDaemonRecordsItsTokenFile(t *testing.T) {
	dataDir := t.TempDir()
	d := &Daemon{cfg: Config{DataDir: dataDir, TokenFile: filepath.Join(dataDir, "tokens.json")}}

	d.recordTokenFile()

	if got, err := os.ReadFile(filepath.Join(dataDir, "api-token-file.json")); err != nil ||
		string(got) != "{\n  \"format\": 1,\n  \"path\": \"tokens.json\"\n}\n" {
		t.Errorf("record = %q, %v", got, err)
	}
}
