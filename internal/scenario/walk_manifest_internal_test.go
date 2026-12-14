package scenario

import (
	"os"
	"strings"
	"testing"
)

const walkManifestPath = "../../docs/PACK_WALKS.md"

type walkManifestRow struct {
	model, base, reason string
}

// docs/PACK_WALKS.md is the manifest of walk-backed and generated pack
// devices. It must list every built-in profile once, name the walk each one
// actually replays, and say why each generated role has none.
func TestPackWalkManifestMatchesProfiles(t *testing.T) {
	rows := readWalkManifest(t)

	for _, profile := range Profiles() {
		row, ok := rows[profile.Role]
		if !ok {
			t.Errorf("%s: role missing from %s", profile.Role, walkManifestPath)
			continue
		}
		delete(rows, profile.Role)
		if row.model != profile.Model {
			t.Errorf("%s: model %q, profile has %q", profile.Role, row.model, profile.Model)
		}
		want := packWalk(profile)
		if want == "" {
			want = "generated"
		}
		if row.base != want {
			t.Errorf("%s: base %q, profile replays %q", profile.Role, row.base, want)
		}
		switch {
		case want == "generated" && row.reason == "":
			t.Errorf("%s: generated with no reason", profile.Role)
		case want != "generated" && row.reason != "":
			t.Errorf("%s: walk-backed but gives a reason %q", profile.Role, row.reason)
		}
	}
	for role := range rows {
		t.Errorf("%s: in %s but no built-in profile has that role", role, walkManifestPath)
	}
}

func readWalkManifest(t *testing.T) map[string]walkManifestRow {
	t.Helper()
	content, err := os.ReadFile(walkManifestPath)
	if err != nil {
		t.Fatal(err)
	}
	rows := make(map[string]walkManifestRow)
	for line := range strings.Lines(string(content)) {
		cells := strings.Split(strings.TrimSpace(line), "|")
		if len(cells) != 6 || cells[0] != "" || cells[5] != "" {
			continue
		}
		role := strings.TrimSpace(cells[1])
		if role == "Role" || strings.HasPrefix(role, "---") {
			continue
		}
		if _, dup := rows[role]; dup {
			t.Errorf("%s: listed twice in %s", role, walkManifestPath)
		}
		rows[role] = walkManifestRow{
			model:  strings.TrimSpace(cells[2]),
			base:   strings.Trim(strings.TrimSpace(cells[3]), "`"),
			reason: strings.TrimSpace(cells[4]),
		}
	}
	if len(rows) == 0 {
		t.Fatalf("no table rows in %s", walkManifestPath)
	}
	return rows
}
