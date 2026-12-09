// SPDX-License-Identifier: BUSL-1.1

//go:build !linux

package approvehelper

import (
	"errors"
	"net"
)

// peerCredentials refuses every peer: the helper exists for the Linux
// package's unprivileged daemon. The macOS and Windows daemons run privileged
// and write the policy file themselves.
func peerCredentials(*net.UnixConn) (Peer, error) {
	return Peer{}, errors.New("the approval helper runs only on Linux")
}
