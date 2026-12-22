package snmp

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/mibfacts"
	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
)

const (
	starterWalkGlob    = "../../library/starter/walks/*.walk"
	mibDeviationsPath  = "testdata/mib-deviations.tsv"
	mibCoveragePath    = "../../../docs/design/mib-module-coverage.md"
	updateCoverageFlag = "NIAC_MIB_COVERAGE_UPDATE"
)

type shippedWalk struct {
	name      string
	generated bool
	entries   []WalkEntry
}

func starterWalks(t *testing.T) []shippedWalk {
	t.Helper()
	paths, err := filepath.Glob(starterWalkGlob)
	if err != nil || len(paths) == 0 {
		t.Fatalf("no starter walks at %s: %v", starterWalkGlob, err)
	}
	walks := make([]shippedWalk, 0, len(paths))
	for _, path := range paths {
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		walks = append(walks, shippedWalk{
			name:      filepath.Base(path),
			generated: strings.HasPrefix(string(content), "# Source: generated"),
			entries:   parseShippedWalk(t, content),
		})
	}

	return walks
}

func parseShippedWalk(t *testing.T, content []byte) []WalkEntry {
	t.Helper()
	entries, err := ParseWalkContent(content)
	if err != nil {
		t.Fatal(err)
	}

	return entries
}

// Every shipped walk agrees with the MIBs, or is a capture whose device does
// not and is recorded doing so.
func TestStarterWalksMatchTheirMIBs(t *testing.T) {
	recorded := loadMIBDeviations(t)
	for _, walk := range starterWalks(t) {
		t.Run(walk.name, func(t *testing.T) {
			want := recorded[walk.name]
			delete(recorded, walk.name)
			if walk.generated && len(want) > 0 {
				t.Fatalf("%s is generated: fix the walk, do not record its deviations", walk.name)
			}
			assertDeviations(t, walk.entries, want)
		})
	}
	for name := range recorded {
		t.Errorf("%s records deviations for %s, which is not a starter walk", mibDeviationsPath, name)
	}
}

func TestPackWalksMatchTheirMIBs(t *testing.T) {
	for _, name := range packwalks.Names() {
		t.Run(name, func(t *testing.T) {
			content, err := packwalks.Content(name)
			if err != nil {
				t.Fatal(err)
			}
			assertDeviations(t, parseShippedWalk(t, content), nil)
		})
	}
}

func assertDeviations(t *testing.T, entries []WalkEntry, want map[string]int) {
	t.Helper()
	findings, _, err := CheckWalkDeclarations(entries)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	example := map[string]string{}
	for _, finding := range findings {
		key := fmt.Sprintf("%s\t%s::%s", finding.Kind, finding.Module, finding.Field)
		got[key]++
		example[key] = finding.String()
	}
	for key, count := range got {
		if want[key] != count {
			t.Errorf("%s: %d bindings, %d recorded, such as %s", key, count, want[key], example[key])
		}
	}
	for key, count := range want {
		if got[key] == 0 {
			t.Errorf("%s: %d recorded, none found", key, count)
		}
	}
}

func loadMIBDeviations(t *testing.T) map[string]map[string]int {
	t.Helper()
	content, err := os.ReadFile(mibDeviationsPath)
	if err != nil {
		t.Fatal(err)
	}
	deviations := map[string]map[string]int{}
	for line := range strings.Lines(string(content)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) != 5 {
			t.Fatalf("%s: %q has %d fields, want 5", mibDeviationsPath, line, len(fields))
		}
		count, convErr := strconv.Atoi(fields[3])
		if convErr != nil {
			t.Fatal(convErr)
		}
		if deviations[fields[0]] == nil {
			deviations[fields[0]] = map[string]int{}
		}
		deviations[fields[0]][fields[1]+"\t"+fields[2]] = count
	}

	return deviations
}

// A walk validated through the public entry point is told which line breaks
// the MIB, and is still accepted: the value may be what a real device says.
func TestValidateWalkContentReportsMIBContradictions(t *testing.T) {
	const clean = `.1.3.6.1.2.1.2.2.1.6.1 = Hex-STRING: 00 11 22
 33 44 55
.1.3.6.1.2.1.2.2.1.8.1 = INTEGER: 1
.1.3.6.1.2.1.4.24.4.1.5.10.1.0.0.255.255.0.0.0.10.0.0.1 = INTEGER: 3
`
	tests := []struct {
		name    string
		content string
		line    int
		message string
	}{
		{name: "clean", content: clean},
		{
			name:    "enumeration out of range after a wrapped value",
			content: strings.Replace(clean, "8.1 = INTEGER: 1", "8.1 = INTEGER: 9", 1),
			line:    3,
			message: "IF-MIB::ifOperStatus contradicts its MIB: 9 is not one of the declared values",
		},
		{
			name:    "route index one field short",
			content: strings.Replace(clean, ".0.0.0.10.0.0.1 =", ".0.0.10.0.0.1 =", 1),
			line:    4,
			message: "index of 12 arcs does not fit INDEX",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := ValidateWalkContent("test.walk", []byte(test.content))
			if err != nil {
				t.Fatal(err)
			}
			warnings := slices.DeleteFunc(result.Issues, func(issue ValidationIssue) bool {
				return !strings.Contains(issue.Message, "contradicts its MIB")
			})
			if test.message == "" {
				if len(warnings) != 0 {
					t.Fatalf("clean walk reported %+v", warnings)
				}

				return
			}
			if len(warnings) != 1 {
				t.Fatalf("warnings = %+v, want one", warnings)
			}
			got := warnings[0]
			if got.Line != test.line || got.Severity != "warning" || !strings.Contains(got.Message, test.message) {
				t.Errorf("got %+v, want a warning on line %d containing %q", got, test.line, test.message)
			}
		})
	}
}

// TestMIBModuleCoverage scores each starter walk against the modules it
// implements and keeps the checked-in report current. The generated walks must
// stay visibly below the captures: a score that cannot tell a 326-row fixture
// from a recorded switch measures nothing.
func TestMIBModuleCoverage(t *testing.T) {
	facts, err := mibfacts.Standard()
	if err != nil {
		t.Fatal(err)
	}
	walks := starterWalks(t)
	scores := map[string][]mibfacts.ModuleCoverage{}
	bestGenerated, worstCapture := 0, -1
	for _, walk := range walks {
		oids := make([]string, 0, len(walk.entries))
		for _, entry := range walk.entries {
			oids = append(oids, entry.OID)
		}
		scores[walk.name] = facts.Coverage(oids)
		answered := answeredObjects(scores[walk.name])
		if walk.generated {
			bestGenerated = max(bestGenerated, answered)
		} else if worstCapture < 0 || answered < worstCapture {
			worstCapture = answered
		}
	}
	if bestGenerated*2 >= worstCapture {
		t.Errorf("best generated walk answers %d standard objects, worst capture %d: want less than half",
			bestGenerated, worstCapture)
	}

	report := mibCoverageReport(walks, scores)
	if os.Getenv(updateCoverageFlag) != "" {
		if err = os.WriteFile(mibCoveragePath, []byte(report), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	checkedIn, err := os.ReadFile(mibCoveragePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(checkedIn) != report {
		t.Errorf("%s is stale: run %s=1 go test ./internal/protocols/snmp -run TestMIBModuleCoverage",
			mibCoveragePath, updateCoverageFlag)
	}
}

func answeredObjects(scores []mibfacts.ModuleCoverage) int {
	total := 0
	for _, score := range scores {
		total += score.Answered
	}

	return total
}

func mibCoverageReport(walks []shippedWalk, scores map[string][]mibfacts.ModuleCoverage) string {
	var report strings.Builder
	report.WriteString("# MIB module coverage of the starter walks\n\n" +
		"Plan row F9(c). Each score is the readable, non-obsolete objects of a standard\n" +
		"MIB module that the walk answers at least one instance of, out of all the module\n" +
		"declares. A module no object of which is answered is left out. Vendor modules are\n" +
		"not scored: see `docs/MIB_FACTS.md`.\n\n" +
		"Regenerate:\n\n```bash\n" + updateCoverageFlag +
		"=1 go test ./internal/protocols/snmp -run TestMIBModuleCoverage\n```\n\n" +
		"| Walk | Source | Bindings | Modules | Standard objects answered |\n| --- | --- | ---: | ---: | ---: |\n")
	ordered := slices.Clone(walks)
	slices.SortStableFunc(ordered, func(left, right shippedWalk) int {
		return answeredObjects(scores[right.name]) - answeredObjects(scores[left.name])
	})
	for _, walk := range ordered {
		source := "captured"
		if walk.generated {
			source = "generated"
		}
		fmt.Fprintf(&report, "| `%s` | %s | %d | %d | %d |\n", walk.name, source, len(walk.entries),
			len(scores[walk.name]), answeredObjects(scores[walk.name]))
	}

	for _, walk := range ordered {
		fmt.Fprintf(
			&report,
			"\n## %s\n\n| Module | Answered | Declared | Score |\n| --- | ---: | ---: | ---: |\n",
			walk.name,
		)
		for _, score := range scores[walk.name] {
			fmt.Fprintf(&report, "| %s | %d | %d | %d%% |\n",
				score.Module, score.Answered, score.Readable, score.Answered*100/score.Readable)
		}
	}
	return report.String()
}
