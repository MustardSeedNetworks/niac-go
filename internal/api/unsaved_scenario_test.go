package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

const unsavedScenarioYAML = `include_path: ../walks
devices:
  - name: core-1
    type: switch
    mac: "02:00:00:00:00:01"
    ips: ["192.0.2.1"]
    snmp_agent: {community: public, walk_file: site.walk}
`

func unsavedScenarioServer(t *testing.T) (*Server, *library.Library) {
	t.Helper()
	server, _ := newTestServer(t)
	lib := attachDraftLibrary(t, server)
	if err := lib.WriteFile(library.KindWalks, "site.walk", []byte(precedenceWalkLine)); err != nil {
		t.Fatal(err)
	}
	return server, lib
}

// A scenario that is not saved yet reads its relative paths from the library's
// networks folder, as it will once saved there.
func TestUnsavedScenariosReachTheLibraryWalks(t *testing.T) {
	server, _ := unsavedScenarioServer(t)
	for route, request := range scopeRequests(t, server) {
		if route == "config update" {
			continue // the running configuration has a folder of its own
		}
		t.Run(route, func(t *testing.T) {
			if rec := request(unsavedScenarioYAML); rec.Code >= http.StatusBadRequest {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}
		})
	}
}

// A walk outside the library is refused alike whether or not it is there, and
// the refusal says where walks go.
func TestUnsavedScenariosStayInTheLibrary(t *testing.T) {
	server, lib := unsavedScenarioServer(t)
	outside := filepath.Join(filepath.Dir(lib.Root()), "elsewhere-"+filepath.Base(lib.Root()))
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outside) })
	if err := os.WriteFile(filepath.Join(outside, "secret.walk"), []byte(scopeSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	document := func(walk string) string {
		moved := strings.Replace(unsavedScenarioYAML, "../walks", "../../"+filepath.Base(outside), 1)
		return strings.Replace(moved, "site.walk", walk, 1)
	}
	for route, request := range scopeRequests(t, server) {
		t.Run(route, func(t *testing.T) {
			found, missing := request(document("secret.walk")), request(document("absent.walk"))
			assertConfined(t, found, missing)
			if !strings.Contains(found.Body.String(), "walks folder") {
				t.Errorf("the refusal does not say where walks go: %s", found.Body)
			}
		})
	}
}

// An edit to a draft keeps the paths portable: the include path stays relative
// and the walk stays a bare name.
func TestDraftEditKeepsRelativePaths(t *testing.T) {
	server, lib := unsavedScenarioServer(t)
	draft, err := lib.CreateDraft("topology", unsavedScenarioYAML)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"operation":"add_device","device":{"name":"edge-1","type":"router","vendor":"cisco",` +
		`"macSuffix":7,"interfaces":[{"name":"Ethernet1","type":"ethernet"}]}}`
	response := httptest.NewRecorder()
	admitted(server.handleLibraryDraftByName)(response, draftRequest(
		http.MethodPatch, "/api/v1/library/drafts/topology/topology", body, draft.Revision))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", response.Code, response.Body)
	}
	edited, err := lib.ReadDraft("topology")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"edge-1", "include_path: ../walks\n", "walk_file: site.walk\n"} {
		if !strings.Contains(edited.Content, want) {
			t.Errorf("draft lost %q:\n%s", want, edited.Content)
		}
	}
}

// Adding the first device keeps what the draft already states.
func TestFirstDeviceKeepsTheRestOfTheDraft(t *testing.T) {
	server, lib := unsavedScenarioServer(t)
	draft, err := lib.CreateDraft("topology",
		"include_path: ../walks\nnetworks:\n  - {name: lab, subnet: 192.0.2.0/24}\ndevices: []\n")
	if err != nil {
		t.Fatal(err)
	}
	body := `{"operation":"add_device","device":{"name":"edge-1","type":"router","vendor":"cisco",` +
		`"macSuffix":7,"interfaces":[{"name":"Ethernet1","type":"ethernet","network":"lab","address":"192.0.2.1/24"}]}}`
	response := httptest.NewRecorder()
	admitted(server.handleLibraryDraftByName)(response, draftRequest(
		http.MethodPatch, "/api/v1/library/drafts/topology/topology", body, draft.Revision))
	edited, err := lib.ReadDraft("topology")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"edge-1", "include_path: ../walks\n", "name: lab\n"} {
		if !strings.Contains(edited.Content, want) {
			t.Errorf("draft lost %q (status %d %s):\n%s", want, response.Code, response.Body, edited.Content)
		}
	}
}
