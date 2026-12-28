package scenario

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

var (
	// ErrInvalidProfile means a scenario profile failed field validation
	// (see profile_validate.go) before it could be stored.
	ErrInvalidProfile = errors.New("invalid scenario profile")
	// ErrProfileExists means a profile with the same identity is already stored.
	ErrProfileExists = errors.New("scenario profile already exists")
)

const (
	profileDirMode         = 0o700
	profileFileMode        = 0o600
	profileTempRandomBytes = 16
	customSource           = "captured"
	profileFormat          = 2
)

// ProfileFormat numbers the file of a captured profile. A backup of the library holds
// these files, so support.backupFormat goes up with it.
func ProfileFormat() fileformat.Format { return storedfile.Format(profileFormat) }

// ProfileFile is where the captured profile role is kept, as [Captured.Unread] names it.
func ProfileFile(role string) string { return libraryroot.ProfilesDir + "/" + role + ".json" }

// Captured are the captured profiles of a library.
type Captured struct {
	Profiles []DeviceProfile
	// Unread are the files that were left out, as they are named in the library: a later
	// version of NIAC wrote them, or they are damaged. They stay as they are.
	Unread []string
}

// CustomProfiles reads reviewed walk-backed profiles from the library's
// private profile directory. Missing storage is an empty catalog.
func CustomProfiles(libraryRoot string) (Captured, error) {
	dir := filepath.Join(libraryRoot, libraryroot.ProfilesDir)
	dirInfo, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Captured{}, nil
	}
	if err != nil {
		return Captured{}, fmt.Errorf("inspect scenario profile directory: %w", err)
	}
	if dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
		return Captured{}, errors.New("scenario profile directory must be a real directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Captured{}, fmt.Errorf("read scenario profiles: %w", err)
	}

	var captured Captured
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		file := filepath.Join(dir, entry.Name())
		info, statErr := os.Lstat(file)
		if statErr != nil {
			return Captured{}, fmt.Errorf("inspect scenario profile %s: %w", entry.Name(), statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return Captured{}, fmt.Errorf("scenario profile %s must be a regular file", entry.Name())
		}
		content, readErr := os.ReadFile(file)
		if readErr != nil {
			return Captured{}, fmt.Errorf("read scenario profile %s: %w", entry.Name(), readErr)
		}
		var profile DeviceProfile
		if ProfileFormat().Decode(content, &profile) != nil || ValidateCustomProfile(profile) != nil {
			captured.Unread = append(captured.Unread, libraryroot.ProfilesDir+"/"+entry.Name())
			continue
		}
		captured.Profiles = append(captured.Profiles, profile)
	}
	slices.SortFunc(captured.Profiles, func(a, b DeviceProfile) int { return cmp.Compare(a.Role, b.Role) })
	return captured, nil
}

// SaveCustomProfile atomically creates a reviewed walk-backed profile. Roles
// are immutable identifiers and cannot replace built-in or existing profiles.
func SaveCustomProfile(libraryRoot string, profile DeviceProfile) error {
	profile.Source = customSource
	if err := ValidateCustomProfile(profile); err != nil {
		return err
	}
	for _, builtin := range Profiles() {
		if builtin.Role == profile.Role {
			return fmt.Errorf("%w: role %q is built in", ErrProfileExists, profile.Role)
		}
	}

	profiles, err := openProfileRoot(libraryRoot)
	if err != nil {
		return err
	}
	defer func() { _ = profiles.Close() }()

	destination := profile.Role + ".json"
	if _, err = profiles.Lstat(destination); err == nil {
		return fmt.Errorf("%w: role %q", ErrProfileExists, profile.Role)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("inspect scenario profile: %w", err)
	}

	content, err := ProfileFormat().Encode(profile)
	if err != nil {
		return fmt.Errorf("encode scenario profile: %w", err)
	}
	random := make([]byte, profileTempRandomBytes)
	if _, err = rand.Read(random); err != nil {
		return fmt.Errorf("name scenario profile temporary file: %w", err)
	}
	temporaryName := ".profile-" + hex.EncodeToString(random) + ".tmp"
	temporary, err := profiles.OpenFile(
		temporaryName,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		profileFileMode,
	)
	if err != nil {
		return fmt.Errorf("create scenario profile temporary file: %w", err)
	}
	defer func() { _ = profiles.Remove(temporaryName) }()
	_, err = temporary.Write(content)
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write scenario profile: %w", err)
	}
	if err = profiles.Link(temporaryName, destination); errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%w: role %q", ErrProfileExists, profile.Role)
	} else if err != nil {
		return fmt.Errorf("commit scenario profile: %w", err)
	}
	return nil
}

func openProfileRoot(libraryRoot string) (*os.Root, error) {
	if err := os.MkdirAll(libraryRoot, profileDirMode); err != nil {
		return nil, fmt.Errorf("create scenario library directory: %w", err)
	}
	library, err := os.OpenRoot(libraryRoot)
	if err != nil {
		return nil, fmt.Errorf("open scenario library directory: %w", err)
	}
	defer func() { _ = library.Close() }()
	if err = library.MkdirAll(libraryroot.ProfilesDir, profileDirMode); err != nil {
		return nil, fmt.Errorf("create scenario profile directory: %w", err)
	}
	info, err := library.Lstat(libraryroot.ProfilesDir)
	if err != nil {
		return nil, fmt.Errorf("inspect scenario profile directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, errors.New("scenario profile directory must be a real directory")
	}
	profiles, err := library.OpenRoot(libraryroot.ProfilesDir)
	if err != nil {
		return nil, fmt.Errorf("open scenario profile directory: %w", err)
	}
	return profiles, nil
}
