package scenario

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/deviceclass"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

var profileRoleRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,47}$`)

const (
	minProfileRole  = 2 // as profileRoleRE says
	maxProfileRole  = 48
	maxProfileSpeed = 400_000_000_000
	maxProfileText  = 256
	maxVendorText   = 64
	maxModelText    = 128
	maxInterfaces   = 4096
	maxInterfaceMTU = 1_000_000
)

// ValidateCustomProfile checks fields that enter the authoring catalog.
func ValidateCustomProfile(profile DeviceProfile) error {
	if err := validateProfileIdentity(profile); err != nil {
		return err
	}
	if err := validateProfileInterfaces(profile); err != nil {
		return err
	}
	if !validProfileWalk(profile.WalkName) {
		return fmt.Errorf("%w: walk name must reference a captured walk", ErrInvalidProfile)
	}
	if profile.Source != customSource {
		return fmt.Errorf("%w: source must be captured", ErrInvalidProfile)
	}
	return nil
}

func validateProfileIdentity(profile DeviceProfile) error {
	if !profileRoleRE.MatchString(profile.Role) {
		return i18n.FoundProfileRoleCharacters.Err(ErrInvalidProfile,
			apierr.Values{"min": minProfileRole, "max": maxProfileRole})
	}
	if !validProfileDeviceType(profile.DeviceType) {
		return i18n.FoundProfileTypeUnknown.Err(ErrInvalidProfile, apierr.Values{"type": profile.DeviceType})
	}
	for _, text := range []struct {
		field, value string
		max          int
	}{
		{"vendor", profile.Vendor, maxVendorText},
		{"model", profile.Model, maxModelText},
		{"platform", profile.Platform, maxProfileText},
	} {
		if !validProfileText(text.value, text.max) {
			return i18n.FoundProfileTextLength.Err(ErrInvalidProfile,
				apierr.Values{"field": text.field, "max": text.max})
		}
	}
	if len(profile.Software) > maxProfileText {
		return i18n.FoundProfileSoftwareTooLong.Err(ErrInvalidProfile, apierr.Values{"max": maxProfileText})
	}
	if len(profile.SysObjectID) > maxProfileText {
		return fmt.Errorf("%w: sysObjectId is too long", ErrInvalidProfile)
	}
	return nil
}

func validateProfileInterfaces(profile DeviceProfile) error {
	if profile.InterfaceCount > maxInterfaces || len(profile.Interfaces) > maxInterfaces {
		return i18n.FoundProfileTooManyInterfaces.Err(ErrInvalidProfile, apierr.Values{"max": maxInterfaces})
	}
	if profile.InterfaceCount < 0 ||
		len(profile.Interfaces) > 0 && len(profile.Interfaces) != profile.InterfaceCount {
		return fmt.Errorf("%w: interface inventory does not match interface count", ErrInvalidProfile)
	}
	for index, iface := range profile.Interfaces {
		if !validProfileInterface(iface) {
			return i18n.FoundProfileInterfaceInvalid.Err(ErrInvalidProfile, apierr.Values{"number": index + 1})
		}
	}
	return nil
}

func validProfileInterface(iface ProfileInterface) bool {
	return validProfileText(iface.Name, maxModelText) && validProfileInterfaceType(iface.Type) &&
		iface.MTU >= 0 && iface.MTU <= maxInterfaceMTU && iface.Speed >= 0 && iface.Speed <= maxProfileSpeed
}

func validProfileInterfaceType(value string) bool {
	switch value {
	case "ethernet", "ieee80211", "l2vlan", "l3ipvlan", "loopback", "tunnel", "other":
		return true
	default:
		return false
	}
}

func validProfileWalk(name string) bool {
	return strings.HasPrefix(name, "captured/") && strings.HasSuffix(name, ".walk") &&
		!strings.Contains(name, "..") && !strings.Contains(name, `\`)
}

// validProfileDeviceType reports whether a walk profile may claim this device
// type. It is deliberately a subset of the schema vocabulary — a profile
// describes a captured device, and nothing has ever captured a `layer3-switch`
// or an `iot` into one. Parsing through deviceclass means the subset is
// expressed in the same vocabulary as everything else rather than a fourth
// list of spellings.
func validProfileDeviceType(deviceType string) bool {
	switch deviceclass.Parse(deviceType) {
	case deviceclass.Switch, deviceclass.Router, deviceclass.Firewall,
		deviceclass.AccessPoint, deviceclass.Host, deviceclass.Server,
		deviceclass.VoipPhone, deviceclass.Printer:
		return true
	case deviceclass.AP, deviceclass.Layer3Switch, deviceclass.Workstation,
		deviceclass.IoT, deviceclass.Unknown:
		return false
	default:
		return false
	}
}

func validProfileText(value string, maxLength int) bool {
	return value != "" && strings.TrimSpace(value) == value && len(value) <= maxLength
}
