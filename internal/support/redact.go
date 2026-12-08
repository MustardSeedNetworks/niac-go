package support

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// Placeholder replaces every credential a bundle would otherwise carry. It is
// a single fixed string rather than a length-preserving mask so a reader can
// see at a glance that a value was removed, not merely obscured.
const Placeholder = "[REDACTED]"

// Redact zeroes every credential a scenario carries, in place.
//
// Redaction is structural, over the typed fields, not textual: a scan for
// "public" would both miss an operator's real community string and rewrite
// every unrelated occurrence of the word.
func Redact(cfg *config.Config) {
	if cfg == nil {
		return
	}
	for i := range cfg.Devices {
		redactDevice(&cfg.Devices[i])
	}
}

func redactDevice(device *config.Device) {
	redactSNMP(&device.SNMPConfig)
	if device.SNMPv3Config != nil {
		for i := range device.SNMPv3Config.Users {
			user := &device.SNMPv3Config.Users[i]
			redactIfSet(&user.AuthPassword)
			redactIfSet(&user.PrivPassword)
		}
	}
	if device.FTPConfig != nil {
		for i := range device.FTPConfig.Users {
			redactIfSet(&device.FTPConfig.Users[i].Password)
		}
	}
}

func redactSNMP(snmp *config.SNMPConfig) {
	redactIfSet(&snmp.Community)
	for i := range snmp.CommunityIncludes {
		redactIfSet(&snmp.CommunityIncludes[i].Community)
	}
	if snmp.Traps != nil {
		redactIfSet(&snmp.Traps.Community)
	}
}

// redactIfSet leaves an unset field unset: writing a placeholder into a field
// the operator never configured would make the bundle claim a credential
// exists where none does.
func redactIfSet(value *string) {
	if *value != "" {
		*value = Placeholder
	}
}

// Secrets returns every credential value a scenario carries, so free text the
// structural redactor cannot reach -- log lines, command output -- can be
// scrubbed of the same values.
func Secrets(cfg *config.Config) []string {
	if cfg == nil {
		return nil
	}
	var out []string
	appendIfSet := func(value string) {
		if value != "" {
			out = append(out, value)
		}
	}
	for i := range cfg.Devices {
		device := &cfg.Devices[i]
		appendIfSet(device.SNMPConfig.Community)
		for _, include := range device.SNMPConfig.CommunityIncludes {
			appendIfSet(include.Community)
		}
		if device.SNMPConfig.Traps != nil {
			appendIfSet(device.SNMPConfig.Traps.Community)
		}
		if device.SNMPv3Config != nil {
			for _, user := range device.SNMPv3Config.Users {
				appendIfSet(user.AuthPassword)
				appendIfSet(user.PrivPassword)
			}
		}
		if device.FTPConfig != nil {
			for _, user := range device.FTPConfig.Users {
				appendIfSet(user.Password)
			}
		}
	}
	return out
}

// bearerPattern and credentialAssignment catch the two shapes a secret takes
// in free text when its value is not one the caller knew to pass: an
// Authorization header, and a key=value or "key": "value" pair whose key names
// a credential.
var (
	bearerPattern = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/=-]+`)

	credentialAssignment = regexp.MustCompile(
		`(?i)\b(token|community|password|passphrase|secret|api[_-]?key)\b(\s*[:=]\s*)"?[^"\s,}]+"?`)
)

// ScrubText removes known secret values from free text and masks anything
// still shaped like a credential.
//
// The known values come first because they are exact: a community string that
// happens to look like a word is removed by value, not by pattern. The
// patterns are the backstop for a secret this package was never told about.
func ScrubText(text string, secrets []string) string {
	// Every form of every secret, longest first: replacing a short secret
	// first would cut a longer one that contains it and leave the rest.
	type pattern struct {
		form  string
		short bool
	}
	var patterns []pattern
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		for _, form := range secretForms(secret) {
			patterns = append(patterns, pattern{form: form, short: len(secret) < minSubstringSecretLen})
		}
	}
	slices.SortStableFunc(patterns, func(a, b pattern) int { return len(b.form) - len(a.form) })
	for _, p := range patterns {
		if p.short {
			text = replaceWholeToken(text, p.form)
			continue
		}
		text = strings.ReplaceAll(text, p.form, Placeholder)
	}
	text = bearerPattern.ReplaceAllString(text, "Bearer "+Placeholder)
	return credentialAssignment.ReplaceAllString(text, "$1$2"+Placeholder)
}

// spokenCredential catches a credential named in prose ("password hunter2"),
// which ScrubText's key=value form does not.
var spokenCredential = regexp.MustCompile(
	`(?i)\b(token|community|password|passphrase|secret|api[_-]?key)(\s+)[^\s,;:]+`)

// ScrubLogText is ScrubText for a log line quoting an error: the known
// values and credential shapes, then a credential named in prose. It is what
// the API's error resolver applies to every cause it logs.
func ScrubLogText(text string, secrets []string) string {
	return spokenCredential.ReplaceAllString(ScrubText(text, secrets), "$1$2"+Placeholder)
}

// minSubstringSecretLen is the shortest secret removed wherever it appears.
// A shorter one ("abc") is removed only as a whole token, so it does not
// shred every word that happens to contain it.
const minSubstringSecretLen = 4

// replaceWholeToken replaces form wherever it stands as a whole token, that
// is, not flanked by a letter, digit or underscore.
func replaceWholeToken(text, form string) string {
	token := regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(form) + `($|[^A-Za-z0-9_])`)
	// Adjacent occurrences share a boundary character, so one pass can
	// leave every second one; repeat until nothing changes.
	for {
		replaced := token.ReplaceAllString(text, "${1}"+Placeholder+"${2}")
		if replaced == text {
			return text
		}
		text = replaced
	}
}

// secretForms is a secret as error text and logs may quote it: verbatim,
// Go-quoted (%q), JSON-escaped and URL-query-escaped.
func secretForms(secret string) []string {
	forms := []string{secret}
	quoted := strconv.Quote(secret)
	forms = append(forms, quoted[1:len(quoted)-1])
	if encoded, err := json.Marshal(secret); err == nil {
		forms = append(forms, string(encoded[1:len(encoded)-1]))
	}
	return append(forms, url.QueryEscape(secret))
}
