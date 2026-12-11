package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLocateFindsRecordingsByDigest(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "vendor", "ups"), 0o750); err != nil {
		t.Fatal(err)
	}
	recording := []byte("1.3.6.1.4.1.318.1.1.1.2.2.1.0|66|100\n")
	other := []byte("1.3.6.1.4.1.9.9.13.1.3.1.3.1|66|21\n")
	for name, data := range map[string][]byte{"vendor/ups/unit.snmprec": recording, "other.walk": other} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	digest := func(data []byte) string {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	walks, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = walks.Close() })

	tests := []struct {
		name    string
		digests []string
		want    map[string]string
		wantErr error
	}{
		{
			name:    "found under a subdirectory",
			digests: []string{digest(recording)},
			want:    map[string]string{digest(recording): "vendor/ups/unit.snmprec"},
		},
		{
			name:    "a digest no file has",
			digests: []string{digest(recording), digest([]byte("absent"))},
			wantErr: errRecordingNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sources []packSource
			for _, d := range tt.digests {
				sources = append(sources, packSource{recording: d})
			}
			got, locateErr := locate(walks, sources)
			if !errors.Is(locateErr, tt.wantErr) {
				t.Fatalf("err = %v, want %v", locateErr, tt.wantErr)
			}
			for d, name := range tt.want {
				if filepath.ToSlash(got[d]) != name {
					t.Errorf("located %s at %q, want %q", d, got[d], name)
				}
			}
		})
	}
}
