// SPDX-License-Identifier: BUSL-1.1

package attachpolicy

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"
)

// FileName is the policy file's name inside its directory.
const FileName = "attachment-policy.conf"

// DefaultPath is where the daemon looks for the policy file.
//
// The location is fixed per OS and deliberately ignores HOME, XDG_DATA_HOME
// and NIAC_LIBRARY_ROOT, which move the daemon's data directory: the file is
// the operator's, so the daemon and the CLI must find the same one however the
// service was launched, and a user-controlled variable must not be able to
// point the daemon at a file of its own choosing.
//
//   - macOS: /usr/local/niac, beside the binary and the launchd plist's working
//     directory, which is root-owned.
//   - Windows: %ProgramData%\NiAC, where the daemon keeps its certificates.
//   - elsewhere: /etc/niac, which the Linux package creates.
func DefaultPath() string {
	switch runtime.GOOS {
	case "windows":
		programData := os.Getenv("ProgramData")
		if programData == "" {
			programData = `C:\ProgramData`
		}
		return filepath.Join(programData, "NiAC", FileName)
	case "darwin":
		return filepath.Join("/usr/local/niac", FileName)
	default:
		return filepath.Join("/etc/niac", FileName)
	}
}

// File is the policy file at path, read and edited through roots'
// ifpolicy with niac's grammar: trust check, comment-keeping locked atomic
// edits, and the outcome of each.
func File(path string, trust ifpolicy.Trust) ifpolicy.File[Policy] {
	return ifpolicy.File[Policy]{Path: path, Trust: trust, Codec: Codec{}}
}

// Request is one edit for the root helper, in niac's grammar.
type Request = ifpolicy.Request[Policy]

// SocketPath is where niac-attachment-approve.socket listens. It is a flat
// name under /run, not a directory of its own, so nothing that manages a
// /run/niac runtime directory can remove it.
const SocketPath = "/run/niac-attachment-approve.sock"

// ServiceAccount is the account whose requests the root helper accepts.
const ServiceAccount = "niac"

// Product is niac's policy file and root helper, for roots' ifpolicy.
func Product() ifpolicy.Product[Policy] {
	return ifpolicy.Product[Policy]{
		Codec:          Codec{},
		Path:           DefaultPath(),
		SocketPath:     SocketPath,
		ServiceAccount: ServiceAccount,
	}
}
