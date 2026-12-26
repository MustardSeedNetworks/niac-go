package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// A device read and saved unchanged is the same device. The scenario has every
// block a device can have: a block added to the model fails here until one of
// its devices has it.
func TestDeviceSavedUnchangedKeepsEveryBlock(t *testing.T) {
	t.Setenv("NIAC_SSH_TEST_PASSWORD", "unused")
	server, authored := everyFieldServer(t)

	missing := make(map[string]bool)
	for field := range reflect.TypeFor[converter.Device]().Fields() {
		missing[field.Name] = true
	}
	for index, device := range authored {
		for field, value := range reflect.ValueOf(device).Fields() {
			if !value.IsZero() {
				delete(missing, field.Name)
			}
		}
		want := reflect.ValueOf(server.currentConfig().Devices[index])
		saveUnchanged(t, server, device.Name)
		got := reflect.ValueOf(server.currentConfig().Devices[index])
		for field, value := range want.Fields() {
			if kept := got.FieldByName(field.Name); !reflect.DeepEqual(kept.Interface(), value.Interface()) {
				t.Errorf("saving %s unchanged made %s %+v, want %+v", device.Name, field.Name, kept, value)
			}
		}
	}
	for field := range missing {
		t.Errorf("no device of the scenario has %s, so nothing shows that a save keeps it", field)
	}
}

// everyFieldServer runs the scenario that sets every field, from a copy that
// the server may write to, and returns its devices as they are authored.
func everyFieldServer(t *testing.T) (*Server, []converter.Device) {
	t.Helper()
	directory, fixture := t.TempDir(), filepath.Join("testdata", "every_field")
	source := os.DirFS(filepath.Join("..", "config", fixture))
	if err := os.CopyFS(filepath.Join(directory, fixture), source); err != nil {
		t.Fatal(err)
	}
	document, err := os.ReadFile(filepath.Join(directory, fixture, "routed.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "routed.yaml") // its include_path starts there
	if err = os.WriteFile(path, document, 0o600); err != nil {
		t.Fatal(err)
	}
	var authored converter.Config
	if err = yaml.Unmarshal(document, &authored); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadYAML(path)
	if err != nil {
		t.Fatal(err)
	}
	server := newDeviceTestServer(t)
	server.cfg.Config, server.cfg.ConfigPath, server.cfg.Stack = cfg, path, nil
	return server, authored.Devices
}

func saveUnchanged(t *testing.T, server *Server, name string) {
	t.Helper()
	rec := httptest.NewRecorder()
	server.handleDevicesV2(rec, asEditor(httptest.NewRequest(http.MethodGet, "/api/v1/config/devices/"+name, nil)))
	var opened DeviceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &opened); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(DeviceUpdateRequest{RawYAML: opened.RawYAML})
	if err != nil {
		t.Fatal(err)
	}
	if saved := putDevice(server, name, rec.Header().Get("ETag"), string(body)); saved.Code != http.StatusOK {
		t.Fatalf("saving %s unchanged = %d: %s", name, saved.Code, saved.Body)
	}
}
