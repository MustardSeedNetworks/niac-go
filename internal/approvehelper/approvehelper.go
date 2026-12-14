// SPDX-License-Identifier: BUSL-1.1

// Package approvehelper records an administrator's interface approval in the
// root-owned attachment policy file for a daemon that cannot write that file
// itself: the Linux package's daemon, which runs as the niac service account.
//
// The daemon decides whether a request is an administrator's; the helper,
// started by systemd as root for one connection on a socket only the niac
// group can reach, decides everything it can check on its own. It accepts
// one [Request] line: add, replace, remove or change, with policies in the
// policy file's own syntax, and nothing else: no path, no command. The peer
// must be the niac service account, the line must parse and be canonical, an
// interface it approves must exist on this host, and the result must stay
// consistent. It edits only [attachpolicy.DefaultPath], through the
// attachpolicy functions the CLI uses. ADR 0011 records why.
package approvehelper

import (
	"time"
)

// SocketPath is where niac-attachment-approve.socket listens. It is a flat
// name under /run, not a directory of its own, so nothing that manages a
// /run/niac runtime directory can remove it.
const SocketPath = "/run/niac-attachment-approve.sock"

// ServiceAccount is the account whose requests the helper accepts.
const ServiceAccount = "niac"

// maxRequestBytes bounds one request line. A trunk naming every VLAN from 1
// to 4094 is under 20 KiB; anything past this is not a policy.
const maxRequestBytes = 32 << 10

// maxReplyBytes bounds the reply the daemon reads back.
const maxReplyBytes = 4 << 10

// exchangeTimeout bounds one request and its reply on either side, so a peer
// that connects and goes quiet cannot hold a root process open.
const exchangeTimeout = 10 * time.Second

// Outcome is the helper's verdict on one request.
type Outcome string

const (
	// Added means the helper wrote the policy to the file.
	Added Outcome = "added"
	// Present means the file already held it; nothing was written.
	Present Outcome = "present"
	// Invalid means the request was not one canonical policy line.
	Invalid Outcome = "invalid"
	// NotFound means the interface does not exist on this host.
	NotFound Outcome = "interface_not_found"
	// Conflict means the policy contradicts one the file already holds.
	Conflict Outcome = "conflict"
	// Untrusted means the file failed the root-ownership check.
	Untrusted Outcome = "untrusted"
	// Refused means the peer is not the niac service account.
	Refused Outcome = "refused"
	// Failed means the helper could not finish for another reason.
	Failed Outcome = "failed"
	// Removed means the helper withdrew the approval.
	Removed Outcome = "removed"
	// Changed means the helper applied a replace or a change.
	Changed Outcome = "changed"
	// Absent means the file does not hold the approval a remove or change names.
	Absent Outcome = "absent"
)

// Reply is the helper's one-line JSON answer.
type Reply struct {
	Outcome Outcome `json:"outcome"`
	Message string  `json:"message"`
}

// Done reports whether the file now reflects the request.
func (r Reply) Done() bool {
	switch r.Outcome {
	case Added, Present, Removed, Changed:
		return true
	case Invalid, NotFound, Conflict, Untrusted, Refused, Failed, Absent:
	}
	return false
}
