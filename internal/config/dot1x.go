package config

import (
	"fmt"
	"net/netip"
	"slices"
	"unicode/utf8"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// Dot1XConfig is an 802.1X authenticator on Ports. SharedSecret is what this
// switch believes it shares with Server, which may be wrong on purpose.
type Dot1XConfig struct {
	Enabled      bool
	Ports        []string
	Server       string
	SharedSecret string
}

// RADIUSConfig is a RADIUS server. PEAP is offered always, EAP-MD5 only when
// AllowMD5 is set.
type RADIUSConfig struct {
	Enabled  bool
	AllowMD5 bool
	Clients  []RADIUSClient
	Users    []RADIUSUser
}

// RADIUSClient is one switch a RADIUS server answers.
type RADIUSClient struct {
	Address      string
	SharedSecret string
}

// RADIUSUser is one account that can sign in.
type RADIUSUser struct {
	Username string
	Password string
}

const (
	// maxUsernameLength is what one User-Name attribute holds (RFC 2865).
	maxUsernameLength = 253
	// maxPasswordCharacters is MS-CHAP-V2's limit (RFC 2759 section 8.1).
	maxPasswordCharacters = 256
)

func parseDot1XConfig(source *converter.Dot1XConfig) *Dot1XConfig {
	if source == nil {
		return nil
	}
	cfg := Dot1XConfig(*source)
	cfg.Ports = slices.Clone(source.Ports)
	return &cfg
}

func dot1XToYAML(cfg *Dot1XConfig) *converter.Dot1XConfig {
	if cfg == nil {
		return nil
	}
	out := converter.Dot1XConfig(*cfg)
	out.Ports = slices.Clone(cfg.Ports)
	return &out
}

func parseRADIUSConfig(source *converter.RADIUSConfig) *RADIUSConfig {
	if source == nil {
		return nil
	}
	cfg := &RADIUSConfig{Enabled: source.Enabled, AllowMD5: source.AllowMD5}
	for _, client := range source.Clients {
		cfg.Clients = append(cfg.Clients, RADIUSClient(client))
	}
	for _, user := range source.Users {
		cfg.Users = append(cfg.Users, RADIUSUser(user))
	}
	return cfg
}

func radiusToYAML(cfg *RADIUSConfig) *converter.RADIUSConfig {
	if cfg == nil {
		return nil
	}
	out := &converter.RADIUSConfig{Enabled: cfg.Enabled, AllowMD5: cfg.AllowMD5}
	for _, client := range cfg.Clients {
		out.Clients = append(out.Clients, converter.RADIUSClient(client))
	}
	for _, user := range cfg.Users {
		out.Users = append(out.Users, converter.RADIUSUser(user))
	}
	return out
}

// validateDot1X requires ports the device has and a server to ask. Whether the
// server answers and the secrets match is left open: both are conditions a
// scenario can be about.
func (v *Validator) validateDot1X(device *Device, prefix string) {
	dot1x := device.Dot1XConfig
	if dot1x == nil || !dot1x.Enabled {
		return
	}
	v.addWarning(prefix+".dot1x.enabled", "802.1X has no effect yet: the ports let every client on")
	if len(dot1x.Ports) == 0 {
		v.addError(prefix+".dot1x.ports", i18n.FoundDot1XPortsMissing, nil)
	}
	for index, port := range dot1x.Ports {
		path := fmt.Sprintf("%s.dot1x.ports[%d]", prefix, index)
		if !slices.ContainsFunc(device.Interfaces, func(iface Interface) bool { return iface.Name == port }) {
			v.addError(path, i18n.FoundDot1XPortUnknown, apierr.Values{"port": port})
		}
		if slices.Contains(dot1x.Ports[:index], port) {
			v.addError(path, i18n.FoundDot1XPortTwice, apierr.Values{"port": port})
		}
	}
	if !validIPv4(dot1x.Server) {
		v.addError(prefix+".dot1x.server", i18n.FoundDot1XServerMissing, nil)
	}
	if dot1x.SharedSecret == "" {
		v.addError(prefix+".dot1x.shared_secret", i18n.FoundDot1XSecretMissing, nil)
	}
}

// validateRADIUS requires clients and users that can be told apart.
func (v *Validator) validateRADIUS(device *Device, prefix string) {
	radius := device.RADIUSConfig
	if radius == nil || !radius.Enabled {
		return
	}
	v.addWarning(prefix+".radius.enabled", "the RADIUS server has no effect yet: nothing answers on UDP 1812 and 1813")
	if len(radius.Clients) == 0 {
		v.addError(prefix+".radius.clients", i18n.FoundRADIUSClientsMissing, nil)
	}
	addresses := make(map[string]bool, len(radius.Clients))
	for index, client := range radius.Clients {
		path := fmt.Sprintf("%s.radius.clients[%d]", prefix, index)
		if !validIPv4(client.Address) {
			v.addError(path+".address", i18n.FoundRADIUSClientAddressMissing, nil)
		}
		if client.SharedSecret == "" {
			v.addError(path+".shared_secret", i18n.FoundRADIUSClientSecretMissing, nil)
		}
		if addresses[client.Address] {
			v.addError(path+".address", i18n.FoundRADIUSClientTwice, apierr.Values{"address": client.Address})
		}
		addresses[client.Address] = true
	}
	names := make(map[string]bool, len(radius.Users))
	for index, user := range radius.Users {
		path := fmt.Sprintf("%s.radius.users[%d]", prefix, index)
		if user.Username == "" || len(user.Username) > maxUsernameLength {
			v.addError(path+".username", i18n.FoundRADIUSUsernameLength, nil)
		}
		if user.Password == "" || utf8.RuneCountInString(user.Password) > maxPasswordCharacters {
			v.addError(path+".password", i18n.FoundRADIUSLoginLength, nil)
		}
		if names[user.Username] {
			v.addError(path+".username", i18n.FoundRADIUSUsernameTwice, nil)
		}
		names[user.Username] = true
	}
}

func validIPv4(text string) bool {
	address, err := netip.ParseAddr(text)
	return err == nil && address.Is4()
}
