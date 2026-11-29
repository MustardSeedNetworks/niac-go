package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/instance"
	"github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

func runSetupCmd(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "niac"}
	addSetupCommand(root)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(append([]string{"setup"}, args...))
	err := root.Execute()
	return out.String(), err
}

func storedAccount(t *testing.T, dataDir string) credstore.Account {
	t.Helper()
	canonical, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := credstore.Open(account.DirsUnder(canonical).Store, credstore.Options{})
	if err != nil {
		t.Fatal(err)
	}
	acct, err := store.Account()
	if err != nil {
		t.Fatal(err)
	}
	return acct
}

func TestSetupCommand(t *testing.T) {
	password.UseTestCost()
	const good = "correct horse battery staple 42"
	tests := []struct {
		name    string
		stdin   string
		args    []string
		wantErr string
		check   func(t *testing.T, dir, out string)
	}{
		{
			name: "generated password is printed once and stored",
			args: []string{"--generate-password"},
			check: func(t *testing.T, dir, out string) {
				_, printed, ok := strings.Cut(out, "store it now): ")
				if !ok {
					t.Fatalf("no password in output: %q", out)
				}
				acct := storedAccount(t, dir)
				if acct.Username != account.DefaultUsername {
					t.Errorf("username = %q", acct.Username)
				}
				if matched, err := password.Verify(acct.PasswordHash, strings.TrimSpace(printed)); err != nil || !matched {
					t.Errorf("printed password does not match the stored hash: %v", err)
				}
			},
		},
		{
			name:  "password from stdin with a username",
			stdin: good + "\n",
			args:  []string{"--password-stdin", "--username", "ops"},
			check: func(t *testing.T, dir, out string) {
				if strings.Contains(out, good) {
					t.Error("a supplied password was echoed")
				}
				acct := storedAccount(t, dir)
				if matched, err := password.Verify(acct.PasswordHash, good); acct.Username != "ops" || err != nil || !matched {
					t.Errorf("stored %q, match %v, %v", acct.Username, matched, err)
				}
			},
		},
		{name: "weak password", stdin: "short\n", args: []string{"--password-stdin"}, wantErr: "too short"},
		{name: "empty stdin", stdin: "", args: []string{"--password-stdin"}, wantErr: "no password"},
		{name: "bad username", args: []string{"--generate-password", "--username", "a b"}, wantErr: "username"},
		{name: "no source", args: nil, wantErr: "at least one of the flags"},
		{name: "both sources", args: []string{"--generate-password", "--password-stdin"}, wantErr: "none of the others"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			out, err := runSetupCmd(t, tt.stdin, append(tt.args, "--data-dir", dir)...)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("setup: %v (%s)", err, out)
			}
			tt.check(t, dir, out)
		})
	}
}

func TestSetupCommandRefusesAClaimedDaemon(t *testing.T) {
	password.UseTestCost()
	dir := t.TempDir()
	if _, err := runSetupCmd(t, "", "--generate-password", "--data-dir", dir); err != nil {
		t.Fatal(err)
	}
	_, err := runSetupCmd(t, "", "--generate-password", "--data-dir", dir)
	if !errors.Is(err, account.ErrClaimed) {
		t.Fatalf("second setup = %v, want ErrClaimed", err)
	}
}

func TestSetupCommandRefusesWhileTheDaemonRuns(t *testing.T) {
	password.UseTestCost()
	dir := t.TempDir()
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := instance.Acquire(canonical)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Release() })
	_, err = runSetupCmd(t, "", "--generate-password", "--data-dir", dir)
	if err == nil || !strings.Contains(err.Error(), "stop the daemon") {
		t.Fatalf("setup under a held lock = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(canonical, "auth")); statErr == nil {
		t.Error("setup wrote a credential store while the daemon held the lock")
	}
}
