package main

import (
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// helpSetting is an example of a setting on the web help page, as the value it
// gives the setting at path.
type helpSetting struct {
	where string
	path  string
	value any
}

// incompleteHelpSettings names the examples that NIAC refuses on their own, with
// what it says is missing: the page shows them next to the setting they need.
func incompleteHelpSettings() map[string]string {
	const community = "requires an explicit community"
	return map[string]string{
		"devices[].dhcp.pool_end":              "pool_start",
		"devices[].dhcp.scopes":                "need routed networks",
		"devices[].port_channels[].members":    "port-channel ID must be positive",
		"devices[].port_channels[].mode":       "at least one member interface",
		"devices[].snmp_agent.add_mibs":        community,
		"devices[].snmp_agent.sysdescr":        community,
		"devices[].snmp_agent.traps":           community,
		"devices[].snmp_agent.traps.receivers": community,
		"devices[].snmp_agent.walk_file":       "walk file not found",
	}
}

// TestHelpSettingsAreAccepted loads and validates every example of a setting on
// the web help page, each in a device of its own.
func TestHelpSettingsAreAccepted(t *testing.T) {
	incomplete := incompleteHelpSettings()
	seen := make(map[string]bool)
	settings := helpSettings(t)
	for _, setting := range settings {
		err := checkHelpSetting(t, setting)
		missing, known := incomplete[setting.path]
		if value, ok := setting.value.(map[string]any); ok && value["walk_file"] != nil {
			missing, known = "walk file not found", true
		}
		switch {
		case known && (err == nil || !strings.Contains(err.Error(), missing)):
			t.Errorf("%s: %s: got %v, want an error with %q", setting.where, setting.path, err, missing)
		case !known && err != nil:
			t.Errorf("%s: %s: %v", setting.where, setting.path, err)
		}
		seen[setting.path] = true
	}
	for path := range incomplete {
		if !seen[path] {
			t.Errorf("%s: no example on the page", path)
		}
	}
	if len(settings) < 80 {
		t.Errorf("only %d examples found; the page is no longer read", len(settings))
	}
}

// helpAssignment matches a setting that an example command gives as a comment.
var helpAssignment = regexp.MustCompile(`(?m)^# (devices\[\][\w.\[\]]*): (.+)$`)

func helpSettings(t *testing.T) []helpSetting {
	t.Helper()
	var settings []helpSetting
	path := ""
	for _, text := range webHelpTexts(t) {
		switch {
		case text.key == "path" && strings.HasPrefix(text.text, "devices[]"):
			path = text.text
		case text.key == "example" && path != "":
			settings = append(settings, exampleSettings(t, text, path)...)
			path = ""
		case text.key == "command":
			for _, match := range helpAssignment.FindAllStringSubmatch(text.text, -1) {
				settings = append(settings, helpSetting{text.where, match[1], parseHelpYAML(t, text.where, match[2])})
			}
		}
	}
	return settings
}

// exampleSettings reads an example that starts at the setting itself or at a
// block above it.
func exampleSettings(t *testing.T, text helpText, path string) []helpSetting {
	t.Helper()
	value := parseHelpYAML(t, text.where, text.text)
	if value == nil {
		return nil
	}
	block, ok := value.(map[string]any)
	segments := strings.Split(path, ".")
	for i, segment := range segments {
		name := strings.TrimSuffix(segment, "[]")
		if child, found := block[name]; ok && found && len(block) == 1 {
			above := append(slices.Clone(segments[:i]), name)
			return []helpSetting{{text.where, strings.Join(above, "."), child}}
		}
	}
	t.Errorf("%s: the example does not set %s", text.where, path)
	return nil
}

func parseHelpYAML(t *testing.T, where, text string) any {
	t.Helper()
	var value any
	if err := yaml.Unmarshal([]byte(text), &value); err != nil {
		t.Errorf("%s: %v", where, err)
	}
	return value
}

// checkHelpSetting does what niac validate does with a device that has the
// setting.
func checkHelpSetting(t *testing.T, setting helpSetting) error {
	t.Helper()
	segments := strings.Split(setting.path, ".")[1:]
	value := setting.value
	for _, segment := range slices.Backward(segments) {
		name, list := strings.CutSuffix(segment, "[]")
		if list {
			value = []any{value}
		}
		value = map[string]any{name: value}
	}
	device := map[string]any{
		"name": "example", "type": "router", "mac": "02:00:00:00:00:01", "ips": []string{"192.168.1.9"},
	}
	maps.Copy(device, value.(map[string]any))
	source, err := yaml.Marshal(map[string]any{"devices": []any{device}})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadYAMLBytes(source)
	if err != nil {
		return err
	}
	if problems := config.NewValidator("example.yaml").Validate(cfg); problems.HasErrors() {
		return errors.New(problems.Format())
	}
	return nil
}
