// SPDX-License-Identifier: BUSL-1.1

package api_test

import (
	"encoding/json"
	"go/ast"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// englishFindings are the findings that no page can cause, or that are the words of
// something else. They have no code and stay in English.
func englishFindings() []englishRefusal {
	const shape = "a request the page does not write"
	const read = "the page takes it from the walk that the daemon read"
	return []englishRefusal{
		{in: "Apply", says: "%w: configuration is required", why: shape},
		{in: "Apply", says: "%w: unsupported operation", why: shape},
		{in: "ValidateCustomProfile", why: read},
		{in: "addDevice", says: "%w: device type", why: shape},
		{in: "addDevice", says: "%w: device identity", why: shape},
		{in: "addDevice", says: "%w: MAC suffix", why: shape},
		{in: "addDevice", says: "%w: invalid MAC", why: shape},
		{in: "addDevice", says: "%w: invalid IP", why: shape},
		{in: "moveDevice", why: "the canvas is smaller than its bounds"},
		{in: "validateLinkProperties", says: "%w: VLAN", why: "the page checks the VLANs itself"},
		{in: "validatePayload", why: shape},
		{in: "validateProfileIdentity", why: read},
		{in: "validateProfileInterfaces", why: read},
		{in: "SnoopToPCAP", says: "%w: missing", why: "its caller looks for the mark first"},
		{in: "authProtocol", why: shape},
		{in: "clientFor", says: "%w: version", why: shape},
		{in: "detailAt", why: "the text of the parser that read the file"},
		{in: "findingAt", why: "only for an error that was made of no finding"},
		{in: "invalidBPFFilter", why: "libpcap's words about the filter"},
		{in: "missingDetails", why: shape},
		{in: "newDiagnostic", why: "it adds the text itself"},
		{in: "payloadProblem", why: shape},
		{in: "privProtocol", why: shape},
		{in: "problem", why: shape},
		{in: "validateFaultPayload", why: shape},
		{in: "validateMaskPayload", why: shape},
		{in: "validateQueryParam", why: "a query the page writes itself"},
		{in: "validateRadioBindings", why: "no page starts a scenario with radios"},
		{in: "validateReplayFilter", why: "libpcap's words about the filter"},
		{in: "validateReplayRate", says: "rateMode must be", why: shape},
		{in: "validateSimulationStartRequest", says: "either config_path", why: shape},
		{in: "validateSimulationStartRequest", says: "session ID is required", why: shape},
	}
}

// findingsNotWordedYet is how many findings of a file, under internal, have no code
// yet. A new one gets a code, so a number here only goes down.
func findingsNotWordedYet() map[string]int {
	return map[string]int{
		"api/config_diagnostics.go":      2,
		"api/config_ops.go":              1,
		"api/devices_helpers.go":         1,
		"api/devices_validation.go":      4,
		"api/handlers_read.go":           1,
		"api/handlers_scenario.go":       1,
		"api/handlers_simulation.go":     1,
		"daemon/host_ipv6.go":            2,
		"daemon/radios.go":               2,
		"daemon/simulation_preflight.go": 1,
		"daemon/start_refusal.go":        1,
		"fabric/compiler.go":             1,
	}
}

// findingKinds are the errors whose text is a finding, by package. One made of them
// without a finding would reach the page in English.
func findingKinds() map[string][]string {
	return map[string][]string{
		"drafttopology": {"errInvalid", "errNotFound", "errConflict"},
		"scenario":      {"ErrInvalidProfile"},
		"walkcapture":   {"ErrInvalidRequest"},
		"content": {
			"ErrBundleTooLarge", "ErrEntryTooLarge", "ErrPathEscape", "ErrUnknownKind", "ErrUnsupportedType",
		},
		"capture": {"ErrFileTooSmall", "ErrInvalidMagicNumber", "errSnoopRecord", "errSnoopShort", "errSnoopVersion"},
	}
}

// bareFinding is what a finding made without a code says: an apierr.Detail with a
// Reason, a fabric.Diagnostic with a Message, or an error of a kind that is a finding.
func bareFinding(pkg string, node ast.Node) (ast.Expr, bool) {
	switch node := node.(type) {
	case *ast.CompositeLit:
		// Without a type of its own it is an element of a list, and pkg api has no other
		// lists with a Reason.
		if name, ok := selects(node.Type, "apierr"); ok && name == "Detail" || node.Type == nil && pkg == "api" {
			return bareText(node, "Reason")
		}
		_, own := node.Type.(*ast.Ident)
		name, ok := selects(node.Type, "fabric")
		if ok && name == "Diagnostic" || own && pkg == "fabric" || node.Type == nil && pkg == "daemon" {
			return bareText(node, "Message")
		}
	case *ast.CallExpr:
		name, ok := selects(node.Fun, "fmt")
		if ok && name == "Errorf" && slices.ContainsFunc(node.Args, func(arg ast.Expr) bool {
			kind, isName := arg.(*ast.Ident)
			return isName && slices.Contains(findingKinds()[pkg], kind.Name)
		}) {
			return node.Args[0], true
		}
	}
	return nil, false
}

// bareText is the field called name of literal, unless the literal has a Text too.
func bareText(literal *ast.CompositeLit, name string) (ast.Expr, bool) {
	var words ast.Expr
	for _, element := range literal.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			continue
		}
		key, isName := pair.Key.(*ast.Ident)
		switch {
		case isName && key.Name == "Text":
			return nil, false
		case isName && key.Name == name:
			words = pair.Value
		}
	}
	return words, words != nil
}

// A finding that a person can meet has a code, so that the page can word it.
func TestFindingsHaveACode(t *testing.T) {
	known := englishFindings()
	used := make([]bool, len(known))
	bare := map[string]int{}
	eachNode(t, func(file, pkg, in string, node ast.Node) {
		reason, ok := bareFinding(pkg, node)
		if !ok || strings.HasPrefix(file, "i18n/") {
			return
		}
		text := says(t, reason)
		if i := slices.IndexFunc(known, func(e englishRefusal) bool {
			return e.in == in && strings.HasPrefix(text, e.says)
		}); i >= 0 {
			used[i] = true
			return
		}
		bare[file]++
	})
	want := findingsNotWordedYet()
	for _, file := range slices.Sorted(maps.Keys(bare)) {
		if bare[file] != want[file] {
			t.Errorf("%s has %d findings without a code, want %d", file, bare[file], want[file])
		}
	}
	for file, count := range want {
		if bare[file] == 0 {
			t.Errorf("%s has no finding without a code left, and the list says %d", file, count)
		}
	}
	if t.Failed() {
		t.Log("Make a finding with i18n.Found….At or Err, or name it in englishFindings if only a " +
			"program can cause it. Lower a number that is too high.")
	}
	for i, e := range known {
		if !used[i] {
			t.Errorf("no finding is %+v", e)
		}
	}
}

// What a finding is given are the values that its text names.
func TestFindingsCarryTheirValues(t *testing.T) {
	codes := constantsOf(t, "../i18n/findings.go")
	data, err := os.ReadFile("../i18n/locales/en/findings.json")
	if err != nil {
		t.Fatal(err)
	}
	var texts map[string]string
	if err = json.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	made := map[string]bool{}
	for _, found := range callsIn(t, func(string, *ast.CallExpr) bool { return true }) {
		name, values, ok := findingMade(found.call)
		if !ok {
			continue
		}
		made[name] = true
		var named []string
		for _, match := range regexp.MustCompile(`\{\{(\w+)`).FindAllStringSubmatch(texts[codes[name]], -1) {
			named = append(named, match[1])
		}
		slices.Sort(named)
		if given := keysOf(t, values); !slices.Equal(given, slices.Compact(named)) {
			t.Errorf("%s: %s gets the values %q, and its text names %q", found.file, name, given, named)
		}
	}
	for name := range codes {
		if !made[name] {
			t.Errorf("nothing makes the finding %s", name)
		}
	}
}

// findingMade reads i18n.FoundX.At(field, values), i18n.FoundX.Err(kind, values),
// found(i18n.FoundX, values), v.addError(field, i18n.FoundX, values),
// c.add(code, field, i18n.FoundX, values) and routeDiagnostic(code, field, i18n.FoundX).
func findingMade(call *ast.CallExpr) (string, ast.Expr, bool) {
	if len(call.Args) < 2 {
		return "", nil, false
	}
	values := call.Args[len(call.Args)-1]
	if fn, ok := call.Fun.(*ast.Ident); ok {
		switch fn.Name {
		case "found":
			name, constant := selects(call.Args[0], "i18n")
			return name, values, constant
		case "routeDiagnostic":
			name, constant := selects(values, "i18n")
			return name, nil, constant
		}
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", nil, false
	}
	switch method.Sel.Name {
	case "At", "Err":
		name, constant := selects(method.X, "i18n")
		return name, values, constant
	case "add", "addError":
		name, constant := selects(call.Args[len(call.Args)-2], "i18n")
		return name, values, constant
	}
	return "", nil, false
}
