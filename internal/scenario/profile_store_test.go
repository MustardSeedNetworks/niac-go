package scenario_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

func TestCustomProfileStoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	profile := scenario.DeviceProfile{
		Role: "captured-access", DeviceType: "switch", Vendor: "cisco", Model: "Catalyst 9300",
		Platform: "Cisco IOS XE", Software: "17.15", SysObjectID: "1.3.6.1.4.1.9.1.2584",
		WalkName: "captured/captured-access.walk", InterfaceCount: 48,
		SupportedSNMPData: []string{"interfaces", "system"}, Source: "captured",
	}
	if err := scenario.SaveCustomProfile(root, profile); err != nil {
		t.Fatalf("SaveCustomProfile() error = %v", err)
	}
	profiles, err := scenario.CustomProfiles(root)
	if err != nil {
		t.Fatalf("CustomProfiles() error = %v", err)
	}
	if len(profiles.Profiles) != 1 || len(profiles.Unread) != 0 ||
		profiles.Profiles[0].Role != profile.Role || profiles.Profiles[0].InterfaceCount != 48 {
		t.Fatalf("CustomProfiles() = %+v", profiles)
	}
	info, err := os.Stat(filepath.Join(root, "profiles", "captured-access.json"))
	if err != nil {
		t.Fatalf("stat saved profile: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("profile mode = %o, want 600", info.Mode().Perm())
	}
	if err = scenario.SaveCustomProfile(root, profile); !errors.Is(err, scenario.ErrProfileExists) {
		t.Fatalf("duplicate error = %v, want ErrProfileExists", err)
	}
}

func TestSaveCustomProfileRejectsUnsafeAndBuiltInRoles(t *testing.T) {
	base := scenario.DeviceProfile{
		Role: "captured-switch", DeviceType: "switch", Vendor: "generic", Model: "Switch",
		Platform: "Network switch", WalkName: "captured/switch.walk", Source: "captured",
	}
	for _, role := range []string{"../escape", "access", "UPPER"} {
		profile := base
		profile.Role = role
		err := scenario.SaveCustomProfile(t.TempDir(), profile)
		if role == "access" {
			if !errors.Is(err, scenario.ErrProfileExists) {
				t.Errorf("role %q error = %v, want ErrProfileExists", role, err)
			}
		} else if !errors.Is(err, scenario.ErrInvalidProfile) {
			t.Errorf("role %q error = %v, want ErrInvalidProfile", role, err)
		}
	}
}

func TestSaveCustomProfileRejectsSymlinkedProfileDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "profiles")); err != nil {
		t.Fatalf("create profile directory symlink: %v", err)
	}
	profile := scenario.DeviceProfile{
		Role: "captured-switch", DeviceType: "switch", Vendor: "generic", Model: "Switch",
		Platform: "Network switch", WalkName: "captured/switch.walk", Source: "captured",
	}
	if err := scenario.SaveCustomProfile(root, profile); err == nil {
		t.Fatal("SaveCustomProfile() error = nil, want symlink rejection")
	}
	if _, err := os.Stat(filepath.Join(outside, "captured-switch.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside profile error = %v, want os.ErrNotExist", err)
	}
}

func TestSaveCustomProfileRejectsUnknownDeviceType(t *testing.T) {
	profile := scenario.DeviceProfile{
		Role: "captured-unknown", DeviceType: "made-up", Vendor: "generic", Model: "Device",
		Platform: "Network device", WalkName: "captured/device.walk", Source: "captured",
	}
	if err := scenario.SaveCustomProfile(t.TempDir(), profile); !errors.Is(
		err,
		scenario.ErrInvalidProfile,
	) {
		t.Fatalf("SaveCustomProfile() error = %v, want ErrInvalidProfile", err)
	}
}

func TestSaveCustomProfileRejectsInterfaceOutsideDraftSchema(t *testing.T) {
	profile := scenario.DeviceProfile{
		Role: "captured-switch", DeviceType: "switch", Vendor: "generic", Model: "Switch",
		Platform: "Network switch", WalkName: "captured/switch.walk", Source: "captured",
		InterfaceCount: 1,
		Interfaces:     []scenario.ProfileInterface{{Name: "eth0", Type: "unsupported", MTU: 1500}},
	}
	if err := scenario.SaveCustomProfile(t.TempDir(), profile); !errors.Is(
		err,
		scenario.ErrInvalidProfile,
	) {
		t.Fatalf("SaveCustomProfile() error = %v, want ErrInvalidProfile", err)
	}
}

// One file that cannot be used costs that profile, and not the list.
func TestCustomProfilesLeavesOutWhatItCannotUse(t *testing.T) {
	root := t.TempDir()
	profile := scenario.DeviceProfile{
		Role: "captured-access", DeviceType: "switch", Vendor: "cisco", Model: "Catalyst 9300",
		Platform: "Cisco IOS XE", Software: "17.15", SysObjectID: "1.3.6.1.4.1.9.1.2584",
		WalkName: "captured/captured-access.walk", InterfaceCount: 48,
		SupportedSNMPData: []string{"interfaces", "system"}, Source: "captured",
	}
	if err := scenario.SaveCustomProfile(root, profile); err != nil {
		t.Fatal(err)
	}
	refused := map[string]string{
		"damaged": `{"format":1,`, "empty": "", "invalid": `{"format":1,"role":"../x"}`,
		"later": `{"format":2,"roles":[]}`, "no-number": `{"role":"no-number"}`,
	}
	want := make([]string, 0, len(refused))
	for role, content := range refused {
		want = append(want, scenario.ProfileFile(role))
		if err := os.WriteFile(filepath.Join(root, scenario.ProfileFile(role)), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(want)

	got, err := scenario.CustomProfiles(root)
	if err != nil || len(got.Profiles) != 1 || got.Profiles[0].Role != profile.Role || !slices.Equal(got.Unread, want) {
		t.Errorf("CustomProfiles() = %+v, %v; want %s, and %v left out", got, err, profile.Role, want)
	}
	profile.Role = "later"
	if err = scenario.SaveCustomProfile(root, profile); !errors.Is(err, scenario.ErrProfileExists) {
		t.Errorf("a save over a refused profile = %v", err)
	}
	for role, content := range refused {
		if now, readErr := os.ReadFile(
			filepath.Join(root, scenario.ProfileFile(role)),
		); readErr != nil ||
			string(now) != content {
			t.Errorf("%s is now %q, %v", role, now, readErr)
		}
	}
}
