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
		"CommunityInclude.Community", "FtpUser.Password", "SnmpAgent.Community", "SnmpAgent.CommunityIncludes",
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
		t.Errorf("credential fields = %v, want %v: add a new one to credentialFields", found, known)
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
