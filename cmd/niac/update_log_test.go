// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"io"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// What an undone update keeps of the log. The lines are from real starts, good and
// bad; those with a value in braces were made up.
func TestUndoneUpdateLogLines(t *testing.T) {
	cli := updateCLI(io.Discard, versionInfo{}, t.TempDir(), securedir.Options{})
	// Put together here, so that no scanner takes one for a real secret.
	random := strings.Repeat("q7Xv2LmP", 4)
	values := map[string]string{
		"{code}":    strings.Join([]string{"7KQ4M", "X2WRT", "9HNBC", "P5VDE"}, "-"),
		"{session}": "eyJ" + random + ".eyJ" + random + "." + random,
		"{random}":  random,
		"{plain}":   "planted",
	}
	for _, tc := range []struct{ line, want string }{
		{"Starting NIAC Daemon v0.161.0", "Starting NIAC Daemon v0.161.0"},
		{"Loaded 3 attachment policies from /etc/niac/attachment-policy.conf", "Loaded 3 attachment policies from /etc/niac/attachment-policy.conf"},
		{"✓ ✓ Daemon started successfully", "✓ ✓ Daemon started successfully"},
		{"Web UI will be available at https://127.0.0.1:8445", "Web UI will be available at https://127.0.0.1:8445"},
		{`time=2026-12-24T09:05:27.807Z level=INFO msg="[API] Content library opened" root=/var/lib/niac/.niac/library`, `time=2026-12-24T09:05:27.807Z level=INFO msg="[API] Content library opened" root=/var/lib/niac/.niac/library`},
		{`time=2026-12-24T09:05:27.807Z level=WARN msg="requested port is in use, bound fallback port instead" requested=8445 bound=8446`, `time=2026-12-24T09:05:27.807Z level=WARN msg="requested port is in use, bound fallback port instead" requested=8445 bound=8446`},
		{"failed to create daemon: open storage: failed to open database: file size too small 10000", "failed to create daemon: open storage: failed to open database: file size too small 10000"},
		{"community {plain} refused", "community [REDACTED] refused"},
		{"time=2026-12-24T09:05:27.807Z level=INFO msg=\"Setup pending: enter the setup code from this file on the setup page, or run `niac setup`\" event=auth.setup.code_issued path=/var/lib/niac/.niac/auth-setup/setup-code", "time=2026-12-24T09:05:27.807Z level=INFO msg=\"Setup pending: enter the setup code [REDACTED] this file on the setup page, or run `niac setup`\" event=auth.setup.code_issued path=[REDACTED]"},
		{"the code {code} was refused", "the code [REDACTED] was refused"},
		{"open https://localhost:8443/setup#code={code}", "open https://localhost:8443/[REDACTED]"},
		{"session {session} refused", "session [REDACTED] refused"},
		{"Cookie: niac_session={session}", "Cookie: [REDACTED]"},
		{"api token niac_{random} refused", "api token [REDACTED] refused"},
		{"redirect to https://login.example.com/authorize?login_hint={plain}", "redirect to https://login.example.com/[REDACTED]"},
		{"sign-in of admin@example.com refused", "sign-in of [REDACTED] refused"},
		// Nothing marks this one as a secret, so it stays. Only an administrator is
		// shown the lines, who can read the service's log as well.
		{"auth failed for {plain}", "auth failed for planted"},
	} {
		line := tc.line
		for name, value := range values {
			line = strings.ReplaceAll(line, name, value)
		}
		if got := strings.Join(update.LogLines(cli.Redact, []byte(line)), "|"); got != tc.want {
			t.Errorf("%q\nbecame %q\nwant   %q", line, got, tc.want)
		}
	}
}
