package daemon

import (
	"errors"
	"fmt"
	"runtime"
	"slices"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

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
// being anything but an interface. The file is written only by a daemon whose
// files that file trusts: a daemon that cannot (the Linux service account, a
// foreground run as a user) would write an approval it ignores on restart, so
// it refuses and names the root command instead.
func (d *Daemon) ApproveAttachment(request api.AttachmentPolicy) error {
	policy := fabric.PhysicalAttachmentPolicy{
		Interface: request.Interface, Mode: fabric.AttachmentMode(request.Mode),
		AccessVLAN: request.AccessVLAN, AllowedVLANs: request.AllowedVLANs,
	}
	switch policy.Mode {
	case fabric.ModeDirect, fabric.ModeAccess, fabric.ModeTrunk:
	default:
		return apierr.Invalid("mode", "The attachment mode is not valid.", "Use direct, access, or trunk.")
	}
	names, err := d.listInterfaces()
	if err != nil {
		return fmt.Errorf("list host interfaces: %w", err)
	}
	if !slices.Contains(names, policy.Interface) {
		return interfaceNotFound(policy.Interface, names, nil)
	}
	entry := attachpolicy.Format(policy)
	if _, parseErr := attachpolicy.Parse(entry); parseErr != nil {
		return apierr.Invalid("mode", "The attachment mode or its VLANs are not valid.",
			"Use direct, access with one VLAN from 1 to 4094, or trunk with VLANs in ascending order.")
	}

	d.policyMu.Lock()
	defer d.policyMu.Unlock()
	merged := attachpolicy.Merge(d.cfg.AttachmentPolicies, []attachpolicy.Policy{policy})
	if err = attachpolicy.Validate(merged); err != nil {
		return apierr.Wrap(err, apierr.Conflict,
			fmt.Sprintf("Interface %s is already approved in a way %s contradicts.", policy.Interface, entry),
			"Pick the mode the interface is already approved for, or remove that approval with "+
				"`niac attachment-policy remove` from a root shell and restart the daemon.").WithField("mode")
	}
	if len(merged) == len(d.cfg.AttachmentPolicies) {
		return nil
	}
	if d.cfg.AttachmentPolicyFile == "" || !attachpolicy.CanWrite(d.cfg.AttachmentPolicyTrust) {
		return apierr.New(apierr.PermissionDenied,
			"This daemon cannot record the approval: the attachment policy file must belong to "+
				privilegedOwner()+", and the daemon does not run as "+privilegedOwner()+".",
			approveHint(entry))
	}
	if _, err = attachpolicy.Add(d.cfg.AttachmentPolicyFile, d.cfg.AttachmentPolicyTrust, policy); err != nil {
		if errors.Is(err, attachpolicy.ErrUntrusted) {
			return apierr.Wrap(err, apierr.PermissionDenied,
				"The attachment policy file is not trusted, so the approval was not recorded.",
				"Make "+d.cfg.AttachmentPolicyFile+" a regular file owned by "+privilegedOwner()+
					" that no one else can write, then approve again.")
		}
		return fmt.Errorf("record attachment approval in %s: %w", d.cfg.AttachmentPolicyFile, err)
	}
	d.cfg.AttachmentPolicies = merged
	return nil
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

// approveHint names the CLI line that records entry from a privileged shell.
func approveHint(entry string) string {
	if runtime.GOOS == "windows" {
		return "Run `niac attachment-policy add " + entry + "` from an elevated PowerShell, then restart the daemon."
	}
	return "Run `sudo niac attachment-policy add " + entry + "`, then restart the daemon."
}
