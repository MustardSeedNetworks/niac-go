package protocols_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// A device whose author has written nothing names the simulator, and no version
// of it: with one, every update would look like a change of the device.
func TestDefaultsNameTheSimulatorWithoutAVersion(t *testing.T) {
	cfg, err := config.LoadYAMLBytes([]byte(`devices:
  - name: edge
    type: switch
    mac: "02:00:00:00:00:01"
    lldp: {enabled: true}
    cdp: {enabled: true}
    fdp: {enabled: true}
    http: {enabled: true}
    ftp: {enabled: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	stack := protocols.NewStack(nil, cfg, logging.NewDebugConfig(0))
	device := &cfg.Devices[0]
	bare := &config.Device{Name: "bare", Type: "switch"}
	web := protocols.NewHTTPHandler(stack)
	page := func(path string) string {
		request := &protocols.HTTPRequest{Method: "GET", Path: path, Version: "HTTP/1.1"}
		return strings.TrimPrefix(string(web.GenerateResponse(request, []*config.Device{bare})), "HTTP/1.1")
	}
	version := regexp.MustCompile(`\d+\.\d+`)
	for where, said := range map[string]string{
		"LLDP":                                string(protocols.NewLLDPHandler(stack).BuildLLDPFrame(device)),
		"CDP":                                 string(protocols.NewCDPHandler(stack).BuildCDPFrame(device)),
		"FDP":                                 string(protocols.NewFDPHandler(stack).BuildFDPFrame(device)),
		"HTTP":                                device.HTTPConfig.ServerName,
		"FTP":                                 device.FTPConfig.WelcomeBanner,
		"a page of a device without settings": page("/"),
		"its information":                     page("/api/info"),
	} {
		if !strings.Contains(said, config.SimulatorName) || version.MatchString(said) {
			t.Errorf("%s says %q", where, said)
		}
	}
}
