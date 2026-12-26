package daemon

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func TestPreflightSimulationDoesNotPersistInlineConfig(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	dir := t.TempDir()
	t.Setenv("NIAC_CONFIGS_DIR", dir)
	d := routedPolicyDaemon()
	req := routedRequest(2)

	report, err := d.PreflightSimulation(req)
	if err != nil {
		t.Fatalf("PreflightSimulation() error = %v", err)
	}
	if !report.Safe {
		t.Fatalf("safe = false, diagnostics = %#v", report.Diagnostics)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("preflight wrote files: entries=%v, error=%v", entries, err)
	}
}

func TestPreflightSimulationRejectsUnapprovedFlatTrunkVLAN(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	d, err := NewDaemon(Config{AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
		Interface: "eth0", Mode: fabric.ModeTrunk, AllowedVLANs: []uint16{200},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	report, err := d.PreflightSimulation(trunkSessionRequest("warehouse", 201))
	if err != nil {
		t.Fatal(err)
	}
	if report.Safe || len(report.Diagnostics) != 1 ||
		report.Diagnostics[0].Code != fabric.CodeAttachmentPolicyDenied {
		t.Fatalf("report = %#v", report)
	}
}

func TestPreflightSimulationValidatesHostInterface(t *testing.T) {
	t.Run("nonexistent", func(t *testing.T) {
		t.Setenv(e2eDryRunEnv, "")
		d := routedPolicyDaemon()
		req := routedRequest(2)
		req.Interface = "definitely-missing-niac-interface"

		report, err := d.PreflightSimulation(req)
		if err != nil {
			t.Fatalf("PreflightSimulation() error = %v", err)
		}
		if report.Safe || len(report.Diagnostics) != 1 ||
			report.Diagnostics[0].Code != fabric.CodeHostInterfaceUnavailable {
			t.Fatalf("report = %#v, want host-interface diagnostic", report)
		}
	})

	t.Run("available", func(t *testing.T) {
		t.Setenv(e2eDryRunEnv, "")
		interfaceName := availableInterface(t)
		d := routedPolicyDaemon()
		d.cfg.AttachmentPolicies[0].Interface = interfaceName
		req := routedRequest(2)
		req.Interface = interfaceName

		report, err := d.PreflightSimulation(req)
		if err != nil {
			t.Fatalf("PreflightSimulation() error = %v", err)
		}
		if !report.Safe {
			t.Fatalf("report = %#v, want safe preflight", report)
		}
	})

	t.Run("e2e dry run", func(t *testing.T) {
		t.Setenv(e2eDryRunEnv, "true")
		d := routedPolicyDaemon()
		req := routedRequest(2)
		req.Interface = "missing-e2e-interface"
		d.cfg.AttachmentPolicies[0].Interface = req.Interface

		report, err := d.PreflightSimulation(req)
		if err != nil {
			t.Fatalf("PreflightSimulation() error = %v", err)
		}
		if !report.Safe {
			t.Fatalf("report = %#v, want dry-run interface exemption", report)
		}
	})
}

// netInterfaceNames stands in for hostInterfaceNames, which needs Npcap on
// Windows.
func netInterfaceNames() ([]string, error) {
	interfaces, err := net.Interfaces()
	names := make([]string, 0, len(interfaces))
	for _, iface := range interfaces {
		names = append(names, iface.Name)
	}
	return names, err
}

func availableInterface(t *testing.T) string {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatalf("net.Interfaces() error = %v", err)
	}
	const usable = net.FlagUp | net.FlagRunning
	for _, iface := range interfaces {
		if iface.Flags&usable == usable {
			return iface.Name
		}
	}
	t.Fatal("no interface is up; every host this suite runs on has a loopback")
	return ""
}

func TestPhysicalAttachmentPolicyRequiresExactMatch(t *testing.T) {
	tests := []struct {
		name     string
		policy   fabric.PhysicalAttachmentPolicy
		request  api.SimulationRequest
		approved bool
	}{
		{
			name: "exact access policy", policy: fabric.PhysicalAttachmentPolicy{
				Interface: "eth0", Mode: fabric.ModeAccess, AccessVLAN: 200,
			},
			request: api.SimulationRequest{
				Interface: "eth0", AttachmentMode: fabric.ModeAccess, AccessVLAN: 200,
			},
			approved: true,
		},
		{
			name: "exact direct policy", policy: fabric.PhysicalAttachmentPolicy{
				Interface: "eth1", Mode: fabric.ModeDirect,
			},
			request:  api.SimulationRequest{Interface: "eth1", AttachmentMode: fabric.ModeDirect},
			approved: true,
		},
		{
			name: "wrong interface", policy: fabric.PhysicalAttachmentPolicy{
				Interface: "eth0", Mode: fabric.ModeAccess, AccessVLAN: 200,
			},
			request: api.SimulationRequest{
				Interface: "eth1", AttachmentMode: fabric.ModeAccess, AccessVLAN: 200,
			},
		},
		{
			name: "wrong mode", policy: fabric.PhysicalAttachmentPolicy{
				Interface: "eth0", Mode: fabric.ModeAccess, AccessVLAN: 200,
			},
			request: api.SimulationRequest{Interface: "eth0", AttachmentMode: fabric.ModeDirect},
		},
		{
			name: "wrong VLAN", policy: fabric.PhysicalAttachmentPolicy{
				Interface: "eth0", Mode: fabric.ModeAccess, AccessVLAN: 200,
			},
			request: api.SimulationRequest{
				Interface: "eth0", AttachmentMode: fabric.ModeAccess, AccessVLAN: 201,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := &Daemon{
				cfg: Config{AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{tt.policy}},
			}
			if got := d.bindingFromRequest(tt.request).PolicyApproved; got != tt.approved {
				t.Fatalf("PolicyApproved = %t, want %t", got, tt.approved)
			}
		})
	}
}

func TestPhysicalAttachmentPolicyApprovesAllowedTrunkVLAN(t *testing.T) {
	policy := fabric.PhysicalAttachmentPolicy{
		Interface: "eth0", Mode: fabric.ModeTrunk, AllowedVLANs: []uint16{200, 201, 299},
	}
	tests := []struct {
		name    string
		binding fabric.Binding
		want    bool
	}{
		{
			name: "allowed VLAN",
			binding: fabric.Binding{
				Interface: "eth0", Mode: fabric.ModeTrunk, AccessVLAN: 201,
			},
			want: true,
		},
		{
			name: "unapproved VLAN",
			binding: fabric.Binding{
				Interface: "eth0", Mode: fabric.ModeTrunk, AccessVLAN: 202,
			},
		},
		{
			name: "wrong interface",
			binding: fabric.Binding{
				Interface: "eth1", Mode: fabric.ModeTrunk, AccessVLAN: 201,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := policy.Approves(tt.binding); got != tt.want {
				t.Fatalf("Approves() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestStartSimulationRecompilesUnsafeRoutedRequest(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	d := routedPolicyDaemon()
	req := routedRequest(0)

	err := d.StartSimulation(req)

	if !errors.Is(err, fabric.ErrUnsafeTopology) {
		t.Fatalf("StartSimulation() error = %v, want fabric.ErrUnsafeTopology", err)
	}
	// The API renders these; a start that only carried the sentinel is what
	// made a configuration error come back as an opaque 500 (P1b-4).
	var topologyErr *fabric.UnsafeTopologyError
	if !errors.As(err, &topologyErr) {
		t.Fatalf("StartSimulation() error = %v, want it to carry the diagnostics", err)
	}
	if len(topologyErr.Diagnostics) == 0 {
		t.Fatal("StartSimulation() carried an empty diagnostic list")
	}
	for _, diagnostic := range topologyErr.Diagnostics {
		if diagnostic.Code == "" {
			t.Fatalf("diagnostic %+v has no code", diagnostic)
		}
	}
}

func TestLoadAuthorizedSimulationConfigRejectsMissingSSHPassword(t *testing.T) {
	req := api.SimulationRequest{Interface: "eth0", ConfigData: `
devices:
  - name: edge
    type: router
    mac: 02:00:00:00:00:01
    ips: [192.0.2.1]
    ssh:
      enabled: true
      username: admin
      password_env: NIAC_SSH_MISSING_PASSWORD
`}

	_, _, err := (&Daemon{maxDevices: 1}).loadAuthorizedSimulationConfig(req)

	if !errors.Is(err, config.ErrSSHPasswordUnavailable) {
		t.Fatalf("loadAuthorizedSimulationConfig() error = %v, want SSH password requirement", err)
	}
}

func TestLoadAuthorizedSimulationConfigEnforcesTheDeviceBudget(t *testing.T) {
	const budget = 10
	d := &Daemon{maxDevices: budget}

	if _, _, err := d.loadAuthorizedSimulationConfig(api.SimulationRequest{
		Interface: "eth0", ConfigData: simulationConfigWithDevices(budget),
	}); err != nil {
		t.Fatalf("a config that exactly fills the budget was refused: %v", err)
	}

	req := api.SimulationRequest{Interface: "eth0", ConfigData: simulationConfigWithDevices(budget + 1)}
	_, _, err := d.loadAuthorizedSimulationConfig(req)

	if !errors.Is(err, api.ErrSimulationDeviceLimitExceeded) {
		t.Fatalf(
			"loadAuthorizedSimulationConfig() error = %v, want ErrSimulationDeviceLimitExceeded",
			err,
		)
	}
}

func simulationConfigWithDevices(count int) string {
	var content strings.Builder
	content.WriteString("devices:\n")
	for index := range count {
		_, _ = fmt.Fprintf(
			&content,
			"  - name: device-%d\n    type: host\n    mac: 02:00:00:%02x:%02x:%02x\n    ips: [\"198.18.%d.%d\"]\n",
			index,
			index>>16,
			index>>8&0xff,
			index&0xff,
			index/254,
			index%254+1,
		)
	}
	return content.String()
}

func TestStartSimulationRejectsAttachmentWithoutRoutedNetworks(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	d := routedPolicyDaemon()
	req := api.SimulationRequest{
		Interface: "eth0", Attachment: "tester", AttachmentMode: fabric.ModeAccess,
		AccessVLAN: 200, ConfigData: `
attachments:
  - name: tester
    connect: missing-network
devices:
  - name: edge
    type: router
    mac: 02:00:00:00:00:01
    ips:
      - 192.0.2.1
`,
	}

	err := d.StartSimulation(req)

	if !errors.Is(err, fabric.ErrUnsafeTopology) {
		t.Fatalf("StartSimulation() error = %v, want fabric.ErrUnsafeTopology", err)
	}
}

func TestUnsafeReplacementLeavesRunningSimulationIntact(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	running := &Simulation{Interface: "eth0"}
	d := routedPolicyDaemon()
	d.simulation = running

	err := d.StartSimulation(routedRequest(0))

	if !errors.Is(err, fabric.ErrUnsafeTopology) {
		t.Fatalf("StartSimulation() error = %v, want fabric.ErrUnsafeTopology", err)
	}
	if d.simulation != running {
		t.Fatal("unsafe replacement stopped the running simulation")
	}
}

func TestUnsafeReplacementDoesNotPersistRejectedInlineConfig(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	dir := t.TempDir()
	t.Setenv("NIAC_CONFIGS_DIR", dir)
	path := filepath.Join(dir, "accepted.inline.yaml")
	const accepted = "accepted configuration\n"
	if err := os.WriteFile(path, []byte(accepted), 0o600); err != nil {
		t.Fatalf("seed running config: %v", err)
	}
	d := routedPolicyDaemon()
	d.simulation = &Simulation{Interface: "eth0"}

	err := d.StartSimulation(routedRequest(0))

	if !errors.Is(err, fabric.ErrUnsafeTopology) {
		t.Fatalf("StartSimulation() error = %v, want fabric.ErrUnsafeTopology", err)
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read running config: %v", readErr)
	}
	if string(got) != accepted {
		t.Fatalf("running config = %q, want %q", got, accepted)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("rejected replacement wrote files: entries=%v, error=%v", entries, err)
	}
}

func TestPreflightSimulationPreservesFlatScenarioWorkflow(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	d := &Daemon{cfg: Config{AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
		Interface: "eth0", Mode: fabric.ModeAccess, AccessVLAN: 200,
	}}}}
	req := api.SimulationRequest{
		Interface: "eth0", Attachment: "tester", AttachmentMode: fabric.ModeAccess,
		AccessVLAN: 200, ConfigData: `
devices:
  - name: legacy-router
    type: router
    mac: 02:00:00:00:00:01
    ips:
      - 10.10.200.1
`,
	}

	report, err := d.PreflightSimulation(req)
	if err != nil {
		t.Fatalf("PreflightSimulation() error = %v", err)
	}
	if !report.Safe {
		t.Fatalf("safe = false, diagnostics = %#v", report.Diagnostics)
	}
}

func TestPreflightSimulationRejectsDuplicateSegmentIdentity(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	d := &Daemon{}
	req := api.SimulationRequest{Interface: "eth0", ConfigData: `
segments:
  - tag: "10"
    devices:
      - name: duplicate
        type: switch
        mac: 02:00:00:00:00:01
        ips:
          - 192.0.2.10
  - tag: "20"
    devices:
      - name: duplicate
        type: switch
        mac: 02:00:00:00:00:01
        ips:
          - 192.0.2.10
`}

	_, err := d.PreflightSimulation(req)

	if !errors.Is(err, ErrInvalidSimulationConfig) {
		t.Fatalf("PreflightSimulation() error = %v, want ErrInvalidSimulationConfig", err)
	}
}

func routedRequest(accessVLAN uint16) api.SimulationRequest {
	return api.SimulationRequest{
		Interface:      "eth0",
		Attachment:     "tester",
		AttachmentMode: fabric.ModeAccess,
		AccessVLAN:     accessVLAN,
		ConfigData: `
networks:
  - name: lab-access
    subnet: 10.10.200.0/24
attachments:
  - name: tester
    connect: lab-access
devices:
  - name: edge
    type: router
    mac: 02:00:00:00:00:01
    interfaces:
      - name: outside
        network: lab-access
        address: 10.10.200.1/24
`,
	}
}

func routedPolicyDaemon() *Daemon {
	return &Daemon{
		sessions:       newSessionRegistry(),
		listInterfaces: netInterfaceNames,
		cfg: Config{AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
			Interface: "eth0", Mode: fabric.ModeAccess, AccessVLAN: 2,
		}}},
	}
}
