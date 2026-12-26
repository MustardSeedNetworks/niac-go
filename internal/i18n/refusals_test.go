// SPDX-License-Identifier: BUSL-1.1

package i18n_test

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

type refusalText struct{ Message, Hint string }

func refusalTexts(t *testing.T, lang string) map[string]refusalText {
	t.Helper()
	data, err := os.ReadFile("locales/" + lang + "/refusals.json")
	if err != nil {
		t.Fatal(err)
	}
	var texts map[string]refusalText
	if err = json.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	return texts
}

func declaredCodes(t *testing.T, path, kind string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok || len(spec.Values) != 1 {
			return true
		}
		if name, named := spec.Type.(*ast.Ident); !named || name.Name != kind {
			return true
		}
		code, unquoteErr := strconv.Unquote(spec.Values[0].(*ast.BasicLit).Value)
		if unquoteErr != nil {
			t.Fatal(unquoteErr)
		}
		codes = append(codes, code)
		return true
	})
	slices.Sort(codes)
	return codes
}

func namedIn(text string) []string {
	names := regexp.MustCompile(`\{\{\w+\}\}`).FindAllString(text, -1)
	slices.Sort(names)
	return slices.Compact(names)
}

// sharedRefusals are what roots refuses by itself, with the values it sends. The last
// line of a list that was cut is a finding, and has its text among those.
func sharedRefusals() map[string][]string {
	shared := map[string][]string{}
	for _, code := range apierr.TextCodes() {
		if code != apierr.TextMoreFindings {
			shared[code] = nil
		}
	}
	shared[apierr.TextInternalFault] = []string{"{{request}}"}
	shared[apierr.TextCSRFUnavailable] = []string{"{{request}}"}
	return shared
}

// A refusal has its texts in each language, and they name the same values. That
// the values are the ones a handler gives, a test of the API checks.
func TestEveryRefusalHasItsTexts(t *testing.T) {
	shared := sharedRefusals()
	codes := slices.AppendSeq(declaredCodes(t, "refusals.go", "Refusal"), maps.Keys(shared))
	slices.Sort(codes)
	english := refusalTexts(t, "en")
	for code, values := range shared {
		if got := namedIn(english[code].Message + english[code].Hint); !slices.Equal(got, values) {
			t.Errorf("the text of %s names %q, and roots sends %q", code, got, values)
		}
	}
	for _, lang := range []string{"en", "es"} {
		texts := refusalTexts(t, lang)
		if known := slices.Sorted(maps.Keys(texts)); !slices.Equal(known, codes) {
			t.Errorf("%s has texts for\n%q, want\n%q", lang, known, codes)
		}
		for code, text := range texts {
			// A fault of the daemon has no hint of its own, in any language.
			hinted := text.Hint == "" && english[code].Hint == "" || strings.HasSuffix(text.Hint, ".")
			if !strings.HasSuffix(text.Message, ".") || !hinted {
				t.Errorf("%s: %s lacks a message or a hint that ends with a full stop: %+v", lang, code, text)
			}
			want := namedIn(english[code].Message + english[code].Hint)
			if got := namedIn(text.Message + text.Hint); !slices.Equal(got, want) {
				t.Errorf("%s: the texts of %s name %q, and in English %q", lang, code, got, want)
			}
		}
	}
}

func TestARefusalIsSaidInEnglishAndSentWithItsCode(t *testing.T) {
	// A value that looks like a placeholder is a value all the same.
	values := apierr.Values{"path": "{{command}}", "command": "ls -ld /srv"}
	got := i18n.RefusedPathDenied.Refuse(apierr.PermissionDenied, values)
	if got.Code != apierr.PermissionDenied ||
		got.Message != "The service cannot access {{command}}: permission denied." ||
		!strings.Contains(got.Hint, "`ls -ld /srv`") {
		t.Errorf("refusal = %+v", got)
	}
	if got.Text == nil || got.Text.Code != "path_denied" || !maps.Equal(got.Text.Values, values) {
		t.Errorf("text = %+v, want path_denied with %v", got.Text, values)
	}
}

func TestAFaultPointsAtTheLog(t *testing.T) {
	cause := errors.New("disk gone")
	got := i18n.RefusedFilesNotListed.Fault(cause, "journalctl -u niac", nil)
	if got.Code != apierr.Internal || !errors.Is(got, cause) ||
		got.Message != "The file list could not be read." ||
		!strings.Contains(got.Hint, "journalctl -u niac") || strings.Contains(got.Hint, "disk gone") {
		t.Errorf("fault = %+v", got)
	}
	if got.Text == nil || got.Text.Values["log"] != "journalctl -u niac" {
		t.Errorf("text = %+v, want the log's place in it", got.Text)
	}
}
