package daemon

import (
	"fmt"
	"slices"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/approvehelper"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// D-NIAC-79: an administrator manages the approvals in Settings: removes one,
// or changes one to another mode, with no terminal and no restart. The caller
// has already established that the request is an administrator's. Both edit
// the same root-owned file an approval writes, the same way (ADR 0011).

// RemoveAttachment withdraws one approval and applies the change at once. A
// scenario already running on the interface keeps running; approval is
// checked when a scenario starts.
func (d *Daemon) RemoveAttachment(request api.AttachmentPolicy) error {
	policy, err := wirePolicy(request, "")
	if err != nil {
		return err
	}
	d.policyMu.Lock()
	defer d.policyMu.Unlock()
	if err = d.editable(policy); err != nil {
		return err
	}
	edit := approvehelper.Request{Verb: approvehelper.VerbRemove, Policy: policy}
	if err = d.writePolicyFile(edit, nil); err != nil {
		return err
	}
	d.cfg.AttachmentPolicies = applied(d.cfg.AttachmentPolicies, edit)
	return nil
}

// ChangeAttachment swaps one approval for another on the same interface and
// returns the approvals that went, as policy-file entries, from first. The
// result joins the interface's other approvals the way
// attachpolicy.Transition decides, so a change to direct takes the
// interface's tagged approvals with it.
func (d *Daemon) ChangeAttachment(request api.AttachmentChange) ([]string, error) {
	from, err := wirePolicy(request.From, "from.")
	if err != nil {
		return nil, err
	}
	to, err := wirePolicy(request.To, "to.")
	if err != nil {
		return nil, err
	}
	if from.Interface != to.Interface {
		return nil, apierr.Invalid("to.interface", "A change keeps the interface it changes.",
			"Approve the other interface on its own, then remove this approval if it is no longer needed.")
	}
	if attachpolicy.Format(from) == attachpolicy.Format(to) {
		return nil, apierr.Invalid("to", "The change keeps the approval as it is.",
			"Choose a different mode or VLAN for "+to.Interface+".")
	}
	names, err := d.listInterfaces()
	if err != nil {
		return nil, fmt.Errorf("list host interfaces: %w", err)
	}
	if !slices.Contains(names, to.Interface) {
		return nil, interfaceNotFound(to.Interface, names, nil)
	}

	d.policyMu.Lock()
	defer d.policyMu.Unlock()
	if err = d.editable(from); err != nil {
		return nil, err
	}
	rest := slices.DeleteFunc(slices.Clone(d.cfg.AttachmentPolicies), func(held attachpolicy.Policy) bool {
		return attachpolicy.Format(held) == attachpolicy.Format(from)
	})
	replaced := []string{attachpolicy.Format(from)}
	for _, old := range attachpolicy.Transition(rest, to).Replaced {
		if d.fromFlag(old) {
			return nil, flagHeld(to.Interface, attachpolicy.Format(old))
		}
		replaced = append(replaced, attachpolicy.Format(old))
	}
	edit := approvehelper.Request{Verb: approvehelper.VerbChange, Policy: from, To: to}
	if err = d.writePolicyFile(edit, names); err != nil {
		return nil, err
	}
	d.cfg.AttachmentPolicies = applied(d.cfg.AttachmentPolicies, edit)
	return replaced, nil
}

// editable refuses an edit to an approval the file does not hold: one from an
// --attachment-policy flag, or one the daemon does not hold at all.
func (d *Daemon) editable(policy attachpolicy.Policy) error {
	if d.fromFlag(policy) {
		return flagHeld(policy.Interface, attachpolicy.Format(policy))
	}
	if !slices.ContainsFunc(d.cfg.AttachmentPolicies, func(held attachpolicy.Policy) bool {
		return attachpolicy.Format(held) == attachpolicy.Format(policy)
	}) {
		return notApproved(policy)
	}
	return nil
}

// wirePolicy reads one policy from a request, naming fields under prefix.
func wirePolicy(request api.AttachmentPolicy, prefix string) (attachpolicy.Policy, error) {
	policy := fabric.PhysicalAttachmentPolicy{
		Interface: request.Interface, Mode: fabric.AttachmentMode(request.Mode),
		AccessVLAN: request.AccessVLAN, AllowedVLANs: request.AllowedVLANs,
	}
	parsed, err := attachpolicy.Parse(attachpolicy.Format(policy))
	if err != nil {
		return attachpolicy.Policy{}, apierr.Invalid(prefix+"mode", "The attachment policy is not valid.",
			"Use direct, access with one VLAN from 1 to 4094, or trunk with VLANs in ascending order.")
	}
	return parsed, nil
}

// AttachmentPolicyFlags are the approvals from --attachment-policy flags.
func (d *Daemon) AttachmentPolicyFlags() []fabric.PhysicalAttachmentPolicy {
	return slices.Clone(d.cfg.AttachmentPolicyFlags)
}
