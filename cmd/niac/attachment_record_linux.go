// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"strconv"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"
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
	conn, err := net.FileConn(os.Stdin)
	if err != nil {
		return fmt.Errorf("stdin is not the socket connection systemd passes "+
			"(niac-attachment-approve@.service runs this): %w", err)
	}
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		_ = conn.Close()
		return errors.New("stdin is not a unix socket connection")
	}

	var peer ifpolicy.Peer
	var request string
	var reply ifpolicy.Reply
	if recorder, setupErr := approvalRecorder(); setupErr != nil {
		reply = ifpolicy.Answer(
			unixConn,
			ifpolicy.Reply{Verdict: ifpolicy.VerdictFailed, Message: setupErr.Error()},
		)
	} else {
		peer, request, reply = recorder.Serve(unixConn)
	}
	// The daemon sees the reply end only once every descriptor on the
	// connection is closed: the copy FileConn made, stdin and stdout.
	_ = unixConn.Close()
	_ = os.Stdin.Close()
	_ = os.Stdout.Close()

	logf := logging.Infof
	if !reply.Done() {
		logf = logging.Warningf
	}
	logf("Attachment policy request %q from uid %d pid %d: %s: %s",
		request, peer.UID, peer.PID, reply.Verdict, reply.Message)
	return nil
}

// approvalRecorder is the installed helper's recorder: the root-owned file,
// root trust, and the niac account as the only peer.
func approvalRecorder() (ifpolicy.Recorder[attachpolicy.Policy], error) {
	if os.Geteuid() != 0 {
		return ifpolicy.Recorder[attachpolicy.Policy]{}, errors.New(
			"record-approval writes the root-owned attachment policy file and must run as root")
	}
	account, err := user.Lookup(attachpolicy.ServiceAccount)
	if err != nil {
		return ifpolicy.Recorder[attachpolicy.Policy]{}, fmt.Errorf("look up the %s service account: %w",
			attachpolicy.ServiceAccount, err)
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil {
		return ifpolicy.Recorder[attachpolicy.Policy]{}, fmt.Errorf("uid %q of the %s account: %w",
			account.Uid, attachpolicy.ServiceAccount, err)
	}
	return ifpolicy.Recorder[attachpolicy.Policy]{
		File:       attachpolicy.File(attachpolicy.DefaultPath(), ifpolicy.OperatorTrust()),
		AllowedUID: uint32(uid),
		Interfaces: ifpolicy.HostInterfaces,
	}, nil
}
