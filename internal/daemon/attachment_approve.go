package daemon

import (
	"errors"
	"fmt"
	"runtime"
	"slices"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// ApproveAttachment records an administrator's approval of one physical
// binding in the policy file and applies it at once, so the start it was
// asked for needs no daemon restart. The caller has already established that
// the request is an administrator's; this is the rest of the decision.
//
// The interface must be one this host has, which also keeps the name from
// being anything but an interface. The file is written by a daemon whose
// files that file trusts, or, for the Linux service account, by the root
// helper behind niac-attachment-approve.socket (ADR 0011). A daemon with
// neither (a foreground run as a user, a container) would write an approval
// it ignores on restart, so it refuses and names the root command instead.
func (d *Daemon) ApproveAttachment(request api.AttachmentApproval) ([]string, error) {
	policy := fabric.PhysicalAttachmentPolicy{
		Interface: request.Interface, Mode: fabric.AttachmentMode(request.Mode),
		AccessVLAN: request.AccessVLAN, AllowedVLANs: request.AllowedVLANs,
	}
	switch policy.Mode {
	case fabric.ModeDirect, fabric.ModeAccess, fabric.ModeTrunk:
	default:
		return nil, apierr.Invalid("mode", "The attachment mode is not valid.", "Use direct, access, or trunk.")
	}
	names, err := d.listInterfaces()
	if err != nil {
		return nil, fmt.Errorf("list host interfaces: %w", err)
	}
	if !slices.Contains(names, policy.Interface) {
		return nil, interfaceNotFound(policy.Interface, names, nil)
	}
	entry := attachpolicy.Format(policy)
	if _, parseErr := attachpolicy.Parse(entry); parseErr != nil {
		return nil, apierr.Invalid("mode", "The attachment mode or its VLANs are not valid.",
			"Use direct, access with one VLAN from 1 to 4094, or trunk with VLANs in ascending order.")
	}

	d.policyMu.Lock()
	defer d.policyMu.Unlock()
	if request.Replace {
		return d.replaceApproval(policy, names)
	}
	merged := attachpolicy.Merge(d.cfg.AttachmentPolicies, []attachpolicy.Policy{policy})
	if err = attachpolicy.Validate(merged); err != nil {
		return nil, apierr.Wrap(err, apierr.Conflict,
			fmt.Sprintf("Interface %s is already approved in a way %s contradicts.", policy.Interface, entry),
			"Pick the mode the interface is already approved for, or replace that approval with "+
				"`"+replaceCommand(entry)+"`; the daemon applies it without a restart.").WithField("mode")
	}
	if len(merged) == len(d.cfg.AttachmentPolicies) {
		return nil, nil
	}
	if err = d.writePolicyFile(attachpolicy.Request{Verb: ifpolicy.VerbAdd, Entry: policy}, names); err != nil {
		return nil, err
	}
	d.cfg.AttachmentPolicies = merged
	return nil, nil
}

// replaceApproval switches an interface to policy the way
// attachpolicy.Transition decides and returns the entries it replaced. Only
// the policy file's entries can be replaced: one from an --attachment-policy
// flag is the operator's command line.
func (d *Daemon) replaceApproval(policy attachpolicy.Policy, names []string) ([]string, error) {
	approval := attachpolicy.Transition(d.cfg.AttachmentPolicies, policy)
	replaced := make([]string, len(approval.Replaced))
	for i, old := range approval.Replaced {
		replaced[i] = attachpolicy.Format(old)
		if d.fromFlag(old) {
			return nil, flagHeld(policy.Interface, replaced[i])
		}
	}
	if len(approval.Replaced) == 0 &&
		slices.ContainsFunc(d.cfg.AttachmentPolicies, func(held attachpolicy.Policy) bool {
			return attachpolicy.Format(held) == attachpolicy.Format(approval.Result)
		}) {
		return nil, nil
	}
	request := attachpolicy.Request{Verb: ifpolicy.VerbReplace, Entry: policy}
	if err := d.writePolicyFile(request, names); err != nil {
		return nil, err
	}
	d.cfg.AttachmentPolicies = applied(d.cfg.AttachmentPolicies, request)
	return replaced, nil
}

// writePolicyFile applies request to the policy file: itself where the file is
// one it may write, through the root helper behind
// niac-attachment-approve.socket for the Linux service account (ADR 0011),
// and otherwise not at all, naming the root command. Every way it can fail is
// an answer the administrator can act on. The caller holds policyMu.
func (d *Daemon) writePolicyFile(request attachpolicy.Request, names []string) error {
	path := d.cfg.AttachmentPolicyFile
	if path != "" && ifpolicy.CanWrite(d.cfg.AttachmentPolicyTrust) {
		err := editPolicyFile(attachpolicy.File(path, d.cfg.AttachmentPolicyTrust), request)
		switch {
		case errors.Is(err, ifpolicy.ErrUntrusted):
			return untrustedPolicyFile(path, err)
		case errors.Is(err, ifpolicy.ErrAbsent):
			return notApproved(request.Entry)
		case errors.Is(err, ifpolicy.ErrBusy):
			return apierr.Wrap(err, apierr.Unavailable,
				"Another edit of the attachment policy file "+path+" is still in progress.",
				"Try again in a few seconds.")
		case err != nil:
			return fmt.Errorf("edit attachment policy file %s: %w", path, err)
		}
		return nil
	}
	if path == "" || d.cfg.AttachmentHelper == nil {
		return apierr.New(apierr.PermissionDenied,
			"This daemon cannot change its approvals: the attachment policy file must belong to "+
				privilegedOwner()+", and the daemon does not run as "+privilegedOwner()+".",
			commandHint(request))
	}
	reply, err := d.cfg.AttachmentHelper(request)
	if errors.Is(err, ifpolicy.ErrUnavailable) {
		return apierr.Wrap(err, apierr.Unavailable,
			"The approval helper that edits approvals for the niac service account is not running.",
			"Start it with `sudo systemctl enable --now niac-attachment-approve.socket`, then try again.")
	}
	if err != nil {
		return helperBroken(err, request)
	}
	return helperRefusal(reply, request, path, names)
}

// editPolicyFile is writePolicyFile for a daemon that writes the file itself.
func editPolicyFile(file ifpolicy.File[attachpolicy.Policy], request attachpolicy.Request) error {
	var err error
	switch request.Verb {
	case ifpolicy.VerbAdd:
		_, err = file.Add(request.Entry)
	case ifpolicy.VerbReplace:
		_, _, err = file.Replace(request.Entry)
	case ifpolicy.VerbRemove:
		_, err = file.Remove(request.Entry)
	case ifpolicy.VerbChange:
		_, _, err = file.Change(request.Entry, request.To)
	}
	return err
}

// applied is policies after request, the same edit the policy file just took,
// so the daemon approves the change at once; the file watcher's next reload
// reads the same set back.
func applied(policies []attachpolicy.Policy, request attachpolicy.Request) []attachpolicy.Policy {
	without := func(set []attachpolicy.Policy, gone attachpolicy.Policy) []attachpolicy.Policy {
		return slices.DeleteFunc(slices.Clone(set), func(held attachpolicy.Policy) bool {
			return attachpolicy.Format(held) == attachpolicy.Format(gone)
		})
	}
	switch request.Verb {
	case ifpolicy.VerbAdd:
		return attachpolicy.Merge(policies, []attachpolicy.Policy{request.Entry})
	case ifpolicy.VerbRemove:
		return without(policies, request.Entry)
	case ifpolicy.VerbChange:
		policies = without(policies, request.Entry)
		request = attachpolicy.Request{Verb: ifpolicy.VerbReplace, Entry: request.To}
	case ifpolicy.VerbReplace:
	}
	approval := attachpolicy.Transition(policies, request.Entry)
	for _, old := range approval.Replaced {
		policies = without(policies, old)
	}
	return attachpolicy.Merge(policies, []attachpolicy.Policy{approval.Result})
}

// fromFlag reports whether policy came from an --attachment-policy flag,
// which only the daemon's command line can change.
func (d *Daemon) fromFlag(policy attachpolicy.Policy) bool {
	entry := attachpolicy.Format(policy)
	return slices.ContainsFunc(d.cfg.AttachmentPolicyFlags, func(flag attachpolicy.Policy) bool {
		return attachpolicy.Format(flag) == entry
	})
}

func flagHeld(iface, entry string) error {
	return apierr.New(
		apierr.Conflict,
		fmt.Sprintf(
			"%s is approved by the daemon's --attachment-policy %s flag, which only its command line can change.",
			iface,
			entry,
		),
		"Remove that flag from the daemon's command line and restart it, or leave this approval as it is.",
	).
		WithField("mode")
}

func notApproved(policy attachpolicy.Policy) error {
	return apierr.New(apierr.NotFound,
		attachpolicy.Format(policy)+" is not an approval in the attachment policy file.",
		"Reload the list of approvals; someone may have changed it since.")
}

// helperRefusal maps the helper's verdict to the daemon's answer; nil when
// the file now reflects the request.
func helperRefusal(
	reply ifpolicy.Reply, request attachpolicy.Request, path string, names []string,
) error {
	cause := errors.New(reply.Message)
	target := request.Entry
	if request.Verb == ifpolicy.VerbChange {
		target = request.To
	}
	switch reply.Verdict {
	case ifpolicy.VerdictAdded, ifpolicy.VerdictPresent, ifpolicy.VerdictRemoved, ifpolicy.VerdictChanged:
		return nil
	case ifpolicy.VerdictNotFound:
		return interfaceNotFound(target.Interface, names, cause)
	case ifpolicy.VerdictAbsent:
		return notApproved(request.Entry)
	case ifpolicy.VerdictInvalid:
		return apierr.Wrap(cause, apierr.InvalidInput,
			"The approval helper refused "+attachpolicy.Format(target)+" as malformed.",
			"Use direct, access with one VLAN from 1 to 4094, or trunk with VLANs in ascending order.").
			WithField("mode")
	case ifpolicy.VerdictConflict:
		entry := attachpolicy.Format(target)
		return apierr.Wrap(cause, apierr.Conflict,
			fmt.Sprintf("%s contradicts an approval already in %s.", entry, path),
			"Pick the mode the interface is already approved for, or change that approval in Settings > "+
				"Interfaces or with `"+replaceCommand(entry)+"`; the daemon applies it without a restart.").WithField("mode")
	case ifpolicy.VerdictUntrusted:
		return untrustedPolicyFile(path, cause)
	case ifpolicy.VerdictRefused:
		return apierr.Wrap(cause, apierr.PermissionDenied,
			"The approval helper accepts requests only from the niac service account.", commandHint(request))
	case ifpolicy.VerdictFailed:
	}
	return helperBroken(cause, request)
}

// helperBroken answers a helper that failed or dropped the connection without
// a verdict: its journal says why, and root can make the change by hand.
func helperBroken(cause error, request attachpolicy.Request) error {
	return apierr.Wrap(cause, apierr.Unavailable,
		"The approval helper could not apply "+request.Line(attachpolicy.Codec{})+": "+cause.Error()+".",
		"See why with `journalctl -u 'niac-attachment-approve@*'`; meanwhile "+commandHint(request))
}

func untrustedPolicyFile(path string, cause error) error {
	return apierr.Wrap(cause, apierr.PermissionDenied,
		"The attachment policy file is not trusted, so the change was not made.",
		"Make "+path+" a regular file owned by "+privilegedOwner()+
			" that no one else can write, then try again.")
}

// hostInterfaceNames is the host's capture interfaces by name.
func hostInterfaceNames() ([]string, error) {
	devices, err := capture.GetAllInterfaces()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(devices))
	for _, device := range devices {
		names = append(names, device.Name)
	}
	return names, nil
}

func privilegedOwner() string {
	if runtime.GOOS == "windows" {
		return "SYSTEM or Administrators"
	}
	return "root"
}

// replaceCommand is the CLI line that swaps an interface's approvals for entry.
func replaceCommand(entry string) string {
	return privileged("niac attachment-policy add --replace " + entry)
}

// commandHint names the CLI lines that make request from a privileged shell.
func commandHint(request attachpolicy.Request) string {
	var lines string
	switch request.Verb {
	case ifpolicy.VerbAdd:
		lines = "`" + privileged("niac attachment-policy add "+attachpolicy.Format(request.Entry)) + "`"
	case ifpolicy.VerbReplace:
		lines = "`" + replaceCommand(attachpolicy.Format(request.Entry)) + "`"
	case ifpolicy.VerbRemove:
		lines = "`" + privileged("niac attachment-policy remove "+attachpolicy.Format(request.Entry)) + "`"
	case ifpolicy.VerbChange:
		lines = "`" + privileged("niac attachment-policy remove "+attachpolicy.Format(request.Entry)) +
			"`, then `" + replaceCommand(attachpolicy.Format(request.To)) + "`"
	}
	if runtime.GOOS == "windows" {
		return "Run " + lines + " from an elevated PowerShell; the daemon applies it without a restart."
	}
	return "Run " + lines + "; the daemon applies it without a restart."
}

// privileged is command as this platform runs it with privilege.
func privileged(command string) string {
	if runtime.GOOS == "windows" {
		return command
	}
	return "sudo " + command
}
