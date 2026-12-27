package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

func TestDraftFailuresSayWhatHappenedAndWhatToDo(t *testing.T) {
	server, _ := newTestServer(t)
	lib := attachDraftLibrary(t, server)
	draft, err := lib.CreateDraft("existing", topologyDraftYAML)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	connect := `{"operation":"connect","link":{"source":{"device":"core-1","interface":"missing"},` +
		`"target":{"device":"dist-1","interface":"Ethernet1/49"},"properties":{}}}`

	tests := []struct {
		name        string
		request     *http.Request
		wantStatus  int
		wantCode    apierr.Code
		wantField   string
		wantMessage string
		wantHint    string
	}{
		{
			name:       "missing draft",
			request:    draftRequest(http.MethodGet, "/api/v1/library/drafts/ghost", "", ""),
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: "Draft ghost does not exist.", wantHint: "Reload the draft list",
		},
		{
			name: "duplicate name",
			request: draftRequest(http.MethodPost, "/api/v1/library/drafts",
				`{"name":"existing","content":`+strconvJSON(topologyDraftYAML)+`}`, ""),
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict, wantField: "name",
			wantMessage: "A draft named existing already exists.", wantHint: "Pick another name.",
		},
		{
			name: "bad name",
			request: draftRequest(
				http.MethodPost,
				"/api/v1/library/drafts",
				`{"name":"../x","content":"devices: []\n"}`,
				"",
			),
			wantStatus:  http.StatusBadRequest,
			wantCode:    apierr.InvalidInput,
			wantField:   "name",
			wantMessage: "is not a valid draft name",
			wantHint:    "letters, numbers",
		},
		{
			name:       "no content",
			request:    draftRequest(http.MethodPost, "/api/v1/library/drafts", `{"name":"empty","content":" "}`, ""),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "content",
			wantMessage: "The draft has no content.", wantHint: "scenario YAML",
		},
		{
			name:       "missing revision",
			request:    draftRequest(http.MethodDelete, "/api/v1/library/drafts/existing", "", ""),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "revision",
			wantMessage: "If-Match header is missing", wantHint: "send its ETag",
		},
		{
			name:       "stale revision",
			request:    draftRequest(http.MethodDelete, "/api/v1/library/drafts/existing", "", "stale"),
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "Draft existing changed after you loaded it", wantHint: "apply your change again",
		},
		{
			name:       "unknown operation",
			request:    draftRequest(http.MethodGet, "/api/v1/library/drafts/existing/nope", "", ""),
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: "no draft operation", wantHint: "/topology or /behaviors",
		},
		{
			name: "topology names a missing interface",
			request: draftRequest(
				http.MethodPatch,
				"/api/v1/library/drafts/existing/topology",
				connect,
				draft.Revision,
			),
			wantStatus:  http.StatusNotFound,
			wantCode:    apierr.NotFound,
			wantMessage: "not in the draft",
			wantHint:    "Reload the draft",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			admitted(server.handleLibraryDraftByName)(rec, test.request)
			if test.request.URL.Path == "/api/v1/library/drafts" {
				rec = httptest.NewRecorder()
				admitted(server.handleLibraryDrafts)(rec, test.request)
			}
			if rec.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, test.wantStatus, rec.Body.String())
			}
			body := decodeAPIError(t, rec)
			if body.Code != test.wantCode || body.Field != test.wantField ||
				!strings.Contains(body.Message, test.wantMessage) || !strings.Contains(body.Hint, test.wantHint) {
				t.Fatalf("body = %+v, want code %s field %q message %q hint %q",
					body, test.wantCode, test.wantField, test.wantMessage, test.wantHint)
			}
		})
	}
}

func TestDraftStoreFaultKeepsTheCauseInTheLogOnly(t *testing.T) {
	server, _ := newTestServer(t)
	logs := captureLogs(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/library/drafts/existing", nil)

	server.writeDraftStoreError(
		rec,
		req,
		i18n.RefusedDraftNotRead,
		"existing",
		errors.New("index corrupt at offset 4096"),
	)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body=%s", rec.Code, rec.Body.String())
	}
	body := decodeAPIError(t, rec)
	if body.Code != apierr.Internal || !strings.Contains(body.Message, "Draft existing could not be read.") ||
		!strings.Contains(body.Hint, "request ID") {
		t.Fatalf("body = %+v", body)
	}
	if strings.Contains(rec.Body.String(), "index corrupt") {
		t.Fatalf("response carries the cause: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "index corrupt at offset 4096") ||
		!strings.Contains(logs.String(), "request_id="+body.RequestID) {
		t.Fatalf("log lacks the cause under the request ID: %s", logs.String())
	}
}
