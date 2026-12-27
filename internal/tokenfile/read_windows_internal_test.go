//go:build windows

package tokenfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

const tokenBody = `{"format":1,"tokens":[{"name":"rw","sha256":"` +
	`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","scope":"read-write"}]}`

func currentUserSID(t testing.TB) string {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatalf("read process token user: %v", err)
	}
	return user.User.Sid.String()
}

// trustedOptions trusts the account running the tests: a temporary directory
// belongs to that account, not to SYSTEM or Administrators.
func trustedOptions(t testing.TB) securedir.Options {
	return securedir.Options{ExtraTrustedSIDs: []string{currentUserSID(t)}}
}

func loadTokens(t *testing.T, path string) (File, error) {
	t.Helper()
	raw, err := readPrivateFile(path, trustedOptions(t))
	if err != nil {
		return File{}, err
	}
	return ParseFile(raw)
}

// setDACL replaces the file's DACL with a protected one written in SDDL.
func setDACL(t *testing.T, path, sddl string) {
	t.Helper()
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatalf("parse %q: %v", sddl, err)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		t.Fatalf("read DACL of %q: %v", sddl, err)
	}
	err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	if err != nil {
		t.Fatalf("set DACL on %s: %v", path, err)
	}
}

func TestLoadTokenFileAcceptsPrivateFileOnWindows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := securedir.WriteFile(path, []byte(tokenBody), trustedOptions(t)); err != nil {
		t.Fatal(err)
	}

	file, err := loadTokens(t, path)
	if err != nil {
		t.Fatalf("loadTokens refused a private file: %v", err)
	}
	if tokens := file.Accepted(); len(tokens) != 1 || tokens[0].Scope != "read-write" {
		t.Fatalf("file = %+v", file)
	}
}

func TestLoadTokenFileRefusesUserWritableFileOnWindows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := securedir.WriteFile(path, []byte(tokenBody), trustedOptions(t)); err != nil {
		t.Fatal(err)
	}
	setDACL(t, path, "D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;"+currentUserSID(t)+")(A;;FW;;;BU)")

	_, err := loadTokens(t, path)
	if !errors.Is(err, securedir.ErrUnsafeAccess) {
		t.Fatalf("loadTokens of a Users-writable file = %v, want ErrUnsafeAccess", err)
	}
}

// Replacing the file keeps an access list the operator narrowed, and waits for
// a daemon that is reading it.
func TestReplaceFileKeepsTheAccessListOnWindows(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "tokens.json")
	if err := securedir.WriteFile(path, []byte(tokenBody), trustedOptions(t)); err != nil {
		t.Fatal(err)
	}
	setDACL(t, path, "D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;"+currentUserSID(t)+")")
	accessList := func() string {
		t.Helper()
		held, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return held.String()
	}
	before := accessList()
	dir, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	reader, err := securedir.OpenFile(path, os.O_RDONLY, trustedOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, func() { _ = reader.Close() })

	if err = replaceFile(dir, "tokens.json", []byte(`{"format":1,"tokens":[]}`), false); err != nil {
		t.Fatal(err)
	}
	if after := accessList(); after != before {
		t.Errorf("access list = %s, want %s", after, before)
	}
	if file, loadErr := loadTokens(t, path); loadErr != nil || len(file.Tokens) != 0 {
		t.Errorf("file = %+v, %v", file, loadErr)
	}
}
