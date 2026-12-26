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

// savedDocument is a document the web UI edits whole: two tabs that opened the
// same version must not overwrite each other.
type savedDocument struct {
	handler http.HandlerFunc
	path    string
	first   string
	second  string
	// kept is in the document while the first save is in force.
	kept string
}

func (d savedDocument) call(method, body, ifMatch string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, d.path, strings.NewReader(body))
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	d.handler(rec, asEditor(req))

	return rec
}

func savedDocuments(t *testing.T) map[string]savedDocument {
	t.Helper()
	server, _ := newTestServer(t)

	return map[string]savedDocument{
		"config": {
			handler: server.handleConfig, path: "/api/v1/config", kept: "core2",
			first:  `{"content":` + strconvJSON(updatedConfigYAML) + `}`,
			second: `{"content":` + strconvJSON(baseConfigYAML+"\n# second tab\n") + `}`,
		},
		"alerts": {
			handler: newAlertTestServer(t).handleAlerts, path: "/api/v1/alerts", kept: "5000",
			first: `{"packetsThreshold":5000,"webhookUrl":""}`, second: `{"packetsThreshold":7,"webhookUrl":""}`,
		},
	}
}

// open reads the document and returns the version to save against.
func (d savedDocument) open(t *testing.T) string {
	t.Helper()
	rec := d.call(http.MethodGet, "", "")
	var body struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	etag := rec.Header().Get("ETag")
	if body.Revision == "" || etag != quoteETag(body.Revision) {
		t.Fatalf("ETag = %q and revision = %q, want the same version", etag, body.Revision)
	}

	return etag
}

// save writes body and returns the version it made.
func (d savedDocument) save(t *testing.T, body, ifMatch string) string {
	t.Helper()
	rec := d.call(http.MethodPut, body, ifMatch)
	if rec.Code != http.StatusOK {
		t.Fatalf("save with If-Match %s = %d: %s", ifMatch, rec.Code, rec.Body)
	}

	return rec.Header().Get("ETag")
}

func TestAStaleSaveIsRefused(t *testing.T) {
	for name, document := range savedDocuments(t) {
		t.Run(name, func(t *testing.T) {
			opened := document.open(t)
			document.save(t, document.first, opened)

			stale := document.call(http.MethodPut, document.second, opened)
			refusal := decodeAPIError(t, stale)
			if stale.Code != http.StatusConflict || refusal.Code != apierr.Conflict ||
				!strings.Contains(refusal.Message, "changed after you loaded it") {
				t.Errorf("stale save = %d %+v, want a conflict that says so", stale.Code, refusal)
			}
			if current := document.call(
				http.MethodGet,
				"",
				"",
			); !strings.Contains(
				current.Body.String(),
				document.kept,
			) {
				t.Errorf("the stale save changed the document: %s", current.Body)
			}
		})
	}
}

func TestASaveNamesTheVersionItReplaces(t *testing.T) {
	for name, document := range savedDocuments(t) {
		t.Run(name, func(t *testing.T) {
			if missing := document.call(http.MethodPut, document.second, ""); missing.Code != http.StatusBadRequest {
				t.Errorf("a save without If-Match = %d, want %d", missing.Code, http.StatusBadRequest)
			}
			// The answer to a save carries the version the next one is made from.
			next := document.save(t, document.first, document.open(t))
			document.save(t, document.second, next)
			document.save(t, document.first, anyRevision)
		})
	}
}

// An edit made to the file outside NIAC counts as someone else's change.
func TestAConfigChangedOnDiskMakesASaveStale(t *testing.T) {
	server, configPath := newTestServer(t)
	document := savedDocument{handler: server.handleConfig, path: "/api/v1/config"}
	etag := document.call(http.MethodGet, "", "").Header().Get("ETag")
	if err := os.WriteFile(configPath, []byte(baseConfigYAML+"\n# edited by hand\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	stale := document.call(http.MethodPut, `{"content":`+strconvJSON(updatedConfigYAML)+`}`, etag)
	if stale.Code != http.StatusConflict {
		t.Errorf("save = %d, want %d", stale.Code, http.StatusConflict)
	}
}
