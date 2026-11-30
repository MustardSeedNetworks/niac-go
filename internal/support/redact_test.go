package support_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// A field the operator never set must stay unset: writing a placeholder into
// it would make the bundle claim a credential exists where none does.
func TestRedactLeavesUnsetFieldsAlone(t *testing.T) {
	cfg := &config.Config{Devices: []config.Device{{
		Name:       "sw1",
		SNMPConfig: config.SNMPConfig{SysName: "sw1"},
	}}}

	support.Redact(cfg)

	if got := cfg.Devices[0].SNMPConfig.Community; got != "" {
		t.Errorf("unset community became %q", got)
	}
	if got := cfg.Devices[0].SNMPConfig.SysName; got != "sw1" {
		t.Errorf("sysName is %q, want sw1", got)
	}
}

// ScrubText's patterns are the backstop for a secret this package was never
// told about -- one the daemon logged that no scenario declares.
func TestScrubTextMasksUndeclaredCredentials(t *testing.T) {
	log := strings.Join([]string{
		`msg="get" community=unknown-to-us`,
		`msg="auth" header="Bearer never-seen-token"`,
		`msg="login" password: hunter2`,
		`msg="listening" addr=0.0.0.0:8445`,
	}, "\n")

	scrubbed := support.ScrubText(log, nil)

	for _, secret := range []string{"unknown-to-us", "never-seen-token", "hunter2"} {
		if strings.Contains(scrubbed, secret) {
			t.Errorf("scrubbed text still holds %q:\n%s", secret, scrubbed)
		}
	}
	if !strings.Contains(scrubbed, "addr=0.0.0.0:8445") {
		t.Errorf("scrubbing removed a diagnostic line:\n%s", scrubbed)
	}
}

// A known value is removed wherever it appears, including in text no pattern
// would match -- that is why the caller passes them.
func TestScrubTextRemovesKnownValues(t *testing.T) {
	scrubbed := support.ScrubText("walking sw1 with s3cret then done", []string{"s3cret"})

	if strings.Contains(scrubbed, "s3cret") {
		t.Errorf("known value survived: %s", scrubbed)
	}
	if !strings.Contains(scrubbed, support.Placeholder) {
		t.Errorf("no placeholder written: %s", scrubbed)
	}
}

func TestScrubTextRemovesEncodedForms(t *testing.T) {
	const secret = `p@ss "w&rd"/<x>`
	tests := []struct {
		name string
		text string
	}{
		{"verbatim", "community " + secret + " refused"},
		{"go-quoted", fmt.Sprintf("community %q refused", secret)},
		{"json-escaped", `{"community":` + mustJSON(t, secret) + `}`},
		{"url-query-escaped", "https://host/walk?community=" + url.QueryEscape(secret)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := support.ScrubText(tt.text, []string{secret})
			for _, leak := range []string{secret, `p@ss \"w&rd\"`, `p@ss \"w&rd\"`, url.QueryEscape(secret)} {
				if strings.Contains(got, leak) {
					t.Fatalf("ScrubText(%q) = %q still holds %q", tt.text, got, leak)
				}
			}
			if !strings.Contains(got, support.Placeholder) {
				t.Fatalf("ScrubText(%q) = %q, want the placeholder", tt.text, got)
			}
		})
	}
}

func TestScrubTextRemovesShortSecretsAsWholeTokens(t *testing.T) {
	tests := []struct{ text, want string }{
		{"community abc refused", "community [REDACTED] refused"},
		{`community "abc" refused`, `community "[REDACTED]" refused`},
		{"abc abc", "[REDACTED] [REDACTED]"},
		{"fabric cabcd abcs", "fabric cabcd abcs"},
	}
	for _, tt := range tests {
		if got := support.ScrubText(tt.text, []string{"abc"}); got != tt.want {
			t.Errorf("ScrubText(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func mustJSON(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestScrubTextReplacesOverlappingSecretsWhole(t *testing.T) {
	tests := []struct {
		secrets []string
		text    string
	}{
		{[]string{"pub", "public-ro"}, "communities public-ro and pub"},
		{[]string{"public", "public-ro"}, "communities public-ro and public"},
		{[]string{"public-ro", "pub"}, `community "public-ro" refused`},
	}
	for _, tt := range tests {
		got := support.ScrubText(tt.text, tt.secrets)
		for _, leak := range []string{"pub", "-ro", "lic"} {
			if strings.Contains(got, leak) {
				t.Errorf("ScrubText(%q, %q) = %q leaves %q", tt.text, tt.secrets, got, leak)
			}
		}
	}
}
