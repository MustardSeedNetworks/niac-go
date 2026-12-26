// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
	"github.com/MustardSeedNetworks/niac-go/internal/signon"
)

type fakeRadio struct {
	signon.Radio

	host   string
	taken  bool
	closed *[]string
	// onAir ends when the radio is closed. One without it is lost already.
	onAir chan struct{}
}

func (f fakeRadio) Kept(context.Context) error {
	if f.taken {
		return hostradio.ErrTakenOver
	}
	return nil
}

func (f fakeRadio) ended() error {
	if f.onAir != nil {
		<-f.onAir
	}
	return net.ErrClosed
}

func (f fakeRadio) Receive() (hostradio.Frame, error) { return hostradio.Frame{}, f.ended() }

func (f fakeRadio) ReceiveTraffic([]byte) (int, error) { return 0, f.ended() }

func (f fakeRadio) SendOnce([]byte) error { return nil }

func (f fakeRadio) Disturbed() error { return f.ended() }

func (f fakeRadio) Close() error {
	*f.closed = append(*f.closed, f.host)
	if f.onAir != nil {
		close(f.onAir)
	}
	return nil
}

func radioTestConfig() *config.Config {
	radio := func(name, bssid, band string, channel int) config.WiFiRadio {
		return config.WiFiRadio{
			Interface: name, SSID: "ward", BSSID: bssid, Band: band, Channel: channel, TxPowerDBM: 17,
		}
	}
	return &config.Config{Devices: []config.Device{
		{Name: "ap-1", WiFiConfig: &config.WiFiConfig{Radios: []config.WiFiRadio{
			radio("Dot11Radio0", "00:0c:ce:88:23:c7", "2.4GHz", 6),
			radio("Dot11Radio1", "00:0c:ce:88:23:c8", "5GHz", 33),
			radio("Dot11Radio2", "00:0c:ce:88:23:c9", "6GHz", 5),
			radio("Dot11Radio4", "00:0c:ce:88:23:cb", "6GHz", 6),
			radio("Dot11Radio3", "00:0c:ce:88:23:ca", "5GHz", 100),
		}}},
		{Name: "switch"},
	}}
}

func radioTestDaemon(t *testing.T, more ...fabric.PhysicalAttachmentPolicy) *Daemon {
	t.Helper()
	daemon, err := NewDaemon(Config{
		StoragePath: "disabled",
		AttachmentPolicies: append(more, []fabric.PhysicalAttachmentPolicy{
			{Interface: "wlan0", Mode: fabric.ModeDirect},
			{Interface: "wlan1", Mode: fabric.ModeDirect},
			{Interface: "wlan2", Mode: fabric.ModeAccess, AccessVLAN: 5},
		}...),
	})
	if err != nil {
		t.Fatal(err)
	}
	daemon.checkRadio = func(context.Context, string) error { return nil }
	daemon.listInterfaces = netInterfaceNames
	return daemon
}

func TestAssignRadios(t *testing.T) {
	first := api.RadioBinding{Device: "ap-1", Interface: "Dot11Radio0", HostInterface: "wlan0"}
	on := func(host string) api.RadioBinding {
		return api.RadioBinding{Device: "ap-1", Interface: "Dot11Radio0", HostInterface: host}
	}
	for name, test := range map[string]struct {
		radios []api.RadioBinding
		check  error
		code   apierr.Code
		text   string
		bssid  string
		mhz    uint32
	}{
		"free and approved": {radios: []api.RadioBinding{first}, bssid: "00:0c:ce:88:23:c7", mhz: 2437},
		"unknown device": {
			radios: []api.RadioBinding{{Device: "ap-9", Interface: "Dot11Radio0", HostInterface: "wlan0"}},
			code:   apierr.InvalidInput, text: "no radio Dot11Radio0 on a device ap-9",
		},
		"device without Wi-Fi": {
			radios: []api.RadioBinding{{Device: "switch", Interface: "Dot11Radio0", HostInterface: "wlan0"}},
			code:   apierr.InvalidInput, text: "on a device switch",
		},
		"6 GHz": {
			radios: []api.RadioBinding{{Device: "ap-1", Interface: "Dot11Radio2", HostInterface: "wlan0"}},
			bssid:  "00:0c:ce:88:23:c9", mhz: 5975,
		},
		"between two 6 GHz channels": {
			radios: []api.RadioBinding{{Device: "ap-1", Interface: "Dot11Radio4", HostInterface: "wlan0"}},
			code:   apierr.InvalidInput, text: "Channel 6 does not exist in the 6GHz band",
		},
		"a channel shared with radar": {
			radios: []api.RadioBinding{{Device: "ap-1", Interface: "Dot11Radio3", HostInterface: "wlan0"}},
			code:   apierr.InvalidInput, text: "radar",
		},
		"one radio twice": {
			radios: []api.RadioBinding{first, on("wlan1")}, code: apierr.InvalidInput, text: "assigned twice",
		},
		"one adapter twice": {
			radios: []api.RadioBinding{first, {Device: "ap-1", Interface: "Dot11Radio1", HostInterface: "wlan0"}},
			code:   apierr.InvalidInput, text: "more than one use",
		},
		"the scenario's own interface": {
			radios: []api.RadioBinding{on("eth0")}, code: apierr.InvalidInput, text: "more than one use",
		},
		"not approved": {
			radios: []api.RadioBinding{on("wlan9")}, code: apierr.InterfaceNotApproved, text: "wlan9",
		},
		"approved for a VLAN only": {
			radios: []api.RadioBinding{on("wlan2")}, code: apierr.InterfaceNotApproved, text: "wlan2",
		},
		"held by a running scenario": {
			radios: []api.RadioBinding{on("wlan1")}, code: apierr.SessionConflict, text: `scenario "clinic"`,
		},
		"in use by the host": {
			radios: []api.RadioBinding{first}, check: hostradio.ErrInUse, code: apierr.Conflict, text: "in use",
		},
		"not Wi-Fi": {
			radios: []api.RadioBinding{first}, check: hostradio.ErrNotWireless,
			code: apierr.InterfaceNotFound, text: "not a Wi-Fi interface",
		},
		"not Linux": {
			radios: []api.RadioBinding{first}, check: hostradio.ErrUnsupported,
			code: apierr.Precondition, text: "Linux",
		},
		"switched off": {
			radios: []api.RadioBinding{first}, check: hostradio.ErrSwitchedOff,
			code: apierr.Precondition, text: "switched off",
		},
		"signs clients on by itself": {
			radios: []api.RadioBinding{first}, check: hostradio.ErrOwnSignOn,
			code: apierr.Precondition, text: "by itself",
		},
		"no rights": {
			radios: []api.RadioBinding{first}, check: os.ErrPermission, code: apierr.PermissionDenied, text: "wlan0",
		},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := radioTestDaemon(t)
			daemon.checkRadio = func(context.Context, string) error { return test.check }
			daemon.sessions.add("clinic", &Simulation{Request: api.SimulationRequest{
				Radios: []api.RadioBinding{{Device: "x", Interface: "y", HostInterface: "wlan1"}},
			}})
			assigned, err := daemon.assignRadios(
				api.SimulationRequest{Interface: "eth0", Radios: test.radios}, radioTestConfig(), nil, false,
			)
			if test.code == "" {
				if err != nil || len(assigned) != 1 {
					t.Fatalf("assigned %v, %v", assigned, err)
				}
				if ap := assigned[0].ap; ap.SSID != "ward" || ap.FrequencyMHz != test.mhz || ap.TxPowerDBM != 17 ||
					ap.BSSID.String() != test.bssid || ap.Host != "wlan0" {
					t.Errorf("access point = %+v", ap)
				}
				return
			}
			refusal, ok := apierr.As(err)
			if !ok || refusal.Code != test.code || !strings.Contains(refusal.Message, test.text) || refusal.Hint == "" {
				t.Errorf("error = %#v, want %s with %q and a hint", err, test.code, test.text)
			}
		})
	}
}

func TestNobodyIsWarnedOfJoiningOn6GHz(t *testing.T) {
	on := func(band dot11.Band, ssid string) assignedRadio {
		return assignedRadio{beacon: dot11.Beacon{Band: band}, ap: hostradio.AccessPoint{SSID: ssid}}
	}
	six, five := on(dot11.Band6GHz, "ward-6"), on(dot11.Band5GHz, "ward-5")
	if warnings := radioWarnings([]assignedRadio{six}, radioTestConfig()); len(warnings) != 0 {
		t.Errorf("6 GHz alone: %+v", warnings)
	}
	assigned := []assignedRadio{six, five}
	warnings := radioWarnings(assigned, radioTestConfig())
	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, `"ward-5"`) ||
		strings.Contains(warnings[0].Message, "ward-6") {
		t.Errorf("beside 5 GHz: %+v", warnings)
	}
	if assigned[0].ap.SSID != "ward-6" {
		t.Error("the radios to start changed")
	}
}

// Preflight says that anyone can join before anything is on the air.
func TestPreflightWarnsAboutAnOpenNetwork(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "")
	wire := fabric.PhysicalAttachmentPolicy{Interface: availableInterface(t), Mode: fabric.ModeDirect}
	request := api.SimulationRequest{Interface: wire.Interface, ConfigData: `
devices:
  - name: ap-1
    type: ap
    mac: "02:00:00:00:01:01"
    ips: ["192.0.2.10"]
    interfaces:
      - name: Dot11Radio0
        type: ieee80211
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: ward
          bssid: "00:0c:ce:88:23:c7"
          band: 2.4GHz
          channel: 6
          tx_power_dbm: 17
`}
	for want, radios := range map[int][]api.RadioBinding{
		0: nil, 1: {{Device: "ap-1", Interface: "Dot11Radio0", HostInterface: "wlan0"}},
	} {
		request.Radios = radios
		report, err := radioTestDaemon(t, wire).PreflightSimulation(request)
		if err != nil || !report.Safe || len(report.Warnings) != want {
			t.Fatalf("with %d radios: %+v, %v", len(radios), report, err)
		}
		if want == 1 && (report.Warnings[0].Code != fabric.CodeOpenNetwork ||
			!strings.Contains(report.Warnings[0].Message, `"ward"`)) {
			t.Errorf("warning = %+v", report.Warnings[0])
		}
	}

	request.ConfigData += "    map_to_ip: 203.0.113.9\n"
	request.Radios = []api.RadioBinding{{Device: "ap-1", Interface: "Dot11Radio0", HostInterface: "wlan0"}}
	report, err := radioTestDaemon(t, wire).PreflightSimulation(request)
	if err != nil || !report.Safe || len(report.Warnings) != 2 ||
		report.Warnings[1].Code != fabric.CodeWiredOnlyServices ||
		!strings.Contains(report.Warnings[1].Message, "ap-1 (map_to_ip)") {
		t.Errorf("with a device that passes packets on: %+v, %v", report, err)
	}
}

// A wired start may not take an adapter that carries an access point.
func TestRadioAdapterIsClosedToOtherSessions(t *testing.T) {
	registry := newSessionRegistry()
	registry.add("clinic", &Simulation{Request: api.SimulationRequest{
		Radios: []api.RadioBinding{{HostInterface: "wlan1"}},
	}})
	if err := registry.validateBinding(
		"other",
		fabric.Binding{Interface: "wlan1", Mode: fabric.ModeDirect},
	); err == nil {
		t.Error("another scenario was let onto the adapter")
	}
	if err := registry.validateBinding(
		"other",
		fabric.Binding{Interface: "eth0", Mode: fabric.ModeDirect},
	); err != nil {
		t.Errorf("a free interface was refused: %v", err)
	}
}

// noModel is a simulation that carries nothing.
type noModel struct{ signon.Model }

func (noModel) RadioOnAir(string, string, func([]byte) error) {}
func (noModel) RadioOffAir(string, string)                    {}

// Clients of a radio on another network would get no answer from anything.
func TestARadioOnAnotherNetworkIsRefused(t *testing.T) {
	scenario := func(network string) *config.Config {
		cfg, err := config.LoadYAMLBytes([]byte(`
networks:
  - {name: ward, subnet: 192.0.2.0/24}
  - {name: staff, subnet: 198.51.100.0/24}
attachments:
  - {name: tester, connect: ward}
devices:
  - name: ap-1
    type: ap
    mac: "02:00:00:00:00:01"
    interfaces:
      - {name: Gi0, network: ` + network + `}
      - {name: Dot11Radio0, type: ieee80211}
    wifi:
      radios:
        - {interface: Dot11Radio0, ssid: ward, bssid: "00:0c:ce:88:23:c7", band: 2.4GHz, channel: 6, tx_power_dbm: 17}
`))
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	flat := func(vlan int) *config.Config {
		cfg := radioTestConfig()
		cfg.Devices[1].VLAN = vlan
		return cfg
	}
	req := api.SimulationRequest{
		Interface: "eth0", Attachment: "tester", AttachmentMode: fabric.ModeDirect,
		Radios: []api.RadioBinding{{Device: "ap-1", Interface: "Dot11Radio0", HostInterface: "wlan0"}},
	}
	for name, test := range map[string]struct {
		cfg    *config.Config
		refuse string
	}{
		"the attached network":     {scenario("ward, address: 192.0.2.3/24"), ""},
		"another network":          {scenario("staff, address: 198.51.100.3/24"), "network ward"},
		"a flat scenario":          {flat(0), ""},
		"a flat scenario of VLANs": {flat(7), "by VLAN"},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := radioTestDaemon(t, fabric.PhysicalAttachmentPolicy{Interface: "eth0", Mode: fabric.ModeDirect})
			compiled, err := daemon.compileSimulationFabric(test.cfg, req)
			if err != nil {
				t.Fatal(err)
			}
			_, err = daemon.assignRadios(req, test.cfg, compiled.topology, false)
			if refused := err != nil; refused != (test.refuse != "") ||
				refused && !strings.Contains(err.Error(), test.refuse) {
				t.Errorf("err = %v, want %q", err, test.refuse)
			}
		})
	}
}

func TestStartRadiosIsAllOrNothing(t *testing.T) {
	daemon := radioTestDaemon(t)
	var closed []string
	daemon.startRadio = func(_ context.Context, ap hostradio.AccessPoint, _ hostradio.Ledger) (signon.Radio, error) {
		if ap.Host == "wlan2" {
			return nil, hostradio.ErrChannelRefused
		}
		return fakeRadio{host: ap.Host, taken: ap.SSID == "taken", closed: &closed, onAir: make(chan struct{})}, nil
	}
	aps := []assignedRadio{
		{ap: hostradio.AccessPoint{Host: "wlan0"}},
		{ap: hostradio.AccessPoint{Host: "wlan1"}},
		{ap: hostradio.AccessPoint{Host: "wlan2"}},
	}
	start := func(aps []assignedRadio) (onAir, error) { return daemon.startRadios(aps, radioTestConfig(), noModel{}) }

	started, err := start(aps)
	if refusal, ok := apierr.As(err); started.radios != nil || !ok || !strings.Contains(refusal.Hint, "iw reg get") {
		t.Fatalf("started %v with %v, want a refusal that names the country", started, err)
	}
	if want := []string{"wlan1", "wlan0"}; !slices.Equal(closed, want) {
		t.Errorf("given back %q, want %q", closed, want)
	}

	closed = nil
	aps[1].ap.SSID = "taken"
	if started, err = start(aps[:2]); started.radios != nil || err == nil || len(closed) != 2 {
		t.Fatalf("started %v with %v and gave back %q, want a refusal and both back", started, err, closed)
	}

	closed, aps[1].ap.SSID = nil, "ward"
	started, err = start(aps[:2])
	if err != nil {
		t.Fatal(err)
	}
	if len(started.warnings) != 1 || !strings.Contains(started.warnings[0].Message, "no password") {
		t.Errorf("warnings = %+v, want one about the open network", started.warnings)
	}
	simulationResources{radios: started}.stop()
	if len(closed) != 2 {
		t.Errorf("a stop gave back %q, want both", closed)
	}
}

// No client on the air may take an address the scenario uses itself.
func TestScenarioAddresses(t *testing.T) {
	cfg := radioTestConfig()
	cfg.Devices[1].MACAddress = net.HardwareAddr{0x02, 0, 0, 0, 0, 0xAB}
	cfg.Devices[0].WiFiConfig.Radios[0].Clients = []config.WiFiClient{{MAC: "02:C0:17:A4:03:6B"}}
	taken := scenarioAddresses(cfg)
	for _, want := range []string{"02:00:00:00:00:ab", "00:0c:ce:88:23:c7", "02:c0:17:a4:03:6b"} {
		if !taken[want] {
			t.Errorf("%s is missing from %v", want, taken)
		}
	}
}

func TestRadioLedger(t *testing.T) {
	first, second := hostradio.Link{Name: "wlan0", Index: 3}, hostradio.Link{Name: "wlan1", Index: 4}
	directory := filepath.Join(t.TempDir(), "state")
	ledger := radioLedger{directory: directory}
	for _, link := range []hostradio.Link{first, second, first} {
		if err := ledger.Lowered(link); err != nil {
			t.Fatal(err)
		}
	}
	// Read anew, as the start after a crash does.
	links, err := radioLedger{directory: directory}.links()
	if err != nil || !slices.Equal(links, []hostradio.Link{first, second}) {
		t.Fatalf("links = %v, %v", links, err)
	}
	if err = errors.Join(ledger.Raised(first), ledger.Raised(second), ledger.Raised(second)); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(directory, radioLedgerName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file outlived the last link: %v", err)
	}

	for name, content := range map[string]string{
		"from before a reboot": `{"boot":"another","links":[{"name":"wlan0","index":3}]}`,
		"damaged":              `{"boot":`,
	} {
		if err = os.WriteFile(filepath.Join(directory, radioLedgerName), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if links, err = ledger.links(); err != nil || len(links) != 0 {
			t.Errorf("%s: links = %v, %v, want none", name, links, err)
		}
	}
}
