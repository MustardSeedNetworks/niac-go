package library_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// setAside returns the only file NIAC set aside beside path.
func setAside(t *testing.T, path string) string {
	t.Helper()
	asides, err := filepath.Glob(path + fileformat.UnreadMark + "*")
	if err != nil || len(asides) != 1 {
		t.Fatalf("set aside = %v, %v; want one file", asides, err)
	}
	return asides[0]
}

func TestRecordingABundleKeepsAnIndexItCannotRead(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		want    error
	}{
		"a later version": {`{"format":2,"bundles":[]}`, fileformat.ErrNewer},
		"no number":       {`{"version":"old","files":{}}`, nil},
		"damaged":         {`{"format":1,`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, library.BundleIndexName)
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			err := library.RecordBundleInstall(root, "new", map[string]string{"walks/a.walk": "sum"})
			if !errors.Is(err, tc.want) {
				t.Fatalf("RecordBundleInstall = %v, want %v", err, tc.want)
			}
			kept := path
			if tc.want == nil {
				kept = setAside(t, path)
				if index, readErr := library.ReadBundleIndex(root); readErr != nil || index.Version != "new" ||
					len(index.Files) != 1 {
					t.Errorf("index = %+v, %v", index, readErr)
				}
			}
			if now, readErr := os.ReadFile(kept); readErr != nil || string(now) != tc.content {
				t.Errorf("%s = %q, %v", kept, now, readErr)
			}
		})
	}
}
