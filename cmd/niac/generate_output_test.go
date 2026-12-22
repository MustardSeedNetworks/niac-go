package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// answerGenerator runs the generator's prompts over the operator's answers.
func answerGenerator(t *testing.T, answers ...string) *generatedConfig {
	t.Helper()
	reader := bufio.NewReader(strings.NewReader(strings.Join(answers, "\n") + "\n"))
	cfg, err := collectNetworkInfo(reader)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.scenario.Devices, err = collectDevices(reader, cfg); err != nil {
		t.Fatal(err)
	}
	if left, _ := reader.ReadString(0); left != "" {
		t.Fatalf("the generator left answers unread: %q", left)
	}
	return cfg
}

// TestGeneratedConfigurationLoads answers every prompt for every device type
// and gives the file to the strict loader and the validator. The generator
// used to spell its keys in camelCase, which the loader refuses (#3424).
func TestGeneratedConfigurationLoads(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "device.walk", ".1.3.6.1.2.1.1.1.0 = STRING: lab\n")

	discoveryAndSNMP := []string{"y", "y", "y", "private", "device.walk"}
	services, applications := []string{"y", "y"}, []string{"y", "y"}
	extra := map[string][]string{
		"router":      services,
		"server":      append(append([]string{}, services...), applications...),
		"workstation": applications,
	}

	answers := []string{`the "lab"`, "", "walks", "6"}
	for _, option := range deviceTypeOptions() {
		// Type, then the default name, address and MAC.
		answers = append(answers, option.key, "", "", "")
		answers = append(answers, discoveryAndSNMP...)
		answers = append(answers, extra[option.label]...)
	}
	if err := os.Mkdir(filepath.Join(dir, "walks"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "device.walk"), filepath.Join(dir, "walks", "device.walk")); err != nil {
		t.Fatal(err)
	}

	generated := answerGenerator(t, answers...)
	path := filepath.Join(dir, "network.yaml")
	if err := writeConfiguration(path, generated); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("the generated file does not load: %v", err)
	}
	if result := fabric.Validate(cfg, path); result.HasErrors() {
		t.Errorf("the generated file is not valid: %v", result.Errors)
	}
	for i, option := range deviceTypeOptions() {
		device := cfg.Devices[i]
		if device.Type != option.label {
			t.Errorf("device %d type = %q, want %q", i, device.Type, option.label)
		}
		if device.LLDPConfig == nil || device.CDPConfig == nil || device.SNMPConfig.Community != "private" ||
			!strings.HasSuffix(device.SNMPConfig.WalkFile, "device.walk") {
			t.Errorf("%s lost a protocol: %+v", device.Name, device)
		}
		offered := extra[option.label]
		if got, want := countEnabledProtocols(&generated.scenario.Devices[i]), 3+len(offered); got != want {
			t.Errorf("%s has %d protocols, want %d", device.Name, got, want)
		}
	}
	if router := cfg.Devices[0]; router.DHCPConfig == nil || router.DNSConfig == nil {
		t.Errorf("router services = %+v, %+v", router.DHCPConfig, router.DNSConfig)
	}
	if server := cfg.Devices[3]; server.HTTPConfig == nil || server.FTPConfig == nil ||
		!server.FTPConfig.AllowAnonymous {
		t.Errorf("server applications = %+v, %+v", server.HTTPConfig, server.FTPConfig)
	}
}

func TestGeneratedConfigurationWithoutProtocols(t *testing.T) {
	generated := answerGenerator(t, "", "", "", "1", "2", "", "", "", "n", "n", "n")
	document, err := generateYAML(generated)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadYAMLBytes(document)
	if err != nil {
		t.Fatalf("the generated file does not load: %v\n%s", err, document)
	}
	if count := countEnabledProtocols(&generated.scenario.Devices[0]); count != 0 || cfg.Devices[0].LLDPConfig != nil {
		t.Errorf("declined protocols are enabled:\n%s", document)
	}
	if !strings.HasPrefix(string(document), "# NIAC Configuration File\n# Network: simulation-network\n") {
		t.Errorf("header = %.80s", document)
	}

	printSummary("network.yaml", generated)
}
