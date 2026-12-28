// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

const noTokens = `{"format":1,"tokens":[]}` + "\n"

// wantKept checks that the files beside name hold contents, that err names each of
// them, and that name itself holds no token.
func (i install) wantKept(name string, err error, contents ...string) {
	i.t.Helper()
	files, listErr := storedfile.Asides(filepath.Join(i.dataDir, name))
	if listErr != nil {
		i.t.Fatal(listErr)
	}
	var got []string
	for _, file := range files {
		relative := filepath.Join(filepath.Dir(name), filepath.Base(file))
		got = append(got, i.read(relative))
		if err == nil || !strings.Contains(err.Error(), relative) {
			i.t.Errorf("the message %v does not name %s", err, relative)
		}
	}
	slices.Sort(got)
	slices.Sort(contents)
	if !slices.Equal(got, contents) {
		i.t.Errorf("beside the token file: %q, want %q", got, contents)
	}
	if raw := i.read(name); raw != noTokens {
		i.t.Errorf("token file = %q, want none", raw)
	}
}

// An empty token file never takes the place of one with something in it without a trace.
func TestWhatWasInAnEmptiedTokenFileIsKept(t *testing.T) {
	const unusable = `{"format":1,"tokens":[{"name":"x","sha256":"short","scope":"admin"}]}`
	old := digestFile(t, "a", "b")
	for name, tc := range map[string]struct {
		older, newer string // "" for no file
		again        bool
		kept         []string
		says         string // "" for no report
	}{
		"the newer one is damaged":         {older: old, newer: "{", kept: []string{old, "{"}, says: "None works until"},
		"it was deleted or moved away":     {older: old, kept: []string{old}, says: "one that was moved is not used"},
		"nothing in it can be used":        {older: old, newer: unusable, kept: []string{old, unusable}, says: "none of these"},
		"it is damaged and there was none": {newer: "{", kept: []string{"{"}, says: "None works until"},
		"it is too large": {
			older: old, newer: strings.Repeat(" ", 1<<20) + "x", kept: []string{old}, says: "Not everything in it could be kept",
		},
		"it was made after the copy": {
			newer: digestFile(t, "late"), again: true, kept: []string{digestFile(t, "late")}, says: "late",
		},
		"every token was removed":               {older: old, newer: noTokens},
		"it is gone, and the older one emptied": {older: noTokens, again: true},
	} {
		for _, path := range []string{"tokens.json", filepath.Join("private", "tokens.json")} {
			t.Run(name+", "+filepath.ToSlash(path), func(t *testing.T) {
				older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
				if tc.older != "" {
					older.write(path, tc.older)
				}
				if tc.newer != "" {
					newer.write(path, tc.newer)
				}
				newer.record(path)
				err := updatepolicy.KeepTokenFile(t.Context(), newer.dataDir, older.dataDir, tc.again)
				if tc.says == "" && err != nil ||
					tc.says != "" &&
						(!errors.Is(err, updatepolicy.ErrTokensDropped) || !strings.Contains(err.Error(), tc.says)) {
					t.Errorf("KeepTokenFile = %v, want %q", err, tc.says)
				}
				older.wantKept(path, err, tc.kept...)
			})
		}
	}
}

// Taking an update back failed, and the older release left a file that says nothing.
func TestWhatWasInAnEmptiedTokenFileIsKeptOnTheWayForward(t *testing.T) {
	older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
	current := digestFile(t, "a")
	older.write("tokens.json", "{")
	newer.write("tokens.json", current)
	newer.record("tokens.json")
	path := filepath.Join(newer.dataDir, "tokens.json")
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	// From the open file: on Windows, os.Stat looks up later, by the path, which file it was.
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	before, err := file.Stat()
	if err = errors.Join(err, file.Close()); err != nil {
		t.Fatal(err)
	}

	err = updatepolicy.ForwardTokens(t.Context(), older.dataDir, newer.dataDir)

	newer.wantKept("tokens.json", err, current, "{")
	files, listErr := storedfile.Asides(path)
	if listErr != nil || len(files) == 0 {
		t.Fatalf("beside the token file: %v, %v", files, listErr)
	}
	after, err := os.Stat(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Errorf("%s is another file than the one that was there", files[0])
	}
	if after.Mode() != before.Mode() {
		t.Errorf("%s has the mode %v, want %v", files[0], after.Mode(), before.Mode())
	}
}

// Taking the update back is cut short and begun again. What was kept is there once.
func TestWhatWasInAnEmptiedTokenFileIsKeptOnce(t *testing.T) {
	older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
	old := digestFile(t, "a")
	older.write("tokens.json", old)
	newer.write("tokens.json", "{")
	newer.record("tokens.json")
	for _, again := range []bool{false, true} {
		err := updatepolicy.KeepTokenFile(t.Context(), newer.dataDir, older.dataDir, again)
		if !errors.Is(err, updatepolicy.ErrTokensDropped) ||
			!strings.Contains(err.Error(), "What was in it is now in") {
			t.Errorf("KeepTokenFile = %v, want the kept file named", err)
		}
	}
	files, err := storedfile.Asides(filepath.Join(older.dataDir, "tokens.json"))
	if err != nil || len(files) != 2 {
		t.Errorf("beside the token file: %v, %v; want the older and the newer one", files, err)
	}
}
