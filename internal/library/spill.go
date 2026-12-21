package library

import "strings"

// IsSessionSpill reports whether a file in networks/ is a session's staged
// inline configuration: the daemon writes `_running.<session>.<generation>.inline.yaml`
// into its configs directory, which is the library's networks/ on an installed
// daemon. It is the daemon's working copy, removed when the session stops, not
// a network the operator saved.
func IsSessionSpill(name string) bool {
	return strings.HasPrefix(name, "_running.") && strings.HasSuffix(name, ".inline.yaml")
}
