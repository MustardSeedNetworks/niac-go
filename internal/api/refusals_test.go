// SPDX-License-Identifier: BUSL-1.1

package api_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// englishOnly are the refusals that no page can cause. They have no code and stay
// in English. says starts the message, where its function refuses a person too.
func englishOnly() []englishRefusal {
	const (
		address = "an address no page asks for"
		query   = "a query the page writes itself"
		shape   = "a request the page does not write"
		points  = "checkpoints have no page"
		radios  = "no page starts a scenario with radios"
	)
	return []englishRefusal{
		{in: "ApproveAttachment", says: "The attachment mode is not valid.", why: shape},
		{in: "accessPoint", why: radios},
		{in: "assignRadios", why: radios},
		{in: "authoredRadio", why: radios},
		{in: "checkpointStack", why: points},
		{in: "checkpointTarget", why: points},
		{in: "decodePcapUpload", says: "The capture data is not valid base64.", why: shape},
		{in: "dispatchDeviceSubpath", why: address},
		{in: "dispatchSessionSubpath", why: address},
		{in: "errUnknownDraftOperation", why: address},
		{in: "errWalkNameRequired", why: shape},
		{in: "exportLast", why: query},
		{in: "handleAPINotFound", why: address},
		{in: "handleClientErrors", why: "the page's own reports, which it sends in small batches"},
		{in: "handleConfigSchema", why: "the page has its own copy of the schema"},
		{in: "handleDebugLevel", why: "the page offers only the levels there are"},
		{in: "handleDeviceAction", says: "The device action request is incomplete.", why: shape},
		{in: "handleDeviceBatchDelete", says: "The delete request names no devices.", why: shape},
		{in: "handleErrorClear", why: shape},
		{in: "handleFiles", why: query},
		{in: "handleHistory", says: "The history cursor", why: query},
		{in: "handleInterfaces", why: query},
		{in: "handleLibraryDraftByName", why: address},
		{in: "handleLibraryExampleDuplicate", why: shape},
		{in: "handleLibraryInstall", says: "The bundle data is not valid base64.", why: shape},
		{in: "handleLibraryNetworkByName", why: address},
		{in: "handleLibraryWalkSanitizeBatch", says: "The request names no walks", why: shape},
		{in: "handlePcapAnalysis", says: "The request names no analysis ID.", why: address},
		{in: "handleSessionCheckpointRestore", why: points},
		{in: "handleSessionNotifications", why: "the page asks only for devices it lists"},
		{in: "handleSessionPins", says: "A re-pin needs", why: "the page offers only ports there are"},
		{in: "handleSessionPins", says: "The client MAC address", why: "the page moves only clients it lists"},
		{in: "handleSetupComplete", says: "Choose whether updates", why: shape},
		{in: "handleSimulationRecovery", says: "The scenario ID is not valid.", why: shape},
		{in: "handleSimulationSelect", why: "no page selects a scenario in the daemon"},
		{in: "handleSimulationStop", why: shape},
		{in: "handleStandaloneCaptureStart", why: "the page starts none without an interface"},
		{in: "handleSynthesizeWalk", says: "The request path does not name", why: address},
		{in: "handleTopologyExport", why: query},
		{in: "handleUpdateSettings", says: "The update mode must be", why: shape},
		{in: "hostRadioRefusal", why: radios},
		{in: "importRefusal", says: "The import format", why: "the page offers only the formats there are"},
		{in: "radioNetworkRefusal", why: radios},
		{in: "radioRefusal", why: radios},
		{in: "requireIfMatch", why: "a header the page always sends"},
		{in: "simulationRefusal", says: "A trunk binding needs", why: "the page starts no trunk without one"},
	}
}

// notWordedYet is how many refusals of a file, under internal, have no code yet. A
// new one gets a code, so a number here only goes down.
func notWordedYet() map[string]int {
	return map[string]int{
		"api/apierror.go":                     5,
		"api/capture_filter.go":               2,
		"api/config_ops.go":                   8,
		"api/devices.go":                      3,
		"api/devices_helpers.go":              9,
		"api/handlers_account.go":             11,
		"api/handlers_attachment.go":          3,
		"api/handlers_capture.go":             6,
		"api/handlers_device_actions.go":      5,
		"api/handlers_draft_behaviors.go":     2,
		"api/handlers_draft_topology.go":      6,
		"api/handlers_drafts.go":              9,
		"api/handlers_errors.go":              12,
		"api/handlers_factors.go":             9,
		"api/handlers_library.go":             14,
		"api/handlers_maintenance.go":         7,
		"api/handlers_passkey_recovery.go":    3,
		"api/handlers_passkeys.go":            6,
		"api/handlers_read.go":                18,
		"api/handlers_scenario.go":            3,
		"api/handlers_session_pins.go":        3,
		"api/handlers_session_read.go":        1,
		"api/handlers_sessions.go":            2,
		"api/handlers_simulation.go":          19,
		"api/handlers_stepup.go":              3,
		"api/handlers_synthesize_walk.go":     3,
		"api/handlers_update.go":              10,
		"api/handlers_walk_profile.go":        8,
		"api/handlers_walk_profile_create.go": 4,
		"api/handlers_walk_profile_resume.go": 1,
		"api/hostguard.go":                    1,
		"api/library_install.go":              4,
		"api/pcap.go":                         5,
		"api/walk.go":                         3,
		"daemon/attachment_approve.go":        12,
		"daemon/attachment_edit.go":           3,
		"daemon/lifecycle.go":                 1,
		"daemon/runlock.go":                   1,
		"daemon/scenario_load.go":             1,
		"daemon/start_refusal.go":             5,
	}
}

type englishRefusal struct{ in, says, why string }

type refusalCall struct {
	file, in string
	call     *ast.CallExpr
}

// callsIn finds the calls in the daemon's own code for which is says yes, and the
// function or variable each is in. The command line speaks English only.
func callsIn(t *testing.T, is func(pkg string, call *ast.CallExpr) bool) []refusalCall {
	t.Helper()
	var calls []refusalCall
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "cliclient" {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(filepath.ToSlash(path), "../")
		for _, decl := range file.Decls {
			ast.Inspect(decl, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok && is(file.Name.Name, call) {
					calls = append(calls, refusalCall{file: name, in: declares(decl, call), call: call})
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return calls
}

// declares is the name of the function, or of the variable, that call is part of.
func declares(decl ast.Decl, call *ast.CallExpr) string {
	switch decl := decl.(type) {
	case *ast.FuncDecl:
		return decl.Name.Name
	case *ast.GenDecl:
		for _, spec := range decl.Specs {
			if value, ok := spec.(*ast.ValueSpec); ok && value.Pos() <= call.Pos() && call.End() <= value.End() {
				return value.Names[0].Name
			}
		}
	}
	return ""
}

func selects(expr ast.Expr, pkg string) (string, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	from, ok := selector.X.(*ast.Ident)
	return selector.Sel.Name, ok && from.Name == pkg
}

// bareMessage is the argument with the message of a refusal made without a code.
func bareMessage(pkg string, call *ast.CallExpr) (int, bool) {
	if name, ok := selects(call.Fun, "classify"); ok && name == "Cause" {
		return 0, true // roots' own words
	}
	if name, ok := selects(call.Fun, "apierr"); ok {
		at, found := map[string]int{"New": 1, "Wrap": 2, "Invalid": 1}[name]
		return at, found
	}
	fn, ok := call.Fun.(*ast.Ident)
	if !ok || pkg != "api" {
		return 0, false
	}
	at, found := map[string]int{"invalid": 0, "internalFault": 1, "hostFailure": 1}[fn.Name]
	return at, found
}

// says is the message of a refusal up to its first value, or "" when a value is
// all of it.
func says(t *testing.T, message ast.Expr) string {
	t.Helper()
	text := ""
	ast.Inspect(message, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if ok && text == "" && literal.Kind == token.STRING {
			unquoted, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			text = unquoted
		}
		return true
	})
	return text
}

// A refusal that a person can meet has a code, so that the page can word it.
func TestRefusalsHaveACode(t *testing.T) {
	known := englishOnly()
	used := make([]bool, len(known))
	bare := map[string]int{}
	helpers := []string{"invalid", "internalFault", "hostFailure", "storageRefusal"}
	for _, found := range callsIn(t, func(pkg string, call *ast.CallExpr) bool {
		_, ok := bareMessage(pkg, call)
		return ok
	}) {
		if found.file == "api/apierror.go" && slices.Contains(helpers, found.in) ||
			found.file == "i18n/refusals.go" {
			continue // counted where it is called, or makes the refusals that have a code
		}
		at, _ := bareMessage("api", found.call)
		message := says(t, found.call.Args[at])
		if i := slices.IndexFunc(known, func(e englishRefusal) bool {
			return e.in == found.in && strings.HasPrefix(message, e.says)
		}); i >= 0 {
			used[i] = true
			continue
		}
		bare[found.file]++
	}
	want := notWordedYet()
	for _, file := range slices.Sorted(maps.Keys(bare)) {
		if bare[file] != want[file] {
			t.Errorf("%s has %d refusals without a code, want %d", file, bare[file], want[file])
		}
	}
	for file, count := range want {
		if bare[file] == 0 {
			t.Errorf("%s has no refusal without a code left, and the list says %d", file, count)
		}
	}
	if t.Failed() {
		t.Log("Make a refusal with i18n.Refused….Refuse or Fault, or name it in englishOnly " +
			"if only a program can cause it. Lower a number that is too high.")
	}
	for i, e := range known {
		if !used[i] {
			t.Errorf("no refusal is %+v", e)
		}
	}
}

// What a refusal is given are the values that its text names.
func TestRefusalsCarryTheirValues(t *testing.T) {
	codes := refusalCodes(t)
	data, err := os.ReadFile("../i18n/locales/en/refusals.json")
	if err != nil {
		t.Fatal(err)
	}
	var texts map[string]struct{ Message, Hint string }
	if err = json.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	made := 0
	for _, found := range callsIn(t, func(string, *ast.CallExpr) bool { return true }) {
		name, values, isFault, ok := refusalMade(found.call)
		if !ok {
			continue
		}
		made++
		given, text := keysOf(t, values), texts[codes[name]]
		says := text.Message + text.Hint
		if hinted := text.Hint != "" && codes[name] != "daemon_fault"; hinted == isFault {
			t.Errorf("%s: %s: a refusal has a hint and is made by Refuse, a fault has none", found.file, name)
		}
		if isFault {
			given = append(given, "log")
			slices.Sort(given)
			says = text.Message + texts["daemon_fault"].Hint
		}
		var named []string
		for _, match := range regexp.MustCompile(`\{\{(\w+)`).FindAllStringSubmatch(says, -1) {
			named = append(named, match[1])
		}
		slices.Sort(named)
		if named = slices.Compact(named); !slices.Equal(given, named) {
			t.Errorf("%s: %s gets the values %q, and its text names %q", found.file, name, given, named)
		}
	}
	if made == 0 {
		t.Error("no refusal found")
	}
}

// refusalMade reads i18n.RefusedX.Refuse(code, values), and fault or hostFault with
// (cause, i18n.RefusedX, values). A refusal chosen elsewhere is none of them.
func refusalMade(call *ast.CallExpr) (string, ast.Expr, bool, bool) {
	if fn, ok := call.Fun.(*ast.Ident); ok && len(call.Args) == 3 && (fn.Name == "fault" || fn.Name == "hostFault") {
		name, constant := selects(call.Args[1], "i18n")
		return name, call.Args[2], true, constant
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || method.Sel.Name != "Refuse" || len(call.Args) != 2 {
		return "", nil, false, false
	}
	name, constant := selects(method.X, "i18n")
	return name, call.Args[1], false, constant
}

// keysOf are the sorted keys of a literal map, and none for nil.
func keysOf(t *testing.T, values ast.Expr) []string {
	t.Helper()
	literal, ok := values.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var keys []string
	for _, element := range literal.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			t.Fatalf("a value without a name in %v", literal)
		}
		name, isText := pair.Key.(*ast.BasicLit)
		if !isText {
			t.Fatalf("a value whose name is not written out in %v", literal)
		}
		key, err := strconv.Unquote(name.Value)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// refusalCodes are the codes of i18n by the name of their constant.
func refusalCodes(t *testing.T) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../i18n/refusals.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok || len(spec.Values) != 1 {
			return true
		}
		if literal, isText := spec.Values[0].(*ast.BasicLit); isText {
			code, unquoteErr := strconv.Unquote(literal.Value)
			if unquoteErr != nil {
				t.Fatal(unquoteErr)
			}
			codes[spec.Names[0].Name] = code
		}
		return true
	})
	return codes
}
