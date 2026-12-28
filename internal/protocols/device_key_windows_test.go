//go:build windows

package protocols

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// On Windows a device key has no mode of its own: the service's data directory
// decides who can read it.
func TestDeviceKeyTakesTheRightsOfTheDataDirectory(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(t.TempDir(), "NiAC")
	if err = securedir.Ensure(data, securedir.Options{ExtraTrustedSIDs: []string{user.User.Sid.String()}}); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(data, deviceCertificateDirectory)
	path := deviceKeyPath(directory, "edge-1", "pem")
	if err = publishDeviceKey(directory, path, []byte("key")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{directory, path} {
		descriptor, readErr := windows.GetNamedSecurityInfo(
			name,
			windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION,
		)
		if readErr != nil {
			t.Fatal(readErr)
		}
		rights := descriptor.String()
		if !strings.Contains(rights, ";;;SY)") {
			t.Errorf("%s: the service has no right in %s", name, rights)
		}
		for _, everyone := range []string{";;;WD)", ";;;BU)", ";;;AU)"} { // Everyone, Users, Authenticated Users
			if strings.Contains(rights, everyone) {
				t.Errorf("%s: open to other accounts: %s", name, rights)
			}
		}
	}
}
