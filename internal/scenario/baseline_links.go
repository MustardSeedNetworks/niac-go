package scenario

import (
	"cmp"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/cabling"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

// baselineLinks is what a pack's own findings do to its wiring before anyone
// injects anything.
type baselineLinks struct {
	graph *cabling.Graph
	dead  map[*config.Device]map[string]bool
}

func deadLinksAtBaseline(runtime *config.Config) baselineLinks {
	graph := cabling.New(runtime)
	if len(runtime.Attachments) > 0 {
		var testers []*config.Device
		for _, device := range graph.Devices() {
			if slices.ContainsFunc(runtime.Attachments[0].At, func(port config.AttachmentPort) bool {
				return port.Device == device.Name
			}) {
				testers = append(testers, device)
			}
		}
		graph.PlugInto(testers)
	}
	for _, device := range graph.Devices() {
		var dark []string
		for _, iface := range device.Interfaces {
			if authoredDown(iface.AdminStatus) || authoredDown(iface.OperStatus) || takesCarrier(iface) {
				dark = append(dark, iface.Name)
			}
		}
		graph.SetDark(device, dark)
	}
	_, dead := graph.PortState()
	return baselineLinks{graph: graph, dead: dead}
}

func authoredDown(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), "down")
}

func takesCarrier(iface config.Interface) bool {
	return slices.ContainsFunc(iface.Faults, func(fault config.InterfaceFault) bool {
		return fault.Type == string(devicestate.FaultLinkDown) || fault.Type == string(devicestate.FaultPoELoss)
	})
}

func (l baselineLinks) silent(device *config.Device) bool { return l.graph.CutOff(device) }

func (l baselineLinks) silentDevices() []string {
	names := []string{}
	for _, device := range l.graph.Devices() {
		if l.silent(device) {
			names = append(names, device.Name)
		}
	}
	slices.Sort(names)
	return names
}

// downInterfaces is every enabled, described port that is down on a device a
// collector can still poll: both ends of a dead cable when both answer.
func (l baselineLinks) downInterfaces() []InterfaceRef {
	down := []InterfaceRef{}
	for _, device := range l.graph.Devices() {
		if l.silent(device) ||
			(!config.SNMPv2Enabled(device.SNMPConfig) && !config.SNMPv3Enabled(device.SNMPv3Config)) {
			continue
		}
		for _, iface := range device.Interfaces {
			if l.dead[device][iface.Name] && !authoredDown(iface.AdminStatus) && iface.Description != "" {
				down = append(down, InterfaceRef{Device: device.Name, Interface: iface.Name})
			}
		}
	}
	slices.SortFunc(down, func(a, b InterfaceRef) int {
		return cmp.Or(cmp.Compare(a.Device, b.Device), cmp.Compare(a.Interface, b.Interface))
	})
	return down
}
