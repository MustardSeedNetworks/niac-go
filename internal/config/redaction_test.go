package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/redact"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// loadFixture reads a fixture, whose include_path starts from this directory.
func loadFixture(t *testing.T, name string) (*Config, string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", "every_field", name))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadYAMLBytes(content)
	if err != nil {
		t.Fatal(err)
	}

	return cfg, string(content)
}

// A credential added to the scenario model fails here until it is hidden.
func TestEveryCredentialFieldIsKnown(t *testing.T) {
	known := []string{
		"CommunityInclude.Community", "Dot1XConfig.SharedSecret", "FtpUser.Password",
		"RADIUSClient.SharedSecret", "RADIUSUser.Password", "SnmpAgent.Community", "SnmpAgent.CommunityIncludes",
		"Snmpv3User.AuthPassword", "Snmpv3User.PrivPassword", "TrapsConfig.Community",
	}
	var found []string
	for _, field := range modelFields(reflect.TypeFor[converter.Config](), make(map[reflect.Type]bool)) {
		// A pin plugs a client into a port; it holds no secret.
		if _, name, _ := strings.Cut(field, "."); redact.Key(name) && field != "LogicalAttachment.Pins" {
			found = append(found, field)
		}
	}
	slices.Sort(found)
	if !slices.Equal(found, known) {
		t.Errorf("credential fields = %v, want %v: add a new one to eachCredential", found, known)
	}
}

func TestWithoutCredentialsLeavesTheOriginalAlone(t *testing.T) {
	cfg, _ := loadFixture(t, "routed.yaml")
	// The same devices again under a segment, the other place they can be.
	cfg.Segments = []Segment{{Tag: 10, Devices: cfg.Devices}}
	before, err := MarshalConfigYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}

	hidden := cfg.WithoutCredentials()

	if got := hidden.Credentials(); !slices.Equal(got, []string{redact.Placeholder}) {
		t.Errorf("%d distinct credentials left, want only the placeholder", len(got))
	}
	after, err := MarshalConfigYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("hiding the copy's credentials changed the original")
	}
}

func TestTextWithoutCredentialsStillReadsButDoesNotLoad(t *testing.T) {
	_, content := loadFixture(t, "routed.yaml")
	text, err := TextWithoutCredentials(content)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadYAMLBytes([]byte(text))
	if err != nil {
		t.Fatalf("the hidden text is not a scenario: %v", err)
	}
	if got := cfg.Credentials(); !slices.Equal(got, []string{redact.Placeholder}) {
		t.Errorf("%d distinct credentials left, want only the placeholder", len(got))
	}
	if _, err = LoadYAMLBytesManaged([]byte(text), "", nil); !errors.Is(err, ErrCredentialsRemoved) {
		t.Errorf("loading the hidden text to use it: err = %v, want ErrCredentialsRemoved", err)
	}
}

func TestHideCredentialKeys(t *testing.T) {
	for name, tt := range map[string]struct{ in, want string }{
		"an alias of another field": {
			"devices:\n  - name: &n secret\n    snmp_agent: {community: *n}\n",
			"devices:\n  - name: &n \"[REDACTED]\"\n    snmp_agent: {community: *n}\n",
		},
		"comments":      {"# community: secret\nname: a # secret\n", "name: a\n"},
		"a block value": {"community: |\n  secret\n", "community: \"[REDACTED]\"\n"},
		"a list":        {"community: [secret, secret]\n", "community: [\"[REDACTED]\", \"[REDACTED]\"]\n"},
		"unset":         {"community: \"\"\n", "community: \"\"\n"},
		"not a secret":  {"password_env: NIAC_SSH_A\n", "password_env: NIAC_SSH_A\n"},
		"a second document": {
			"name: a\n---\ncommunity: secret\n", "name: a\n",
		},
		"empty": {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := hideCredentialKeys(tt.in)
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	for _, text := range []string{"a: [secret", "devices:\n  - name: a\n    pasword: secret\n"} {
		if got, err := TextWithoutCredentials(text); err == nil {
			t.Errorf("TextWithoutCredentials(%q) = %q, want an error: it is not a scenario", text, got)
		}
	}
}

// An unset credential must stay unset: the placeholder would claim one exists.
func TestWithoutCredentialsLeavesUnsetFieldsAlone(t *testing.T) {
	cfg := &Config{Devices: []Device{{Name: "sw1", SNMPConfig: SNMPConfig{SysName: "sw1"}}}}

	device := cfg.WithoutCredentials().Devices[0]

	if device.SNMPConfig.Community != "" || device.SNMPConfig.SysName != "sw1" {
		t.Errorf("SNMP config = %+v, want it unchanged", device.SNMPConfig)
	}
}

// Each credential on its own: what the support bundle's redactor removed before
// this list replaced it, and the properties it did not know.
func TestEachCredentialIsHiddenCollectedAndGuarded(t *testing.T) {
	const secret = "planted-secret"
	for name, field := range map[string]string{
		"SNMP community":       "snmp_agent: {community: planted-secret}",
		"community include":    "snmp_agent: {community_includes: [{community: planted-secret, walk_file: a.walk}]}",
		"trap community":       `snmp_agent: {traps: {enabled: true, receivers: ["192.0.2.9:162"], community: planted-secret}}`,
		"SNMPv3 auth":          "snmpv3: {enabled: true, users: [{username: u, auth_protocol: sha, auth_password: planted-secret}]}",
		"SNMPv3 privacy":       "snmpv3: {enabled: true, users: [{username: u, priv_protocol: aes, priv_password: planted-secret}]}",
		"FTP password":         "ftp: {enabled: true, users: [{username: u, password: planted-secret}]}",
		"802.1X secret":        "dot1x: {shared_secret: planted-secret}",
		"RADIUS client secret": "radius: {clients: [{address: 192.0.2.2, shared_secret: planted-secret}]}",
		"RADIUS password":      "radius: {users: [{username: u, password: planted-secret}]}",
		"property and no more": "properties: {api_token: planted-secret, site: lab}",
	} {
		device := "- name: sw1\n  type: switch\n  mac: \"02:00:00:00:00:01\"\n  ips: [\"192.0.2.1\"]\n  " + field + "\n"
		for place, text := range map[string]string{
			"devices":  "devices:\n" + device,
			"segments": "segments:\n  - tag: 10\n    devices:\n" + indent(device, "      "),
		} {
			t.Run(name+" in "+place, func(t *testing.T) { assertHidden(t, text, secret) })
		}
	}
}

// assertHidden checks everything that goes through eachCredential for a
// scenario whose one credential is secret.
func assertHidden(t *testing.T, text, secret string) {
	t.Helper()
	dir := t.TempDir()
	walk := []byte(".1.3.6.1.2.1.1.5.0 = STRING: a\n")
	if err := os.WriteFile(filepath.Join(dir, "a.walk"), walk, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadYAMLBytesManaged([]byte(text), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Credentials(); !slices.Equal(got, []string{secret}) {
		t.Errorf("Credentials = %v", got)
	}
	copied, err := MarshalConfigYAML(cfg.WithoutCredentials())
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := TextWithoutCredentials(text)
	if err != nil {
		t.Fatal(err)
	}
	for form, out := range map[string]string{"copy": string(copied), "text": hidden} {
		if strings.Contains(out, secret) || !strings.Contains(out, redact.Placeholder) {
			t.Errorf("%s =\n%s", form, out)
		}
	}
	if _, err = LoadYAMLBytesManaged([]byte(hidden), dir, nil); !errors.Is(err, ErrCredentialsRemoved) {
		t.Errorf("saving the hidden text = %v, want ErrCredentialsRemoved", err)
	}
}

func indent(text, by string) string {
	return by + strings.ReplaceAll(strings.TrimSuffix(text, "\n"), "\n", "\n"+by) + "\n"
}
