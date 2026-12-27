package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/securedir/securedirtest"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
)

// The installed service's directory is closed to a user who is no administrator, who
// still sets up a directory of their own.
func TestSetupTrustOfAUserInTheirOwnDirectory(t *testing.T) {
	securedirtest.WithoutAdministratorsRights(t, func() string {
		if os.Getenv(installedEnv) == "" {
			t.Skipf("makes the installed service's directory: set %s on a machine for tests", installedEnv)
		}
		service := libraryroot.WindowsServiceDir()
		if isDir(service) {
			t.Fatalf("NIAC is installed here: %s", service)
		}
		t.Cleanup(func() { _ = os.RemoveAll(service) })
		if err := securedir.Ensure(service, securedir.Options{}); err != nil {
			t.Fatal(err)
		}
		return service
	}, func(service string) {
		if _, err := os.ReadDir(service); err == nil {
			t.Fatal("the user can read the service's directory, so this proves nothing")
		}
		password.UseTestCost()
		own := filepath.Join(userFolder(t), "own")
		if out, err := runSetupCmd(t, "", "--generate-password", "--data-dir", own); err != nil {
			t.Fatalf("setup: %v (%s)", err, out)
		}
		trust, err := setupTrust(own, service, credstore.ProcessTrust)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("trusted beside SYSTEM and Administrators: %q", trust.ExtraTrustedSIDs)
		if len(trust.ExtraTrustedSIDs) == 0 {
			t.Error("the user's own directory counts as the service's")
		}
		if got := accountTrusting(t, own, trust).Username; got != setupcode.DefaultUsername {
			t.Errorf("username = %q", got)
		}
	})
}

// userFolder is a folder in this user's profile. The usual one for temporary files can be
// below a folder for administrators only. It comes before any t.TempDir of the test.
func userFolder(t *testing.T) string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMP", cache)
	return t.TempDir()
}
