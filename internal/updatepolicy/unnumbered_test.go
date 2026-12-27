// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// earlier is a file as a version from before it had a number wrote it.
func earlier(content string) string { return strings.Replace(content, `"format": 1,`, "", 1) }

const earlierRecord = `{"path":"tokens.json"}` + "\n"

// An update from a version whose files have no number is taken back. No token that
// version accepted is lost, whichever of the two versions ran last.
func TestUndoneUpdateKeepsATokenFileWithoutANumber(t *testing.T) {
	both, one := earlier(digestFile(t, "a", "b")), earlier(digestFile(t, "a"))
	for name, tc := range map[string]struct {
		older, newer, newerRecord, want string
	}{
		"the newer version did not start":  {both, both, earlierRecord, both},
		"it started and left the file":     {both, both, "", both},
		"a token was removed by hand":      {both, one, "", one},
		"a new file was made in its place": {both, digestFile(t, "c"), "", digestFile(t, "c")},
	} {
		t.Run(name, func(t *testing.T) {
			older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
			older.write("tokens.json", tc.older)
			older.write("api-token-file.json", earlierRecord)
			newer.write("tokens.json", tc.newer)
			newer.record("tokens.json")
			if tc.newerRecord != "" {
				newer.write("api-token-file.json", tc.newerRecord)
			}
			for _, again := range []bool{false, true} {
				if err := updatepolicy.KeepTokenFile(t.Context(), newer.dataDir, older.dataDir, again); err != nil {
					t.Errorf("KeepTokenFile = %v", err)
				}
			}
			if got := older.read("tokens.json"); got != tc.want {
				t.Errorf("the older version gets %s\nwant %s", got, tc.want)
			}
		})
	}
}

// Taking it back failed after the older version was up, which removed a token.
func TestFailedUndoKeepsATokenFileWithoutANumber(t *testing.T) {
	older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
	older.write("tokens.json", earlier(digestFile(t, "a")))
	older.write("api-token-file.json", earlierRecord)
	newer.write("tokens.json", earlier(digestFile(t, "a", "b")))
	newer.record("tokens.json")
	if err := updatepolicy.ForwardTokens(t.Context(), older.dataDir, newer.dataDir); err != nil {
		t.Errorf("ForwardTokens = %v", err)
	}
	got := newer.read("tokens.json")
	if strings.Contains(got, "format") || !strings.Contains(got, `"name": "a"`) ||
		strings.Contains(got, `"name": "b"`) {
		t.Errorf("the newer version gets %s\nwant token a alone, still without a number", got)
	}
}
