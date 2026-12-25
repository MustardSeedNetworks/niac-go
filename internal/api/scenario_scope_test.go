package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

const (
	scopeSecret  = "scope-test-passphrase"
	scopeDevices = "devices:\n  - {name: r1, type: router, mac: \"02:00:00:00:00:01\", ips: [192.0.2.1]"
)

// scopeDocuments are the ways a scenario names a file, each reading path.
func scopeDocuments(path string) map[string]string {
	dir, name := filepath.Split(path)
	return map[string]string{
		"segment config": "segments:\n  - {tag: 200, config: " + path + "}\n",
		"include_path": "include_path: " + filepath.Clean(dir) + "\n" + scopeDevices +
			", snmp_agent: {walk_file: " + name + "}}\n",
		"walk_file":  scopeDevices + ", snmp_agent: {walk_file: " + path + "}}\n",
		"walk_files": scopeDevices + ", snmp_agent: {walk_files: [" + path + "]}}\n",
		"community include": scopeDevices + ", snmp_agent: {community_includes: [{community: lab, walk_file: " +
			path + "}]}}\n",
		"capture": "capture_playbacks: [{file_name: " + path + "}]\n" + scopeDevices + "}\n",
	}
}

// scopeRequests are the handlers that load a scenario a caller sent.
func scopeRequests(t *testing.T, server *Server) map[string]func(document string) *httptest.ResponseRecorder {
	t.Helper()
	send := func(handler http.HandlerFunc, method, target string, body any) *httptest.ResponseRecorder {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, target, strings.NewReader(string(data)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", anyRevision)
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}
	return map[string]func(string) *httptest.ResponseRecorder{
		"merge base": func(document string) *httptest.ResponseRecorder {
			return send(server.handleConfigMerge, http.MethodPost, "/api/v1/config/merge",
				MergeConfigsRequest{Base: document, Overlay: overlayYAML})
		},
		"merge overlay": func(document string) *httptest.ResponseRecorder {
			return send(server.handleConfigMerge, http.MethodPost, "/api/v1/config/merge",
				MergeConfigsRequest{Base: baseYAML, Overlay: document})
		},
		"import": func(document string) *httptest.ResponseRecorder {
			return send(server.handleConfigImport, http.MethodPost, "/api/v1/config/import",
				ConfigImportRequest{Format: "yaml", Content: document})
		},
		"config update": func(document string) *httptest.ResponseRecorder {
			return send(server.handleConfig, http.MethodPut, "/api/v1/config",
				map[string]string{"content": document})
		},
		"network upload": func(document string) *httptest.ResponseRecorder {
			return send(admitted(server.handleLibraryNetworks), http.MethodPost, "/api/v1/library/networks",
				libraryNetworkUploadRequest{Name: "scoped", Content: document})
		},
		"draft": func(document string) *httptest.ResponseRecorder {
			return send(admitted(server.handleLibraryDrafts), http.MethodPost, "/api/v1/library/drafts",
				draftCreateRequest{Name: "scoped", Content: document})
		},
	}
}

func withoutRequestID(body string) string {
	return regexp.MustCompile(`"requestId":"[^"]*",`).ReplaceAllString(body, "")
}

// assertConfined checks the answers for an outside file that exists and for one
// that does not.
func assertConfined(t *testing.T, found, missing *httptest.ResponseRecorder) {
	t.Helper()
	if strings.Contains(found.Body.String(), scopeSecret) {
		t.Error("the response carries the outside file's content")
	}
	if found.Code < http.StatusBadRequest || missing.Code != found.Code {
		t.Fatalf("status = %d for a file that exists, %d for one that does not: %s",
			found.Code, missing.Code, found.Body)
	}
	want := strings.ReplaceAll(withoutRequestID(missing.Body.String()), "absent", "secret")
	if withoutRequestID(found.Body.String()) != want {
		t.Errorf("the refusal tells whether the file exists:\n%s\n%s", found.Body, missing.Body)
	}
}

// A scenario sent to the API names files only in the managed directories, and
// the refusal is the same whether or not the file exists.
func TestCallerScenariosAreConfinedToManagedDirectories(t *testing.T) {
	server, configPath := newTestServer(t)
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server.library = lib

	outside := t.TempDir()
	secret := "devices:\n  - name: private\n    type: router\n    mac: \"02:00:00:00:00:99\"\n" +
		"    ips: [198.51.100.9]\n    snmp_agent: {community: " + scopeSecret + "}\n"
	if err = os.WriteFile(filepath.Join(outside, "secret.yaml"), []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(filepath.Dir(configPath), "link")
	if err = os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unsupported on this platform: %v", err)
	}

	for route, request := range scopeRequests(t, server) {
		for place, directory := range map[string]string{"outside": outside, "link": link} {
			present := scopeDocuments(filepath.Join(directory, "secret.yaml"))
			absent := scopeDocuments(filepath.Join(directory, "absent.yaml"))
			for kind := range present {
				t.Run(route+"/"+kind+"/"+place, func(t *testing.T) {
					assertConfined(t, request(present[kind]), request(absent[kind]))
				})
			}
		}
	}
}

// The device editor stores the walk path the SNMP agent opens, from the raw
// document and from the field-level request alike.
func TestDeviceWalksAreConfinedToManagedDirectories(t *testing.T) {
	walk := filepath.Join(t.TempDir(), "outside.walk")
	if err := os.WriteFile(walk, []byte(precedenceWalkLine), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, body := range map[string]DeviceCreateRequest{
		"walkFile":  {Hostname: "sw9", Type: "switch", SNMPAgent: &SNMPAgentRequest{WalkFile: walk}},
		"walkFiles": {Hostname: "sw9", Type: "switch", SNMPAgent: &SNMPAgentRequest{WalkFiles: []string{walk}}},
		"rawYaml": {Hostname: "sw9", RawYAML: "name: sw9\nmac: \"02:00:00:00:00:09\"\n" +
			"snmp_agent: {walk_file: " + walk + "}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			server, _ := newTestServer(t)
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/config/devices", strings.NewReader(string(data)))
			req.Header.Set("Content-Type", "application/json")
			server.handleDevicesV2(rec, req)
			if rec.Code < http.StatusBadRequest {
				t.Errorf("a walk outside the managed directories was accepted: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// The files a managed directory holds stay usable.
func TestCallerScenarioReadsAManagedSegment(t *testing.T) {
	server, configPath := newTestServer(t)
	child := filepath.Join(filepath.Dir(configPath), "child.yaml")
	if err := os.WriteFile(child, []byte(scopeDevices+"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := scopeRequests(t, server)["merge base"](scopeDocuments(child)["segment config"])
	if rec.Code != http.StatusOK {
		t.Fatalf("a segment in the configuration's own directory was refused: %d %s", rec.Code, rec.Body)
	}
}

func TestCreateDeviceFromRequestPersistsSNMPOverlay(t *testing.T) {
	walkDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(walkDir, "cisco"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, walk := range []string{"base.walk", "vendor.walk"} {
		if err := os.WriteFile(filepath.Join(walkDir, "cisco", walk), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dev, err := createDeviceFromRequest(DeviceCreateRequest{
		Hostname: "edge-1",
		Type:     "switch",
		SNMPAgent: &SNMPAgentRequest{
			Community: "NetAllyDemo",
			WalkFiles: []string{"cisco/base.walk", "cisco/vendor.walk"},
			AddMibs:   []AddMibRequest{{OID: "1.3.6.1.4.1.9.1.1.0", Type: "STRING", Value: "9300"}},
		},
	}, authoredBase{dir: walkDir})
	if err != nil {
		t.Fatalf("createDeviceFromRequest: %v", err)
	}
	if dev.SNMPConfig.Community != "NetAllyDemo" || len(dev.SNMPConfig.WalkFiles) != 2 {
		t.Fatalf("SNMP config not persisted: %+v", dev.SNMPConfig)
	}
	if got := dev.SNMPConfig.AddMibs[0]; got.OID != "1.3.6.1.4.1.9.1.1.0" || got.Value != "9300" {
		t.Fatalf("AddMib not persisted: %+v", got)
	}
}
