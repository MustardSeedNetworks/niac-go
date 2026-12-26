package config

import (
	"net"
	"slices"
	"strings"
	"testing"
)

func validatedPaths(device Device) []string {
	device.Name, device.Type = "sw1", "switch"
	device.MACAddress = net.HardwareAddr{0x02, 0, 0, 0, 0, 1}
	device.IPAddresses = []net.IP{net.ParseIP("192.0.2.1")}
	device.Interfaces = []Interface{{Name: "Gi1"}, {Name: "Gi2"}}
	result := NewValidator("test.yaml").Validate(&Config{Devices: []Device{device}})
	var paths []string
	for _, failure := range result.Errors {
		paths = append(paths, strings.TrimPrefix(failure.Field, "devices[0]."))
	}
	return paths
}

func TestValidateDot1X(t *testing.T) {
	for name, test := range map[string]struct {
		dot1x *Dot1XConfig
		want  []string
	}{
		"absent":   {},
		"disabled": {dot1x: &Dot1XConfig{}},
		"complete": {dot1x: &Dot1XConfig{Enabled: true, Ports: []string{"Gi1", "Gi2"}, Server: "192.0.2.9", SharedSecret: "s"}},
		"empty": {
			dot1x: &Dot1XConfig{Enabled: true},
			want:  []string{"dot1x.ports", "dot1x.server", "dot1x.shared_secret"},
		},
		"bad ports and server": {
			dot1x: &Dot1XConfig{Enabled: true, Ports: []string{"Gi1", "Gi1", "Gi9"}, Server: "2001:db8::1", SharedSecret: "s"},
			want:  []string{"dot1x.ports[1]", "dot1x.ports[2]", "dot1x.server"},
		},
	} {
		if got := validatedPaths(Device{Dot1XConfig: test.dot1x}); !slices.Equal(got, test.want) {
			t.Errorf("%s: errors at %v, want %v", name, got, test.want)
		}
	}
}

func TestValidateRADIUS(t *testing.T) {
	client := RADIUSClient{Address: "192.0.2.1", SharedSecret: "s"}
	for name, test := range map[string]struct {
		radius *RADIUSConfig
		want   []string
	}{
		"disabled": {radius: &RADIUSConfig{}},
		"longest password": {radius: &RADIUSConfig{
			Enabled: true, Clients: []RADIUSClient{client}, Users: []RADIUSUser{{"a", strings.Repeat("é", 256)}},
		}},
		"no client": {radius: &RADIUSConfig{Enabled: true}, want: []string{"radius.clients"}},
		"bad clients": {
			radius: &RADIUSConfig{Enabled: true, Clients: []RADIUSClient{client, client, {Address: "sw1"}}},
			want:   []string{"radius.clients[1].address", "radius.clients[2].address", "radius.clients[2].shared_secret"},
		},
		"bad users": {
			radius: &RADIUSConfig{Enabled: true, Clients: []RADIUSClient{client}, Users: []RADIUSUser{
				{"a", "p"}, {"a", "p"}, {"", ""}, {strings.Repeat("a", 254), strings.Repeat("p", 257)},
			}},
			want: []string{
				"radius.users[1].username", "radius.users[2].username", "radius.users[2].password",
				"radius.users[3].username", "radius.users[3].password",
			},
		},
	} {
		if got := validatedPaths(Device{RADIUSConfig: test.radius}); !slices.Equal(got, test.want) {
			t.Errorf("%s: errors at %v, want %v", name, got, test.want)
		}
	}
}

// Until ports ask for a sign-in, a scenario that turns it on must say so.
func TestSignInSettingsSayThatTheyHaveNoEffectYet(t *testing.T) {
	cfg := &Config{Devices: []Device{{
		Dot1XConfig:  &Dot1XConfig{Enabled: true},
		RADIUSConfig: &RADIUSConfig{Enabled: true},
	}, {Dot1XConfig: &Dot1XConfig{}, RADIUSConfig: &RADIUSConfig{}}}}
	var fields []string
	for _, warning := range NewValidator("test.yaml").Validate(cfg).Warnings {
		if strings.Contains(warning.Message, "no effect yet") {
			fields = append(fields, warning.Field)
		}
	}
	if want := []string{"devices[0].dot1x.enabled", "devices[0].radius.enabled"}; !slices.Equal(fields, want) {
		t.Errorf("warnings at %v, want %v", fields, want)
	}
}
