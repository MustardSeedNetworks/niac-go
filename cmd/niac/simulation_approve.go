package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/mattn/go-isatty"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// attachmentApprover is what approving an interface before a start reaches
// for, so tests can stand in for the daemon and the terminal.
type attachmentApprover interface {
	AttachmentPolicies(ctx context.Context) ([]cliclient.AttachmentPolicy, error)
	ApproveAttachment(ctx context.Context, policy cliclient.AttachmentPolicy) error
}

// approvalPrompt asks the operator one yes/no question; ok is false when there
// is no one to ask (no terminal).
type approvalPrompt func(question string) (yes, ok bool)

// approveInterfaceForStart makes sure the daemon approves the start's
// binding. One an approval already covers (or, with no mode named, any
// approval of the interface, from which the daemon picks) is left to the
// daemon's own checks. Otherwise an administrator approves it here, with
// --approve-interface or by answering the prompt, in the start's own mode
// (direct when none is named). Without either the start is refused before it
// is sent, with the way to approve it.
func approveInterfaceForStart(
	ctx context.Context, daemon attachmentApprover, options *simulationCLIOptions, ask approvalPrompt,
) error {
	policies, err := daemon.AttachmentPolicies(ctx)
	if err != nil {
		return err
	}
	if err = defaultInterface(options, policies); err != nil {
		return err
	}
	if slices.ContainsFunc(policies, func(p cliclient.AttachmentPolicy) bool { return covers(p, options) }) {
		return nil
	}
	policy := requestedPolicy(options)
	entry := attachpolicy.Format(fabric.PhysicalAttachmentPolicy{
		Interface: policy.Interface, Mode: fabric.AttachmentMode(policy.Mode),
		AccessVLAN: policy.AccessVLAN, AllowedVLANs: policy.AllowedVLANs,
	})
	if !options.approveInterface {
		yes, asked := ask(fmt.Sprintf("Allow NIAC to send simulated traffic on %s? "+
			"This puts simulated devices on that network. Approve %s? [y/N] ", options.iface, entry))
		if !asked {
			return apierr.New(apierr.InterfaceNotApproved,
				fmt.Sprintf("Interface %s is not approved for simulated traffic.", options.iface),
				"Rerun with --approve-interface on the daemon's host (an API token cannot approve), or ask an "+
					"administrator to approve it from the Simulation page.").WithField("interface")
		}
		if !yes {
			return fmt.Errorf("%s was not approved, so nothing was started", options.iface)
		}
	}
	if err = daemon.ApproveAttachment(ctx, policy); err != nil {
		if errors.Is(err, cliclient.ErrForbidden) {
			return apierr.Wrap(err, apierr.PermissionDenied,
				fmt.Sprintf("Only an administrator can approve %s for simulated traffic.", options.iface),
				"Ask an administrator to approve it from the Simulation page, or run this command on the "+
					"daemon's host without NIAC_API_TOKEN set, so it uses the daemon's own credential.")
		}
		return err
	}
	_, _ = fmt.Fprintf(os.Stderr, "Approved %s.\n", entry)
	options.mode = policy.Mode
	return nil
}

// defaultInterface fills in a missing --interface when the daemon approves
// exactly one, and says which.
func defaultInterface(options *simulationCLIOptions, policies []cliclient.AttachmentPolicy) error {
	if options.iface != "" {
		return nil
	}
	var approved []string
	for _, policy := range policies {
		if !slices.Contains(approved, policy.Interface) {
			approved = append(approved, policy.Interface)
		}
	}
	switch len(approved) {
	case 0:
		return apierr.Invalid("interface", "The daemon approves no interface yet, so there is none to default to.",
			"Name one with --interface; `niac list interfaces` shows them.")
	case 1:
		options.iface = approved[0]
		_, _ = fmt.Fprintf(os.Stderr, "Using interface %s, the only one the daemon approves.\n", options.iface)
		return nil
	default:
		return apierr.Invalid("interface", "The daemon approves several interfaces: "+strings.Join(approved, ", ")+".",
			"Name one with --interface.")
	}
}

// covers reports whether policy already approves what the start asks for.
func covers(policy cliclient.AttachmentPolicy, options *simulationCLIOptions) bool {
	if policy.Interface != options.iface {
		return false
	}
	switch {
	case options.mode == "":
		return true
	case policy.Mode != options.mode:
		return false
	case fabric.AttachmentMode(policy.Mode) == fabric.ModeAccess:
		return policy.AccessVLAN == options.accessVLAN
	case fabric.AttachmentMode(policy.Mode) == fabric.ModeTrunk:
		return slices.Contains(policy.AllowedVLANs, options.accessVLAN)
	}
	return true
}

// requestedPolicy is the approval a start's flags ask for: their mode and VLAN,
// or direct when they name no mode.
func requestedPolicy(options *simulationCLIOptions) cliclient.AttachmentPolicy {
	policy := cliclient.AttachmentPolicy{Interface: options.iface, Mode: options.mode}
	switch fabric.AttachmentMode(options.mode) {
	case fabric.ModeAccess:
		policy.AccessVLAN = options.accessVLAN
	case fabric.ModeTrunk:
		policy.AllowedVLANs = []uint16{options.accessVLAN}
	case fabric.ModeDirect:
	default:
		policy.Mode = string(fabric.ModeDirect)
	}
	return policy
}

// terminalPrompt asks on the terminal, and only when stdin is one: a script
// is never left waiting on a question it cannot answer.
func terminalPrompt(in *os.File, out io.Writer) approvalPrompt {
	return func(question string) (bool, bool) {
		if !isatty.IsTerminal(in.Fd()) && !isatty.IsCygwinTerminal(in.Fd()) {
			return false, false
		}
		_, _ = fmt.Fprint(out, question)
		answer, _ := bufio.NewReader(in).ReadString('\n')
		answer = strings.ToLower(strings.TrimSpace(answer))
		return answer == "y" || answer == "yes", true
	}
}
