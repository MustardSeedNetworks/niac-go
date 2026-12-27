// SPDX-License-Identifier: BUSL-1.1

package i18n_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/apierrtest"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

func findingTexts(t *testing.T, lang string) map[string]string {
	t.Helper()
	data, err := os.ReadFile("locales/" + lang + "/findings.json")
	if err != nil {
		t.Fatal(err)
	}
	var texts map[string]string
	if err = json.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	return texts
}

// A finding has its text in each language, and they name the same values. It
// follows a field, or a dash in the terminal, so it is no sentence of its own.
func TestEveryFindingHasItsTexts(t *testing.T) {
	codes := append(declaredCodes(t, "findings.go", "Finding"),
		apierr.TextMoreFindings+"_one", apierr.TextMoreFindings+"_other")
	slices.Sort(codes)
	english := findingTexts(t, "en")
	for _, lang := range []string{"en", "es"} {
		texts := findingTexts(t, lang)
		if known := slices.Sorted(maps.Keys(texts)); !slices.Equal(known, codes) {
			t.Errorf("%s has texts for\n%q, want\n%q", lang, known, codes)
		}
		for code, text := range texts {
			if text == "" || strings.HasSuffix(text, ".") {
				t.Errorf("%s: %s is empty or ends with a full stop: %q", lang, code, text)
			}
			if got, want := namedIn(text), namedIn(english[code]); !slices.Equal(got, want) {
				t.Errorf("%s: the text of %s names %q, and in English %q", lang, code, got, want)
			}
		}
	}
}

func TestAFindingIsSaidInEnglishAndSentWithItsCode(t *testing.T) {
	kind := errors.New("invalid")
	values := apierr.Values{"min": 1, "max": 60}
	err := fmt.Errorf("capture: %w", i18n.FoundWalkTimeoutOutOfRange.Err(kind, values))
	if !errors.Is(err, kind) || err.Error() != "capture: the timeout must be between 1 and 60 seconds" {
		t.Errorf("error = %v", err)
	}
	got, ok := i18n.FindingOf(err, "timeout")
	if !ok || got.Field != "timeout" || got.Reason != "the timeout must be between 1 and 60 seconds" ||
		got.Text == nil || got.Text.Code != "walk_timeout_out_of_range" || !maps.Equal(got.Text.Values, values) {
		t.Errorf("finding = %+v, text %+v, %v", got, got.Text, ok)
	}
	apierrtest.TextsAreSent(t, apierr.New(apierr.InvalidInput, "m", "h").WithDetails(got))
	if other, isFinding := i18n.FindingOf(kind, "timeout"); isFinding {
		t.Errorf("another error is the finding %+v", other)
	}
}
