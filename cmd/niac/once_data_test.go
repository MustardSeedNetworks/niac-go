// SPDX-License-Identifier: BUSL-1.1

package main

import "testing"

func TestCommandAsCanBePasted(t *testing.T) {
	args := []string{"niac", "daemon", "--once", "eth0", "my lab.yaml", "--session-id", "it's"}
	const pasted = `niac daemon --once eth0 'my lab.yaml' --session-id 'it'\''s'`
	for _, tc := range []struct{ name, account, caller, root, want string }{
		{"the service's data", "niac", "kim", "", "sudo -u niac "},
		{"a named library", "niac", "kim", "/srv/lib", "sudo -u niac NIAC_LIBRARY_ROOT=/srv/lib "},
		{"the caller's home", "kim", "kim", "", "sudo -H "},
		{"the caller's named library", "kim", "kim", "/srv/lib", "sudo -u kim NIAC_LIBRARY_ROOT=/srv/lib "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := commandAs(tc.account, tc.caller, tc.root, args); got != tc.want+pasted {
				t.Errorf("commandAs = %s\nwant        %s", got, tc.want+pasted)
			}
		})
	}
}
