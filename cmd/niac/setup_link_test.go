package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/spf13/cobra"
)

// The installer verbs pass their flags to roots and turn its result into the
// exit-code contract the packages key on.
func TestSetupInstallerVerbs(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"link help", []string{"setup", "link", "-h"}, setupcode.ExitOK},
		{"link stray argument", []string{"setup", "link", "now"}, setupcode.ExitUsage},
		{"reset stray argument", []string{"setup", "reset", "now"}, setupcode.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := &cobra.Command{Use: "niac", SilenceUsage: true, SilenceErrors: true}
			addSetupCommand(root)
			root.SetArgs(tc.args)
			var out bytes.Buffer
			root.SetOut(&out)
			err := root.Execute()
			code := setupcode.ExitOK
			if coded, ok := errors.AsType[codedError](err); ok {
				code = coded.code
			} else if err != nil {
				code = setupcode.ExitFailed
			}
			if code != tc.code {
				t.Fatalf("exit %d (%v); want %d", code, err, tc.code)
			}
		})
	}
}
