package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

func putDevice(server *Server, name, ifMatch, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/api/v1/config/devices/"+name, strings.NewReader(body))
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	server.handleDevicesV2(rec, asEditor(req))
	return rec
}

// openRouter1 reads the device as the editor does and returns its ETag.
func openRouter1(t *testing.T, server *Server) string {
	t.Helper()
	rec := httptest.NewRecorder()
	server.handleDevicesV2(rec, asEditor(httptest.NewRequest(http.MethodGet, "/api/v1/config/devices/router1", nil)))
	var device DeviceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &device); err != nil {
		t.Fatal(err)
	}
	etag := rec.Header().Get("ETag")
	if device.Revision == "" || etag != quoteETag(device.Revision) {
		t.Fatalf("revision %q, ETag %q; want one value", device.Revision, etag)
	}
	return etag
}

// With one device open in two tabs, the second save is refused and writes
// nothing; the first tab goes on from the revision its save answered with.
func TestDeviceSaveFromAnOldCopyIsRefused(t *testing.T) {
	server := newDeviceTestServer(t)
	first, second := openRouter1(t, server), openRouter1(t, server)

	saved := putDevice(server, "router1", first, deviceEdit("router1", "firewall", ""))
	if saved.Code != http.StatusOK {
		t.Fatalf("first save = %d: %s", saved.Code, saved.Body)
	}
	before, err := os.ReadFile(server.configPath())
	if err != nil {
		t.Fatal(err)
	}

	stale := putDevice(server, "router1", second, deviceEdit("router1", "switch", ""))
	assertFailure(t, stale, failureWant{
		http.StatusConflict, apierr.Conflict, "Someone else changed the device", "Reload the device",
	})
	after, err := os.ReadFile(server.configPath())
	if err != nil || string(after) != string(before) {
		t.Errorf("the refused save changed the file (%v)", err)
	}

	next := saved.Header().Get("ETag")
	if next == first || next != openRouter1(t, server) {
		t.Errorf("the save answered ETag %q after %q, and a read gives another", next, first)
	}
	if again := putDevice(server, "router1", next, deviceEdit("router1", "router", "")); again.Code != http.StatusOK {
		t.Errorf("the next save from the first tab = %d: %s", again.Code, again.Body)
	}
}

// Someone working on another device is not in the way, unless the save names the
// whole file's revision, as the Configuration page does.
func TestDeviceSaveAfterAnotherDeviceChanged(t *testing.T) {
	server := newDeviceTestServer(t)
	opened := openRouter1(t, server)
	document, _, err := server.readConfigDocument()
	if err != nil {
		t.Fatal(err)
	}
	other := putDevice(server, "switch1", anyRevision, deviceEdit("switch1", "firewall", ""))
	if other.Code != http.StatusOK {
		t.Fatalf("save of the other device = %d: %s", other.Code, other.Body)
	}

	edit := deviceEdit("router1", "switch", "")
	if rec := putDevice(server, "router1", quoteETag(document.Revision), edit); rec.Code != http.StatusConflict {
		t.Errorf("save against the old file = %d, want 409", rec.Code)
	}
	if rec := putDevice(server, "router1", opened, edit); rec.Code != http.StatusOK {
		t.Errorf("save against the unchanged device = %d: %s", rec.Code, rec.Body)
	}
	if document, _, err = server.readConfigDocument(); err != nil {
		t.Fatal(err)
	}
	edit = deviceEdit("router1", "router", "")
	if rec := putDevice(server, "router1", quoteETag(document.Revision), edit); rec.Code != http.StatusOK {
		t.Errorf("save against the current file = %d: %s", rec.Code, rec.Body)
	}
}

func TestDeviceSaveNeedsARevision(t *testing.T) {
	rec := putDevice(newDeviceTestServer(t), "router1", "", deviceEdit("router1", "switch", ""))
	assertFailure(t, rec, failureWant{
		http.StatusBadRequest, apierr.InvalidInput, "If-Match header is missing", "Reload the device",
	})
}
