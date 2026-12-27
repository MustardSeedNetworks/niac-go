package fabric

import (
	"fmt"
	"net/netip"
	"runtime"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	minVLAN = 1
	maxVLAN = 4094
)

// Compile validates and canonicalizes a routed scenario without side effects.
func Compile(cfg *config.Config, binding Binding) Report {
	compiler := newScenarioCompiler(cfg, binding)
	compiler.compileBinding()
	return compiler.compileScenario()
}

// CompileConfig runs the configuration-derived half of Compile: everything the
// scenario file itself determines, with none of the deployment-specific
// binding checks. It is what an authoring surface with no physical attachment
// -- `niac validate`, a library upload -- can answer, and it emits exactly the
// diagnostic codes a later preflight of the same file will emit for the same
// defects.
func CompileConfig(cfg *config.Config) Report {
	compiler := newScenarioCompiler(cfg, Binding{})
	return compiler.compileScenario()
}

// IsRouted reports whether a scenario declares the routed fabric that the
// compiler models. A flat scenario carries device interfaces with no network,
// which the compiler would read as references to a network that does not
// exist, so every surface must gate its compile on this one predicate rather
// than deciding for itself.
func IsRouted(cfg *config.Config) bool {
	return cfg != nil && (len(cfg.Networks) > 0 || len(cfg.Attachments) > 0)
}

func newScenarioCompiler(cfg *config.Config, binding Binding) *scenarioCompiler {
	return &scenarioCompiler{
		cfg:                cfg,
		binding:            binding,
		networks:           make(map[string]Network),
		devices:            make(map[string]struct{}),
		addresses:          make(map[netip.Addr]string),
		dhcpLeaseAddresses: make(map[netip.Addr]string),
		// Seed the report's collections so a scenario that produces none of
		// them still marshals as [] rather than null. (D6)
		report: NewReport(),
	}
}

func (c *scenarioCompiler) compileScenario() Report {
	c.compileNetworks()
	c.compileDevices()
	c.compileAttachments()
	c.bindPoolNetwork()
	c.report.Safe = len(c.report.Diagnostics) == 0
	return c.report
}

// CompilePhysicalBinding validates a physical binding for a flat scenario.
func CompilePhysicalBinding(binding Binding) Report {
	compiler := scenarioCompiler{
		binding: binding,
		report:  NewReport(),
	}
	compiler.validateBindingMode()
	compiler.report.Topology.Binding = CompiledBinding{
		Binding: binding, WireTagged: binding.Mode == ModeTrunk,
	}
	compiler.report.Safe = len(compiler.report.Diagnostics) == 0
	return compiler.report
}

type scenarioCompiler struct {
	cfg                *config.Config
	binding            Binding
	networks           map[string]Network
	devices            map[string]struct{}
	addresses          map[netip.Addr]string
	dhcpLeaseAddresses map[netip.Addr]string
	dhcpLeaseMACs      []dhcpLeaseMAC
	dhcpRelays         []dhcpRelaySource
	report             Report
}

func (c *scenarioCompiler) compileBinding() {
	c.validateBindingMode()
	if c.cfg == nil {
		c.add(CodeUnknownAttachment, "attachment", i18n.FoundScenarioMissing, nil)
		return
	}
	if c.binding.Attachment == "" && len(c.cfg.Attachments) == 1 {
		c.binding.Attachment = c.cfg.Attachments[0].Name
	}
	for _, attachment := range c.cfg.Attachments {
		if attachment.Name != c.binding.Attachment {
			continue
		}
		// A port-scoped attachment's network is resolved from its pool, which
		// needs the networks and devices compiled first, so the binding takes
		// it in compileScenario rather than here.
		c.report.Topology.Binding = CompiledBinding{
			Binding: c.binding, Network: attachment.Network, WireTagged: c.binding.Mode == ModeTrunk,
		}
		return
	}
	c.addUnknownAttachment()
}

func (c *scenarioCompiler) addUnknownAttachment() {
	if len(c.cfg.Attachments) == 0 {
		c.add(CodeUnknownAttachment, "attachment", i18n.FoundAttachmentNone, nil)
		return
	}
	names := make([]string, len(c.cfg.Attachments))
	for i, attachment := range c.cfg.Attachments {
		names[i] = strconv.Quote(attachment.Name)
	}
	known := strings.Join(names, ", ")
	if c.binding.Attachment == "" {
		c.add(CodeUnknownAttachment, "attachment", i18n.FoundAttachmentSeveral, apierr.Values{"names": known})
		return
	}
	c.add(CodeUnknownAttachment, "attachment", i18n.FoundAttachmentUnknown,
		apierr.Values{"name": c.binding.Attachment, "names": known})
}

func (c *scenarioCompiler) validateBindingMode() {
	if c.binding.Mode == "" {
		// No policy can approve an unset mode, so a policy denial here would
		// blame the operator for a binding the caller never gave.
		c.add(CodeInvalidAttachmentMode, "mode",
			i18n.FoundAttachmentModeMissing, nil)
		return
	}
	if !c.binding.PolicyApproved {
		c.report.Diagnostics = append(c.report.Diagnostics, policyDenied(c.binding))
	}
	switch c.binding.Mode {
	case ModeDirect:
		if c.binding.AccessVLAN != 0 {
			c.add(CodeInvalidAccessVLAN, "accessVlan", i18n.FoundAccessVLANUnused, nil)
		}
	case ModeAccess:
		if c.binding.AccessVLAN < minVLAN || c.binding.AccessVLAN > maxVLAN {
			c.add(
				CodeInvalidAccessVLAN,
				"accessVlan",
				i18n.FoundAccessVLANOutOfRange,
				apierr.Values{"min": minVLAN, "max": maxVLAN},
			)
		}
	case ModeTrunk:
		if c.binding.AccessVLAN < minVLAN || c.binding.AccessVLAN > maxVLAN {
			c.add(
				CodeInvalidAccessVLAN,
				"accessVlan",
				i18n.FoundTrunkVLANOutOfRange,
				apierr.Values{"min": minVLAN, "max": maxVLAN},
			)
		}
	default:
		c.add(CodeInvalidAttachmentMode, "mode", i18n.FoundAttachmentModeUnknown, nil)
	}
}

// policyDenied names the interface and binding the operator has not approved
// and the ways to approve it: an administrator confirming it at start (the
// Simulation page, or the CLI's --approve-interface), or the root-owned policy
// file plus a daemon restart. docs/ATTACHMENTS.md covers the rest.
func policyDenied(binding Binding) Diagnostic {
	denied := Diagnostic{
		Code: CodeAttachmentPolicyDenied, Field: "interface",
		Message: "physical attachment is not approved by operator policy",
	}
	if binding.Interface == "" {
		return denied
	}
	var value string
	switch binding.Mode {
	case ModeDirect:
		value = "direct"
	case ModeAccess, ModeTrunk:
		value = fmt.Sprintf("%s:%d", binding.Mode, binding.AccessVLAN)
	default:
		return denied
	}
	denied.Message = fmt.Sprintf("interface %q is not approved for a %s binding by the attachment policy",
		binding.Interface, binding.Mode)
	denied.Hint = fmt.Sprintf("Only an administrator can approve it: start on it from the Simulation page "+
		"and confirm, or run `niac simulation start --approve-interface` with an admin token. "+
		"`%s niac attachment-policy add %s=%s` also approves it, live "+
		"(docs/ATTACHMENTS.md, \"Approving an interface\").",
		privilegePrefix(), binding.Interface, value)
	return denied
}

// privilegePrefix is how this host runs a command as root: the policy file is
// root-owned. Windows has no sudo; the command needs an elevated shell there.
func privilegePrefix() string {
	if runtime.GOOS == "windows" {
		return "(in an elevated shell)"
	}
	return "sudo"
}

func (c *scenarioCompiler) compileNetworks() {
	if c.cfg == nil {
		return
	}
	for i, source := range c.cfg.Networks {
		field := fmt.Sprintf("networks[%d]", i)
		prefix, err := parseCanonicalPrefix(source.Subnet)
		if err != nil {
			c.addProblem(CodeInvalidNetwork, field+".subnet", err)
			continue
		}
		if _, exists := c.networks[source.Name]; exists {
			c.add(CodeDuplicateNetwork, field+".name", i18n.FoundNetworkNameTwice, nil)
			continue
		}
		if source.VirtualVLAN < 0 || source.VirtualVLAN > maxVLAN {
			c.add(
				CodeInvalidVirtualVLAN,
				field+".virtual_vlan",
				i18n.FoundVirtualVLANOutOfRange, apierr.Values{"min": minVLAN, "max": maxVLAN},
			)
			continue
		}
		prefixV6, ok := c.compileSubnetV6(field, source.SubnetV6)
		if !ok {
			continue
		}
		network := Network{
			Name: source.Name, Prefix: prefix, PrefixV6: prefixV6,
			VirtualVLAN: safeconv.Uint16(source.VirtualVLAN),
		}
		c.checkOverlap(field, network)
		c.networks[source.Name] = network
		c.report.Topology.Networks = append(c.report.Topology.Networks, network)
	}
	c.validateAttachmentNetwork()
}

func (c *scenarioCompiler) compileSubnetV6(field, value string) (netip.Prefix, bool) {
	if value == "" {
		return netip.Prefix{}, true
	}
	prefix, err := parseCanonicalPrefixV6(value)
	if err != nil {
		c.addProblem(CodeInvalidNetwork, field+".subnet_v6", err)
		return netip.Prefix{}, false
	}
	return prefix, true
}

func (c *scenarioCompiler) checkOverlap(field string, candidate Network) {
	for _, network := range c.report.Topology.Networks {
		if network.Prefix.Overlaps(candidate.Prefix) {
			c.add(CodeOverlappingNetworks, field+".subnet", i18n.FoundNetworksOverlap, nil)
			return
		}
		if network.PrefixV6.IsValid() && network.PrefixV6.Overlaps(candidate.PrefixV6) {
			c.add(CodeOverlappingNetworks, field+".subnet_v6", i18n.FoundNetworksOverlap, nil)
			return
		}
	}
}

// bindPoolNetwork gives the binding the network its attachment's pool resolved
// to. The runtime derives the DHCP server and the first hop from this, so a
// port-scoped attachment that left it empty would serve a client nothing.
func (c *scenarioCompiler) bindPoolNetwork() {
	if c.binding.Attachment == "" || c.report.Topology.Binding.Network != "" {
		return
	}
	for _, attachment := range c.report.Topology.Attachments {
		if attachment.Name == c.binding.Attachment {
			c.report.Topology.Binding.Network = attachment.Network
			return
		}
	}
}

func (c *scenarioCompiler) validateAttachmentNetwork() {
	name := c.report.Topology.Binding.Network
	if name == "" {
		return
	}
	if _, exists := c.networks[name]; !exists {
		c.add(CodeUnknownNetwork, "attachment", i18n.FoundAttachmentNetworkUnknown, nil)
	}
}

func (c *scenarioCompiler) compileDevices() {
	if c.cfg == nil {
		return
	}
	interfacesByDevice := make([]map[string]Interface, len(c.cfg.Devices))
	for i := range c.cfg.Devices {
		device := &c.cfg.Devices[i]
		if _, exists := c.devices[device.Name]; exists {
			c.add(
				CodeDuplicateDevice,
				fmt.Sprintf("devices[%d].name", i),
				i18n.FoundDeviceNameNotUnique, nil,
			)
			continue
		}
		c.devices[device.Name] = struct{}{}
		interfacesByDevice[i] = c.compileInterfaces(device)
	}
	for i := range c.cfg.Devices {
		if interfacesByDevice[i] == nil {
			continue
		}
		device := &c.cfg.Devices[i]
		c.compileRoutes(device, interfacesByDevice[i])
		c.compileDHCP(device, interfacesByDevice[i])
		c.checkDHCPv6(device, interfacesByDevice[i])
	}
	c.compileRelayedDHCP(interfacesByDevice)
}

func (c *scenarioCompiler) add(code DiagnosticCode, field string, finding i18n.Finding, values apierr.Values) {
	c.addProblem(code, field, finding.Err(nil, values))
}

func (c *scenarioCompiler) addProblem(code DiagnosticCode, field string, err error) {
	c.report.Diagnostics = append(c.report.Diagnostics, newDiagnostic(code, field, err))
}

// newDiagnostic is what err says about field, with its text when err was made of a
// finding.
func newDiagnostic(code DiagnosticCode, field string, err error) Diagnostic {
	diagnostic := Diagnostic{Code: code, Field: field, Message: err.Error()}
	if finding, ok := i18n.FindingOf(err, field); ok {
		diagnostic.Text = finding.Text.Wire()
	}
	return diagnostic
}

func parseCanonicalPrefix(value string) (netip.Prefix, error) {
	prefix, err := netip.ParsePrefix(value)
	if err != nil || !prefix.Addr().Is4() {
		return netip.Prefix{}, i18n.FoundPrefixNotIPv4.Err(nil, nil)
	}
	if prefix != prefix.Masked() {
		return netip.Prefix{}, i18n.FoundPrefixNotNetworkAddress.Err(nil, nil)
	}
	return prefix, nil
}

// parseCanonicalPrefixV6 accepts the prefixes a fabric network can number
// interfaces from: global or unique-local unicast, written at its network
// address, with room for at least one interface.
func parseCanonicalPrefixV6(value string) (netip.Prefix, error) {
	prefix, err := netip.ParsePrefix(value)
	if err != nil || !prefix.Addr().Is6() || prefix.Addr().Is4In6() {
		return netip.Prefix{}, i18n.FoundPrefixNotIPv6.Err(nil, nil)
	}
	if prefix != prefix.Masked() {
		return netip.Prefix{}, i18n.FoundPrefixNotNetworkAddress.Err(nil, nil)
	}
	if prefix.IsSingleIP() {
		return netip.Prefix{}, i18n.FoundPrefixSingleAddress.Err(nil, nil)
	}
	if !prefix.Addr().IsGlobalUnicast() {
		return netip.Prefix{}, i18n.FoundPrefixNotUnicast.Err(nil, nil)
	}
	return prefix, nil
}
