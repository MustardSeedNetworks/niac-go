//go:build windows

package main

import (
	"errors"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// testDirOptions trusts the account running the tests: a temporary directory
// is owned by that account, not by SYSTEM or Administrators.
func testDirOptions(t testing.TB) securedir.Options {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatalf("read process token user: %v", err)
	}
	return securedir.Options{ExtraTrustedSIDs: []string{user.User.Sid.String()}}
}

func TestEnvironmentOfReadsTheServicesSettings(t *testing.T) {
	const service = `SYSTEM\CurrentControlSet\Services\NiACSettingsTest`
	if got := environmentOf(service); got != nil {
		t.Fatalf("settings of a service that is not there = %q", got)
	}
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, service, registry.SET_VALUE)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Skip("only an administrator can make a service's settings")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	t.Cleanup(func() {
		if err = registry.DeleteKey(registry.LOCAL_MACHINE, service); err != nil {
			t.Error(err)
		}
	})
	if got := environmentOf(service); got != nil {
		t.Errorf("settings of a service without any = %q", got)
	}
	want := []string{`NIAC_CERT_DIR=D:\certs`, "NIAC_LISTEN_ADDR=0.0.0.0:8445"}
	if err = key.SetStringsValue("Environment", want); err != nil {
		t.Fatal(err)
	}
	if got := environmentOf(service); !slices.Equal(got, want) {
		t.Errorf("the service's settings = %q, want %q", got, want)
	}
}
