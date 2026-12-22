package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// A device added without its own CDP block advertises the fleet default at once,
// and the saved file still states the default once.
func TestAddedDeviceTakesTheFleetDiscoveryDefault(t *testing.T) {
	server, _ := newTestServer(t)
	server.cfg.Config.DiscoveryProtocols = &config.DiscoveryProtocols{CDP: &config.ProtocolConfig{Enabled: true}}
	var applied *config.Config
	server.cfg.ApplyConfig = func(cfg *config.Config) error {
		applied = cfg
		return nil
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/devices",
		strings.NewReader(`{"hostname":"added","type":"switch","mac":"02:00:00:00:00:77","ip":"192.0.2.77"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.handleDeviceCreate(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}

	added := applied.Devices[len(applied.Devices)-1]
	if added.Name != "added" || added.CDPConfig == nil || !added.CDPConfig.Enabled {
		t.Errorf("device = %s with CDP %+v, want the fleet's", added.Name, added.CDPConfig)
	}
	saved, err := os.ReadFile(server.cfg.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(saved), "cdp:"); got != 1 {
		t.Errorf("the file states CDP %d times, want once:\n%s", got, saved)
	}
}
