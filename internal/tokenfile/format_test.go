package tokenfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

func TestARefusedTokenFileIsNotEdited(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		want    error
	}{
		"a later version": {`{"format":2,"tokens":{}}`, fileformat.ErrNewer},
		"no number":       {`{"tokens":[]}`, fileformat.ErrUnreadable},
		"another field":   {`{"format":1,"tokens":[],"more":1}`, fileformat.ErrUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tokens.json")
			// Made by NIAC, Windows lets only this account read it. Writing over it keeps that.
			if err := tokenfile.EditFile(path, func(*tokenfile.File) error { return nil }); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			err := tokenfile.EditFile(path, func(*tokenfile.File) error {
				t.Error("the change was asked for")
				return nil
			})
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), path) {
				t.Errorf("EditFile = %v, want %v and the file's name", err, tc.want)
			}
			if now, readErr := os.ReadFile(path); readErr != nil || string(now) != tc.content {
				t.Errorf("the file is now %q, %v", now, readErr)
			}
		})
	}
}
