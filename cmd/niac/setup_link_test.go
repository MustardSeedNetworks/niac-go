package main

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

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

func TestWaitForDaemonCert(t *testing.T) {
	for _, tc := range []struct {
		name       string
		wait       time.Duration
		foundAfter int // finds before the certificate appears; -1 never
		wantSleeps int
	}{
		{"no wait", 0, -1, 0},
		{"already there", time.Minute, 0, 0},
		{"appears", time.Minute, 3, 3},
		{"never appears", 2 * time.Second, -1, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			finds, sleeps := 0, 0
			find := func() (daemonCert, error) {
				finds++
				if tc.foundAfter >= 0 && finds > tc.foundAfter {
					return daemonCert{}, nil
				}
				return daemonCert{}, errNoDaemonCert
			}
			sleep := func(context.Context, time.Duration) error { sleeps++; return nil }
			if err := waitForDaemonCert(t.Context(), tc.wait, find, sleep); err != nil {
				t.Fatal(err)
			}
			if sleeps != tc.wantSleeps {
				t.Fatalf("slept %d times; want %d", sleeps, tc.wantSleeps)
			}
		})
	}
}
