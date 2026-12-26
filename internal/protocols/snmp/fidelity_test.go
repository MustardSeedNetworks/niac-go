package snmp

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// F1a: the harness over every shipped starter walk. The harness itself lives
// in fidelity.go, shared with the F8 authoring-parity gate.

// runFidelity loads one walk into a fresh agent and reports what the wire
// makes of it.
func runFidelity(t *testing.T, path string) FidelityReport {
	t.Helper()

	walk, err := readWalkFile(path)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	source := walk.entries

	agent := NewAgent(createTestDevice(), 0)
	if loadErr := agent.LoadWalkFile(path); loadErr != nil {
		t.Fatalf("load %s: %v", path, loadErr)
	}
	agent.Reindex()

	budget := SweepBudget(len(source))
	next, nextBreak := SweepGetNext(agent, budget)
	bulk, bulkBreak := SweepGetBulk(agent, budget)

	report := BuildFidelityReport(filepath.Base(path), source, next, agent.WalkContract())
	report.Rejected = walk.leftOut.Rows
	report.OrderingBreak = firstNonEmpty(nextBreak, bulkBreak)
	if mismatch := DiffSweeps(next, bulk); mismatch != "" {
		report.SweepMismatch = mismatch
	}
	// A sweep that stopped early did not visit the whole MIB, so every OID it
	// never reached looks dropped. Say so rather than reporting a number that
	// is the harness's, not the agent's.
	if nextBreak != "" {
		report.Incomplete = true
		report.Verdicts = map[string]int{}
		report.Buckets = map[string]int{}
		report.ByColumn = map[string]int{}
		report.Unclassified = 0
		report.Samples = nil
	}
	return report
}

// writeFidelityReport drops the artifact where CI can collect it.
func writeFidelityReport(t *testing.T, reports []FidelityReport) {
	t.Helper()
	dir := os.Getenv("NIAC_FIDELITY_REPORT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create report dir: %v", err)
	}
	body, err := json.MarshalIndent(reports, "", "  ")
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, "walk-fidelity.json"), body, 0o600); writeErr != nil {
		t.Fatalf("write report: %v", writeErr)
	}
}

// fidelityBaseline is the ratchet. Row F1a merged it red on purpose — the
// harness had to land before the defects it found could be fixed — and row
// F1b emptied it: every shipped walk now arrives byte-identical or inside a
// signed substitution. It stays empty. Nothing may be added to this map
// without a finding recorded alongside it in
// ~/.claude/plans/niac-replay-fidelity.md, and the test fails just as loudly
// on an entry that has become too generous as on one that is exceeded.
//
// The numbers are unclassified rows: a source OID that the contract says
// should have arrived byte-identical and did not.
func fidelityBaseline() map[string]int {
	return map[string]int{}
}

// TestWalkReplayFidelity is the F1a harness over every shipped starter walk.
func TestWalkReplayFidelity(t *testing.T) {
	paths := starterWalkPaths(t)
	_, corpus := os.LookupEnv("NIAC_WALK_CORPUS")

	reports := make([]FidelityReport, 0, len(paths))
	for _, path := range paths {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			report := runFidelity(t, path)
			reports = append(reports, report)

			if report.OrderingBreak != "" {
				t.Errorf("sweep ordering: %s", report.OrderingBreak)
			}
			if report.SweepMismatch != "" {
				t.Errorf("GET-NEXT and GET-BULK disagree: %s", report.SweepMismatch)
			}
			assertFidelity(t, name, report, corpus)
		})
	}
	writeFidelityReport(t, reports)
}

// corpusWalks is how many walks the corpus has at least. Raise it when it grows.
const corpusWalks = 745

// corpusLeftOut is the rows the loader may leave out of the corpus's walks. The
// recording ends in the middle of a line; the content package takes its repaired
// copy. No shipped starter walk loses a row.
func corpusLeftOut() map[string]int {
	return map[string]int{"cisco-iou-l3-adventerprisek9-1552t.walk": 1}
}

// assertFidelity judges one walk's report.
func assertFidelity(t *testing.T, name string, report FidelityReport, corpus bool) {
	t.Helper()

	// A rejected row never reaches the source side either, so the verdict
	// counts cannot see it.
	leftOut := 0
	if corpus {
		leftOut = corpusLeftOut()[name]
	}
	if report.Rejected != leftOut {
		t.Errorf("%d rows can't be read, want %d", report.Rejected, leftOut)
	}

	allowed := fidelityBaseline()[name]
	switch {
	case report.Unclassified > allowed:
		t.Errorf(
			"%d unclassified rows, baseline %d — every source OID must arrive byte-identical or in one contract bucket\n%s",
			report.Unclassified,
			allowed,
			strings.Join(report.Samples, "\n"),
		)
	case report.Unclassified < allowed:
		t.Errorf(
			"%d unclassified rows but the baseline still allows %d; lower the baseline in fidelityBaseline",
			report.Unclassified, allowed,
		)
	}
}

// starterWalkPaths returns the walks under test: the 18 shipped ones by
// default, or the off-repo corpus when NIAC_WALK_CORPUS points at it. The
// corpus is 745 sanitized walks; the nightly run compares them.
func starterWalkPaths(t *testing.T) []string {
	t.Helper()

	dir, corpus := os.LookupEnv("NIAC_WALK_CORPUS")
	if !corpus {
		dir = filepath.Join("..", "..", "library", "starter", "walks")
	}
	// The corpus nests walks under a directory per vendor; the shipped set is
	// flat. Walking covers both.
	var paths []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".walk") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan %s: %v", dir, err)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		// An empty directory passing silently is how this gate would rot.
		t.Fatalf("no walks under %s; the harness would be measuring nothing", dir)
	}
	if corpus && len(paths) < corpusWalks {
		t.Fatalf("%d walks under %s, want at least %d", len(paths), dir, corpusWalks)
	}
	// ParseWalkFile refuses a path containing "..", by design. Resolve the
	// relative walks directory rather than weakening that check.
	for index, path := range paths {
		absolute, absErr := filepath.Abs(path)
		if absErr != nil {
			t.Fatalf("resolve %s: %v", path, absErr)
		}
		paths[index] = absolute
	}
	return paths
}
