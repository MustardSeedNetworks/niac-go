package daemon

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func TestPreflightNamesADHCPv6ServerThatIsOff(t *testing.T) {
	wire := fabric.PhysicalAttachmentPolicy{Interface: availableInterface(t), Mode: fabric.ModeDirect}
	request := api.SimulationRequest{Interface: wire.Interface, ConfigData: `
devices:
  - name: srv
    type: server
    mac: "02:00:00:00:09:02"
    ips: ["fd00:51:d2::2"]
    dhcpv6:
      dns_servers: ["fd00::53"]
`}
	report, err := radioTestDaemon(t, wire).PreflightSimulation(request)
	if err != nil || !report.Safe || len(report.Warnings) != 1 ||
		report.Warnings[0].Code != fabric.CodeDHCPv6ServerOff ||
		!strings.Contains(report.Warnings[0].Message, "srv") {
		t.Errorf("report %+v, %v", report, err)
	}
}
