package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"strings"
	"unicode"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// resolveAttachmentPolicies is the daemon's approved set, the
// --attachment-policy flags merged with the policy file, and the flags alone,
// which a live reload of the file merges again.
//
// A policy file the daemon cannot trust (anyone but root could have written
// it) or cannot parse approves nothing and is logged loudly; the daemon starts
// on its flags alone, which can only narrow what it approves. Flags that
// contradict the file are an operator mistake and stop the start, as two
// contradictory flags do.
func resolveAttachmentPolicies(
	store policyStore, flagValues []string,
) ([]attachpolicy.Policy, []attachpolicy.Policy, error) {
	fromFlags, err := attachpolicy.ParseAll(flagValues)
	if err != nil {
		return nil, nil, err
	}
	merged, err := mergeAttachmentPolicies(store.path, store.trust, flagValues)
	return merged, fromFlags, err
}

// policyStore is the policy file a daemon reads at start and records an
// administrator's approval in.
type policyStore struct {
	path  string
	trust ifpolicy.Trust
	// helper is how a daemon that cannot write path edits it: the root
	// helper on Linux (ADR 0011); nil elsewhere.
	helper func(attachpolicy.Request) (ifpolicy.Reply, error)
}

// resolvePolicyStore is the installed daemon's root-owned file, or the file
// --attachment-policy-file names. The flag is how a daemon run by hand (the
// browser suites, a developer's foreground daemon) gets a file it can record
// approvals in; its owner is then this process's account. The installed
// Linux daemon, which runs as the niac account and so cannot write the
// root-owned file, records through the root helper's socket instead. It is a flag and
// not an environment variable on purpose: whoever writes the daemon's command
// line already approves interfaces with --attachment-policy, while a variable
// can be inherited from somewhere the operator never looked.
func resolvePolicyStore(flagPath string) policyStore {
	if flagPath == "" {
		store := policyStore{path: attachpolicy.DefaultPath(), trust: ifpolicy.OperatorTrust()}
		if runtime.GOOS == "linux" {
			store.helper = func(request attachpolicy.Request) (ifpolicy.Reply, error) {
				return ifpolicy.Send(context.Background(), attachpolicy.SocketPath, attachpolicy.Codec{}, request)
			}
		}
		return store
	}
	return policyStore{path: flagPath, trust: ifpolicy.ProcessTrust()}
}

func mergeAttachmentPolicies(
	path string, trust ifpolicy.Trust, flagValues []string,
) ([]attachpolicy.Policy, error) {
	fromFlags, err := attachpolicy.ParseAll(flagValues)
	if err != nil {
		return nil, err
	}

	fromFile, err := attachpolicy.File(path, trust).Load()
	if errors.Is(err, fs.ErrPermission) {
		logging.Warningf(
			"Cannot read attachment policy file %s as this user (%v); "+
				"only --attachment-policy flags approve an interface.", path, err,
		)
		return fromFlags, nil
	}
	if err != nil {
		logging.Errorf(
			"Ignoring attachment policy file %s: %v. Fix it; the daemon re-reads it within seconds, and "+
				"until then only --attachment-policy flags approve an interface.", path, err,
		)
		return fromFlags, nil
	}
	if len(fromFile) > 0 {
		logging.Infof("Loaded %d attachment policies from %s", len(fromFile), path)
	}

	merged := attachpolicy.Merge(fromFlags, fromFile)
	if err = attachpolicy.Validate(merged); err != nil {
		return nil, fmt.Errorf(
			"--attachment-policy flags and %s contradict each other: %w", path, err,
		)
	}
	return merged, nil
}

// policyEditor holds what the attachment-policy commands reach outside
// themselves for, so tests can use a temporary file and a stand-in for root.
type policyEditor struct {
	path       string
	trust      ifpolicy.Trust
	privileged func() bool
}

func (e policyEditor) file() ifpolicy.File[attachpolicy.Policy] {
	return attachpolicy.File(e.path, e.trust)
}

func addAttachmentPolicyCommand(root *cobra.Command) {
	root.AddCommand(newAttachmentPolicyCmd(policyEditor{
		path:       attachpolicy.DefaultPath(),
		trust:      ifpolicy.OperatorTrust(),
		privileged: isPrivileged,
	}))
}

func newAttachmentPolicyCmd(editor policyEditor) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attachment-policy",
		Short: "Approve the host interfaces simulations may bind",
		Long: `Manage the root-owned policy file listing the physical attachments the daemon
approves: which host interface a simulation may bind, in which mode, on which
VLANs. A scenario that routes through a host interface fails preflight with
attachment_policy_denied until its interface is approved. An administrator
approves, changes and removes approvals in the web UI under Settings >
Interfaces, or approves one when starting on it (the Simulation page, or
'niac simulation start --approve-interface'); the daemon records each in this
same file. These commands edit the file directly, as root, for scripted
installs and for a host where the daemon cannot reach the root helper; a
--attachment-policy flag approves for one daemon run.

The file is attachment-policy.conf in the daemon's configuration directory:
/usr/local/niac on macOS, /etc/niac on Linux, %ProgramData%\NiAC on Windows.
It holds one policy per line in the --attachment-policy syntax
(` + attachpolicy.Syntax + `); blank lines and lines starting with # are ignored.
The running daemon checks it every two seconds (and on SIGHUP) and applies a
change without a restart, so running scenarios keep running. It merges with
--attachment-policy flags: the same policy in both counts once; a contradiction
stops the daemon at start and is ignored, with the reason in the log, on a live
reload. A file
anyone but root (SYSTEM or Administrators on Windows) could have written is
ignored. Only an administrator can edit approvals through the daemon. A
daemon running as root (SYSTEM on Windows) writes the file itself; the Linux
package's daemon, which runs as the niac account, writes it through the root
helper behind niac-attachment-approve.socket.`,
		Example: `  # Approve a directly connected tester on en16; the daemon applies it live
  sudo niac attachment-policy add en16=direct

  # See what the file approves
  niac attachment-policy list`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(
		newPolicyListCmd(editor),
		newPolicyAddCmd(editor),
		newPolicyRemoveCmd(editor),
	)
	cmd.AddCommand(platformPolicyCommands()...)
	return cmd
}

func newPolicyListCmd(editor policyEditor) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the policies in the policy file",
		Long: `List the policies in the policy file. Policies passed to the daemon as flags
are not in the file; 'GET /api/v1/attachment-policies' lists what the running
daemon actually approved. On Linux the package makes /etc/niac readable only
by root and the niac service account, so run it with sudo there.`,
		Example: `  niac attachment-policy list`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			policies, err := editor.file().Load()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(policies) == 0 {
				_, _ = fmt.Fprintf(out, "No attachment policies in %s.\n", editor.path)
				return nil
			}
			for _, policy := range policies {
				_, _ = fmt.Fprintln(out, attachpolicy.Format(policy))
			}
			return nil
		},
	}
}

func newPolicyAddCmd(editor policyEditor) *cobra.Command {
	var replace bool
	cmd := &cobra.Command{
		Use:   "add <POLICY>",
		Short: "Approve an interface in the policy file",
		Long: `Add one policy to the policy file, creating the file if needed. Run as root
(an elevated shell on Windows). Adding a policy the file already holds changes
nothing. A policy that cannot sit beside the interface's existing ones (direct
beside anything else) is refused with the command that replaces them;
--replace switches the interface instead: direct and the tagged modes replace
each other, access moves to the new VLAN, and a trunk widens to carry it. The running
daemon picks the change up within a few seconds; no restart.`,
		Example: `  sudo niac attachment-policy add en16=direct
  sudo niac attachment-policy add eth0=access:200
  sudo niac attachment-policy add eth0=trunk:200,201,202
  sudo niac attachment-policy add --replace en10=trunk:200`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			policy, err := attachpolicy.Parse(args[0])
			if err != nil {
				return withExitCode(exitUsage, err)
			}
			return editor.run(cmd, args[0], func(file ifpolicy.File[attachpolicy.Policy]) (bool, string, error) {
				if replace {
					return replacePolicy(file, policy)
				}
				return addPolicy(cmd, file, policy)
			})
		},
	}
	cmd.Flags().BoolVar(&replace, "replace", false,
		"Replace what this policy contradicts: direct and tagged modes swap, access moves, a trunk widens")
	return cmd
}

func newPolicyRemoveCmd(editor policyEditor) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <POLICY|INTERFACE>",
		Short: "Withdraw an approval from the policy file",
		Long: `Remove a policy from the policy file: one line exactly as 'list' prints it,
or every policy for an interface given by name alone. Run as root (an elevated
shell on Windows). A policy the daemon was given as a flag is not in the file
and is removed by dropping the flag. The running daemon picks the change up
within a few seconds; a scenario already running on the interface keeps
running until it stops.`,
		Example: `  sudo niac attachment-policy remove en16=direct
  sudo niac attachment-policy remove en10`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			targets, label, err := removalTargets(args[0])
			if err != nil {
				return withExitCode(exitUsage, err)
			}
			return editor.run(cmd, args[0], func(file ifpolicy.File[attachpolicy.Policy]) (bool, string, error) {
				return removePolicies(cmd, file, targets, label)
			})
		},
	}
}

// addPolicy adds one policy, naming the --replace command when the file
// already holds a policy for the interface that it cannot sit beside.
func addPolicy(cmd *cobra.Command, file ifpolicy.File[attachpolicy.Policy],
	policy attachpolicy.Policy,
) (bool, string, error) {
	entry := attachpolicy.Format(policy)
	outcome, err := file.Add(policy)
	if errors.Is(err, ifpolicy.ErrConflict) {
		existing, _ := file.Load()
		return false, "", fmt.Errorf("%s already approves %s as %s, and %s cannot sit beside it; "+
			"to replace it, %s", file.Path, policy.Interface,
			strings.Join(entriesFor(existing, policy.Interface), ", "),
			entry, rerunCommand(cmd, "--replace "+entry))
	}
	if err != nil {
		return false, "", err
	}
	if outcome == ifpolicy.Present {
		return false, fmt.Sprintf("%s is already in %s.", entry, file.Path), nil
	}
	return true, fmt.Sprintf("Added %s to %s.", entry, file.Path), nil
}

// replacePolicy switches the interface to policy and names what it replaced.
func replacePolicy(file ifpolicy.File[attachpolicy.Policy], policy attachpolicy.Policy) (bool, string, error) {
	outcome, approval, err := file.Replace(policy)
	if err != nil {
		return false, "", err
	}
	if outcome == ifpolicy.Present {
		return false, fmt.Sprintf("%s is already in %s.", attachpolicy.Format(approval.Result), file.Path), nil
	}
	replaced := make([]string, len(approval.Replaced))
	for i, old := range approval.Replaced {
		replaced[i] = attachpolicy.Format(old)
	}
	return true, fmt.Sprintf("Replaced %s with %s in %s.", orNone(replaced),
		attachpolicy.Format(approval.Result), file.Path), nil
}

// removePolicies removes the given policies, or, when targets is nil, every
// policy the file holds for the interface named by label.
func removePolicies(cmd *cobra.Command, file ifpolicy.File[attachpolicy.Policy],
	targets []attachpolicy.Policy, label string,
) (bool, string, error) {
	policies := targets
	if policies == nil {
		existing, err := file.Load()
		if err != nil {
			return false, "", err
		}
		policies = entriesOf(existing, label)
	}
	var removed []string
	for _, policy := range policies {
		_, err := file.Remove(policy)
		if errors.Is(err, ifpolicy.ErrAbsent) {
			continue
		}
		if err != nil && len(removed) > 0 {
			return true, "", fmt.Errorf("removed %s from %s, then stopped: %w",
				strings.Join(removed, ", "), file.Path, err)
		}
		if err != nil {
			return false, "", err
		}
		removed = append(removed, attachpolicy.Format(policy))
	}
	if len(removed) == 0 {
		return false, "", fmt.Errorf("%s is not in %s; `%s` shows what it holds",
			removalLabel(targets, label), file.Path, cmd.Parent().CommandPath()+" list")
	}
	return true, fmt.Sprintf("Removed %s from %s.", removalLabel(targets, label), file.Path), nil
}

// removalTargets reads remove's argument: a policy names itself; a bare
// interface name returns nil targets and the name, for every policy the file
// holds for that interface.
func removalTargets(value string) ([]attachpolicy.Policy, string, error) {
	if !strings.Contains(value, "=") {
		if value == "" || strings.ContainsFunc(value, unicode.IsSpace) {
			return nil, "", fmt.Errorf("invalid interface %q: give an interface name or a policy (%s)",
				value, attachpolicy.Syntax)
		}
		return nil, value, nil
	}
	policy, err := attachpolicy.Parse(value)
	if err != nil {
		return nil, "", err
	}
	return []attachpolicy.Policy{policy}, attachpolicy.Format(policy), nil
}

func removalLabel(targets []attachpolicy.Policy, label string) string {
	if targets == nil {
		return "every policy for " + label
	}
	return label
}

func entriesOf(policies []attachpolicy.Policy, iface string) []attachpolicy.Policy {
	var held []attachpolicy.Policy
	for _, policy := range policies {
		if policy.Interface == iface {
			held = append(held, policy)
		}
	}
	return held
}

func entriesFor(policies []attachpolicy.Policy, iface string) []string {
	var entries []string
	for _, policy := range entriesOf(policies, iface) {
		entries = append(entries, attachpolicy.Format(policy))
	}
	return entries
}

func orNone(entries []string) string {
	if len(entries) == 0 {
		return "nothing"
	}
	return strings.Join(entries, ", ")
}

// run requires privilege, applies change to the policy file and says what
// happened. change reports whether it wrote the file and the message to print.
func (e policyEditor) run(
	cmd *cobra.Command,
	value string,
	change func(file ifpolicy.File[attachpolicy.Policy]) (bool, string, error),
) error {
	if !e.privileged() {
		return fmt.Errorf(
			"%s changes a root-owned file and must run as %s: %s",
			cmd.CommandPath(), privilegedAccount(), rerunCommand(cmd, value),
		)
	}
	changed, message, err := change(e.file())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(out, message)
	if changed {
		_, _ = fmt.Fprintln(out, "The running daemon applies it within a few seconds; no restart is needed.")
	}
	return nil
}

func privilegedAccount() string {
	if runtime.GOOS == "windows" {
		return "an Administrator (an elevated shell)"
	}
	return "root"
}

// rerunCommand is the same command line, ready to paste with the privilege it
// lacked.
func rerunCommand(cmd *cobra.Command, value string) string {
	line := cmd.CommandPath() + " " + value
	if runtime.GOOS == "windows" {
		return "run `" + line + "` from an elevated PowerShell"
	}
	return "sudo " + line
}
