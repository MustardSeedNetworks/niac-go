package daemon

import (
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func powershell(t *testing.T, command string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference='Stop'; "+command).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", command, err, out)
	}
	return string(out)
}

// adaptersWithIPv6 is the Router Discovery setting of each adapter as
// Get-NetIPInterface shows it.
func adaptersWithIPv6(t *testing.T) map[string]string {
	t.Helper()
	settings := map[string]string{}
	for line := range strings.Lines(powershell(t,
		`Get-NetIPInterface -AddressFamily IPv6 | ForEach-Object { "$($_.ifIndex) $($_.RouterDiscovery)" }`)) {
		index, setting, _ := strings.Cut(strings.TrimSpace(line), " ")
		number, err := strconv.Atoi(index)
		if err != nil {
			t.Fatalf("unexpected line %q", line)
		}
		adapter, err := net.InterfaceByIndex(number)
		if err != nil {
			t.Logf("adapter %d: %v", number, err)
			continue
		}
		settings[adapter.Name] = setting
	}
	return settings
}

func TestHostAcceptsRouterAdvertisementsAgreesWithWindows(t *testing.T) {
	settings := adaptersWithIPv6(t)
	if len(settings) == 0 {
		t.Skip("no adapter has IPv6")
	}
	for name, setting := range settings {
		t.Logf("%s: %s", name, setting)
		got, err := hostAcceptsRouterAdvertisements(t.Context(), name)
		if want := setting != "Disabled"; err != nil || got != want {
			t.Errorf("%s = %v, %v, want %v", name, got, err, want)
		}
	}
	if _, err := hostAcceptsRouterAdvertisements(t.Context(), "no such adapter"); err == nil {
		t.Error("an adapter that does not exist gave no error")
	}
}

// This test changes the computer's settings, so it runs on test runners only.
func TestHostAcceptsRouterAdvertisementsFollowsTheSetting(t *testing.T) {
	if os.Getenv("NIAC_TEST_ROUTER_DISCOVERY") == "" {
		t.Skip("NIAC_TEST_ROUTER_DISCOVERY is not set")
	}
	var name, before string
	for adapter, setting := range adaptersWithIPv6(t) {
		if !strings.Contains(adapter, "Loopback") {
			name, before = adapter, setting
			break
		}
	}
	if name == "" {
		t.Fatal("no adapter has IPv6")
	}
	set := func(setting string) {
		t.Helper()
		powershell(t, "Set-NetIPInterface -AddressFamily IPv6 -InterfaceAlias '"+name+"' -RouterDiscovery "+setting)
	}
	defer set(before)
	for _, tc := range []struct {
		setting string
		want    bool
	}{{"Disabled", false}, {"Enabled", true}, {"ControlledByDHCP", true}} {
		set(tc.setting)
		if shown := adaptersWithIPv6(t)[name]; shown != tc.setting {
			t.Fatalf("%s: Windows shows %q, want %q", name, shown, tc.setting)
		}
		got, err := hostAcceptsRouterAdvertisements(t.Context(), name)
		if err != nil || got != tc.want {
			t.Errorf("%s with %s = %v, %v, want %v", name, tc.setting, got, err, tc.want)
		}
	}
}
