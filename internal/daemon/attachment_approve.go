package daemon

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/approvehelper"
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
	if err = d.recordApproval(policy, entry, names); err != nil {
		return nil, err
	}
	d.cfg.AttachmentPolicies = merged
	return nil, nil
}

// replaceApproval switches an interface to policy the way
// attachpolicy.Transition decides and returns the entries it replaced. Only
// the policy file's entries can be replaced: one from an --attachment-policy
// flag is the operator's command line. The Linux helper only adds (ADR 0011),
// so a replacement it would have to make is answered with the root command.
func (d *Daemon) replaceApproval(policy attachpolicy.Policy, names []string) ([]string, error) {
	approval := attachpolicy.Transition(d.cfg.AttachmentPolicies, policy)
	entry := attachpolicy.Format(policy)
	replaced := make([]string, len(approval.Replaced))
	for i, old := range approval.Replaced {
		replaced[i] = attachpolicy.Format(old)
		if slices.ContainsFunc(d.cfg.AttachmentPolicyFlags, func(flag attachpolicy.Policy) bool {
			return attachpolicy.Format(flag) == replaced[i]
		}) {
			return nil, apierr.New(
				apierr.Conflict,
				fmt.Sprintf(
					"%s is approved by the daemon's --attachment-policy %s flag, which an approval cannot replace.",
					policy.Interface,
					replaced[i],
				),
				"Remove that flag from the daemon's command line and restart it, or pick the mode it approves.",
			).
				WithField("mode")
		}
	}
	if len(approval.Replaced) == 0 &&
		slices.ContainsFunc(d.cfg.AttachmentPolicies, func(held attachpolicy.Policy) bool {
			return attachpolicy.Format(held) == attachpolicy.Format(approval.Result)
		}) {
		return nil, nil
	}
	path := d.cfg.AttachmentPolicyFile
	switch {
	case path != "" && attachpolicy.CanWrite(d.cfg.AttachmentPolicyTrust):
		if _, err := attachpolicy.Replace(path, d.cfg.AttachmentPolicyTrust, policy); err != nil {
			if errors.Is(err, attachpolicy.ErrUntrusted) {
				return nil, untrustedPolicyFile(path, err)
			}
			return nil, fmt.Errorf("record attachment approval in %s: %w", path, err)
		}
	case len(approval.Replaced) == 0:
		if err := d.recordApproval(approval.Result, attachpolicy.Format(approval.Result), names); err != nil {
			return nil, err
		}
	default:
		return nil, apierr.New(apierr.PermissionDenied,
			fmt.Sprintf("Switching %s to %s replaces %s, and the approval helper only adds approvals.",
				policy.Interface, entry, strings.Join(replaced, ", ")),
			"Run `"+replaceCommand(entry)+"`; the daemon applies it without a restart.")
	}
	fromFile, err := attachpolicy.Load(path, d.cfg.AttachmentPolicyTrust)
	if err != nil {
		return nil, fmt.Errorf("re-read %s after recording the approval: %w", path, err)
	}
	d.cfg.AttachmentPolicies = attachpolicy.Merge(d.cfg.AttachmentPolicyFlags, fromFile)
	return replaced, nil
}

// recordApproval writes entry to the policy file, directly or through the
// helper, and turns every way that can fail into an answer the administrator
// can act on.
func (d *Daemon) recordApproval(policy attachpolicy.Policy, entry string, names []string) error {
	path := d.cfg.AttachmentPolicyFile
	if path != "" && attachpolicy.CanWrite(d.cfg.AttachmentPolicyTrust) {
		if _, err := attachpolicy.Add(path, d.cfg.AttachmentPolicyTrust, policy); err != nil {
			if errors.Is(err, attachpolicy.ErrUntrusted) {
				return untrustedPolicyFile(path, err)
			}
			return fmt.Errorf("record attachment approval in %s: %w", path, err)
		}
		return nil
	}
	if path == "" || d.cfg.AttachmentRecorder == nil {
		return apierr.New(apierr.PermissionDenied,
			"This daemon cannot record the approval: the attachment policy file must belong to "+
				privilegedOwner()+", and the daemon does not run as "+privilegedOwner()+".",
			approveHint(entry))
	}
	reply, err := d.cfg.AttachmentRecorder(policy)
	if errors.Is(err, approvehelper.ErrUnavailable) {
		return apierr.Wrap(err, apierr.Unavailable,
			"The approval helper that records approvals for the niac service account is not running.",
			"Start it with `sudo systemctl enable --now niac-attachment-approve.socket`, then approve again.")
	}
	if err != nil {
		return helperBroken(err, entry)
	}
	return helperRefusal(reply, policy, entry, path, names)
}

// helperRefusal maps the helper's verdict to the daemon's answer; nil when
// the file now holds the policy.
func helperRefusal(
	reply approvehelper.Reply, policy attachpolicy.Policy, entry, path string, names []string,
) error {
	cause := errors.New(reply.Message)
	switch reply.Outcome {
	case approvehelper.Added, approvehelper.Present:
		return nil
	case approvehelper.NotFound:
		return interfaceNotFound(policy.Interface, names, cause)
	case approvehelper.Invalid:
		return apierr.Wrap(cause, apierr.InvalidInput, "The approval helper refused "+entry+" as malformed.",
			"Use direct, access with one VLAN from 1 to 4094, or trunk with VLANs in ascending order.").
			WithField("mode")
	case approvehelper.Conflict:
		return apierr.Wrap(cause, apierr.Conflict,
			fmt.Sprintf("%s contradicts an approval already in %s.", entry, path),
			"Pick the mode the interface is already approved for, or replace that approval with "+
				"`"+replaceCommand(entry)+"`; the daemon applies it without a restart.").WithField("mode")
	case approvehelper.Untrusted:
		return untrustedPolicyFile(path, cause)
	case approvehelper.Refused:
		return apierr.Wrap(cause, apierr.PermissionDenied,
			"The approval helper accepts requests only from the niac service account.", approveHint(entry))
	case approvehelper.Failed:
	}
	return helperBroken(cause, entry)
}

// helperBroken answers a helper that failed or dropped the connection without
// a verdict: its journal says why, and root can record the approval by hand.
func helperBroken(cause error, entry string) error {
	return apierr.Wrap(cause, apierr.Unavailable,
		"The approval helper could not record "+entry+": "+cause.Error()+".",
		"See why with `journalctl -u 'niac-attachment-approve@*'`; meanwhile `sudo niac attachment-policy add "+
			entry+"` records it.")
}

func untrustedPolicyFile(path string, cause error) error {
	return apierr.Wrap(cause, apierr.PermissionDenied,
		"The attachment policy file is not trusted, so the approval was not recorded.",
		"Make "+path+" a regular file owned by "+privilegedOwner()+
			" that no one else can write, then approve again.")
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
	if runtime.GOOS == "windows" {
		return "niac attachment-policy add --replace " + entry
	}
	return "sudo niac attachment-policy add --replace " + entry
}

// approveHint names the CLI line that records entry from a privileged shell.
func approveHint(entry string) string {
	if runtime.GOOS == "windows" {
		return "Run `niac attachment-policy add " + entry + "` from an elevated PowerShell; the daemon applies it without a restart."
	}
	return "Run `sudo niac attachment-policy add " + entry + "`; the daemon applies it without a restart."
}
