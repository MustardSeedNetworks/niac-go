package daemon

import (
	"fmt"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// PreflightSimulation compiles a request without opening capture or changing
// runtime state. A flat scenario is checked for an approved binding, as its
// start is.
func (d *Daemon) PreflightSimulation(req api.SimulationRequest) (_ fabric.Report, err error) {
	req = d.resolveExampleRequest(d.withDefaultBinding(req))
	if hostErr := hostInterfaceRefusal(hostInterfaceNames, req.Interface, e2eDryRunSimulation(), true); hostErr != nil {
		refusal, ok := apierr.As(hostErr)
		if !ok {
			return fabric.NewReport(), hostErr
		}
		report := fabric.NewReport()
		report.Diagnostics = []fabric.Diagnostic{hostInterfaceDiagnostic(refusal)}
		return report, nil
	}
	cfg, _, err := loadValidSimulationConfig(req)
	if err != nil {
		return fabric.NewReport(), err
	}
	defer func() { err = scrubConfigSecrets(err, cfg) }()
	report, err := d.preflightScenario(req, cfg)
	if err != nil {
		return report, err
	}
	d.mu.RLock()
	radios, radioErr := d.assignRadios(req, cfg, &report.Topology, e2eDryRunSimulation())
	d.mu.RUnlock()
	if refusal, ok := apierr.As(radioErr); ok {
		diagnostic := hostInterfaceDiagnostic(refusal)
		diagnostic.Field = radiosField
		report.Diagnostics = append(report.Diagnostics, diagnostic)
		report.Safe = false
	} else if radioErr != nil {
		return fabric.NewReport(), radioErr
	} else {
		report.Warnings = append(report.Warnings, radioWarnings(radios, cfg)...)
	}
	report.Warnings = append(report.Warnings, silentServerWarnings(cfg)...)
	return report, nil
}

func (d *Daemon) preflightScenario(req api.SimulationRequest, cfg *config.Config) (fabric.Report, error) {
	if !fabric.IsRouted(cfg) {
		if err := protocols.ValidateConfiguredBehaviorTargets(cfg, nil); err != nil {
			return fabric.NewReport(), fmt.Errorf("%w: %w", api.ErrSimulationConfigInvalid, err)
		}
		return fabric.CompilePhysicalBinding(d.bindingFromRequest(req)), nil
	}
	report := fabric.Compile(cfg, d.bindingFromRequest(req))
	if report.Safe {
		if err := protocols.ValidateConfiguredBehaviorTargets(cfg, &report.Topology); err != nil {
			return fabric.NewReport(), fmt.Errorf("%w: %w", api.ErrSimulationConfigInvalid, err)
		}
		if warning := hostIPv6AutoconfRisk(&report.Topology); warning != nil {
			report.Warnings = append(report.Warnings, *warning)
		}
	}
	return report, nil
}

// AttachmentPolicies returns the approved physical bindings: those the daemon
// started with and those an administrator approved since. The clone keeps a
// caller from editing what the daemon will approve.
func (d *Daemon) AttachmentPolicies() []fabric.PhysicalAttachmentPolicy {
	d.policyMu.RLock()
	defer d.policyMu.RUnlock()
	return slices.Clone(d.cfg.AttachmentPolicies)
}

// bindingFromRequest is the binding a start asks for, marked approved when
// one of the daemon's attachment policies approves it.
func (d *Daemon) bindingFromRequest(req api.SimulationRequest) fabric.Binding {
	binding := fabric.Binding{
		Attachment: req.Attachment,
		Interface:  req.Interface,
		Mode:       req.AttachmentMode,
		AccessVLAN: req.AccessVLAN,
	}
	for _, policy := range d.AttachmentPolicies() {
		if policy.Approves(binding) {
			binding.PolicyApproved = true
			break
		}
	}
	return binding
}

// SimulationAttachments names the logical attachments a prepared configuration
// declares. A start binds one of them by name, and before this the only way to
// learn a name was to guess it and read the unknown_attachment diagnostic back.
func (d *Daemon) SimulationAttachments(
	req api.SimulationRequest,
) (api.SimulationAttachments, error) {
	if attachments, ok := packAttachments(req); ok {
		return attachments, nil
	}
	cfg, _, err := loadValidSimulationConfig(d.resolveExampleRequest(req))
	if err != nil {
		return api.SimulationAttachments{}, err
	}
	attachments := api.SimulationAttachments{
		Routed:      fabric.IsRouted(cfg),
		Attachments: make([]string, 0, len(cfg.Attachments)),
	}
	for _, attachment := range cfg.Attachments {
		attachments.Attachments = append(attachments.Attachments, attachment.Name)
	}
	return attachments, nil
}

// packAttachments answers for a shipped scenario pack from its definition.
// Generating a 300-device pack to read one name took most of a second idle and
// several beside a running scenario, and the UI asks as soon as a pack is
// picked. Every pack is routed and binds the one tester attachment its request
// names (TestPackAttachmentsMatchTheGeneratedPack holds that). A library file
// that shadows the pack's name is read the ordinary way.
func packAttachments(req api.SimulationRequest) (api.SimulationAttachments, bool) {
	name, ok := exampleReference(req)
	if !ok || resolvesOnDisk(req, name) {
		return api.SimulationAttachments{}, false
	}
	for _, pack := range scenario.Packs() {
		if pack.ID == name {
			return api.SimulationAttachments{Routed: true, Attachments: []string{pack.Request.AttachmentName}}, true
		}
	}
	return api.SimulationAttachments{}, false
}

// silentServerWarnings names the devices whose DHCPv6 settings do nothing.
func silentServerWarnings(cfg *config.Config) []fabric.Diagnostic {
	if cfg == nil {
		return nil
	}
	names := config.SilentDHCPv6Servers(cfg)
	if len(names) == 0 {
		return nil
	}
	return []fabric.Diagnostic{{
		Code: fabric.CodeDHCPv6ServerOff, Field: "dhcpv6.enabled",
		Message: "These devices have DHCPv6 settings, but their server is off: " + strings.Join(names, ", ") + ".",
		Hint:    "Set enabled: true in their dhcpv6 block, or remove the block.",
	}}
}
