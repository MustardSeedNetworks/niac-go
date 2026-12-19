// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// platformPolicyCommands is the root helper's entry point, which
// niac-attachment-approve@.service runs for one connection on its socket.
func platformPolicyCommands() []*cobra.Command {
	return []*cobra.Command{{
		Use:   "record-approval",
		Short: "Edit one approval for the niac service account (run by systemd)",
		Long: `Read one request from the socket connection systemd passes on stdin (add,
replace, remove or change, then INTERFACE=MODE policies), check it (the peer is
the niac account, an interface it approves exists, the result is consistent)
and apply it to the root-owned attachment policy file.
niac-attachment-approve@.service runs this as root for each connection on
/run/niac-attachment-approve.sock; it is not run by hand.`,
		Example: `  # Not run by hand: systemd starts it for each connection
  systemctl status niac-attachment-approve.socket`,
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   func(*cobra.Command, []string) error { return recordApproval() },
	}}
}

// recordApproval serves the socket connection systemd passes on stdin. A
// refused request is logged and answered, not an error, so a bad request
// does not leave a failed unit behind.
func recordApproval() error {
	// Stdout is the connection: logs go to the journal through stderr.
	logging.SetOutput(os.Stderr)
	logging.InitColors(false)
	peer, request, reply, err := attachpolicy.Product().ServeHelper(os.Stdin, os.Stdout)
	if err != nil {
		return fmt.Errorf("%w (niac-attachment-approve@.service runs this)", err)
	}
	logf := logging.Infof
	if !reply.Done() {
		logf = logging.Warningf
	}
	logf("Attachment policy request %q from uid %d pid %d: %s: %s",
		request, peer.UID, peer.PID, reply.Verdict, reply.Message)
	return nil
}
