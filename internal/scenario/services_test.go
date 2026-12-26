package scenario_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// A pack device opens the ports the real product has and announces a web page
// only if it serves one.
func testPacksOpenTheirDevicesRealPorts(t *testing.T, fixture *packFixture) {
	t.Parallel()

	byRole := map[string][]string{
		"ip-camera": {"https", "rtsp"}, "hypervisor": {"https"}, "storage-array": {"https"}, "controller": {"https"},
	}
	byName := map[string][]string{"FILE01": {"smb"}, "OPC01": {"opcua"}}
	for _, pack := range scenario.Packs() {
		cfg := fixture.configByID(t, pack.ID)
		for index := range cfg.Devices {
			device := &cfg.Devices[index]
			want := byRole[device.Properties["role"]]
			if named, found := byName[device.Name[strings.LastIndex(device.Name, "-")+1:]]; found {
				want = named
			}
			if !slices.Equal(device.Services, want) {
				t.Errorf("%s: %s opens %v, want %v", pack.ID, device.Name, device.Services, want)
			}
			announced := device.MDNSConfig != nil && slices.ContainsFunc(device.MDNSConfig.Services,
				func(service config.MDNSService) bool { return service.Port == 80 })
			serves := device.HTTPConfig != nil && device.HTTPConfig.Enabled
			if announced && !serves {
				t.Errorf("%s: %s announces a web page and serves none", pack.ID, device.Name)
			}
		}
	}
}
