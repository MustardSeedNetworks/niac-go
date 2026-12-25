package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

func TestWalkFailuresSayWhatHappenedAndWhatToDo(t *testing.T) {
	server, _ := newTestServer(t)
	attachDraftLibrary(t, server)
	post := func(path, body string, handler func(http.ResponseWriter, *http.Request)) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body)))
		return rec
	}
	importBody := func(name, content string) string {
		raw, err := json.Marshal(walkImportRequest{Name: name, Content: content})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return string(raw)
	}

	tests := []struct {
		name        string
		rec         func() *httptest.ResponseRecorder
		wantStatus  int
		wantCode    apierr.Code
		wantField   string
		wantMessage string
		wantHint    string
	}{
		{
			name: "import name is not a walk filename",
			rec: func() *httptest.ResponseRecorder {
				return post(
					"/walk/import",
					importBody("../x.walk", capturedProfileFixture),
					admitted(server.handleWalkImport),
				)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "name",
			wantMessage: "plain .walk filename", wantHint: "end the name in .walk",
		},
		{
			name: "import is empty",
			rec: func() *httptest.ResponseRecorder {
				return post("/walk/import", importBody("a.walk", ""), admitted(server.handleWalkImport))
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "content",
			wantMessage: "between 1 byte and 16 MiB", wantHint: "smaller capture",
		},
		{
			name: "import is not net-snmp output",
			rec: func() *httptest.ResponseRecorder {
				return post("/walk/import", importBody("a.walk", "not a walk"), admitted(server.handleWalkImport))
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "content",
			wantMessage: "not valid net-snmp output", wantHint: "`snmpwalk -On`",
		},
		{
			name: "analyze names a missing walk",
			rec: func() *httptest.ResponseRecorder {
				return post("/walk/analyze", `{"filename":"nope.walk"}`, server.handleWalkAnalyze)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "filename",
			wantMessage: `The walk file "nope.walk" cannot be used.`, wantHint: "Walks library",
		},
		{
			name: "profile from a walk that was never imported",
			rec: func() *httptest.ResponseRecorder {
				return post(
					"/profiles/captured",
					`{"walkName":"captured/ghost.walk"}`,
					server.handleCapturedProfileCreate,
				)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "walkName",
			wantMessage: "captured/ghost.walk", wantHint: "Import the walk again",
		},
		{
			name: "synthesize for a device not in the scenario",
			rec: func() *httptest.ResponseRecorder {
				return post("/api/v1/devices/ghost/synthesize-walk", `{"vendor":"cisco"}`, server.handleSynthesizeWalk)
			},
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: "Device ghost does not exist in the loaded scenario.", wantHint: "Devices page",
		},
		{
			name: "synthesize with a vendor that has no profile",
			rec: func() *httptest.ResponseRecorder {
				return post(
					"/api/v1/devices/core1/synthesize-walk",
					`{"vendor":"no-such-vendor"}`,
					server.handleSynthesizeWalk,
				)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "vendor",
			wantMessage: `No walk profile exists for vendor "no-such-vendor"`, wantHint: "Generate walk list",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := test.rec()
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

func TestWalkImportRefusalNeverQuotesTheUpload(t *testing.T) {
	server := walkProfileTestServer(t)
	secret := "VENDOR-MIB::topSecretName.0"
	raw, err := json.Marshal(walkImportRequest{Name: "a.walk", Content: secret + " = STRING: \"x\"\n"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	logs := captureLogs(t)
	rec := httptest.NewRecorder()

	admitted(server.handleWalkImport)(rec, httptest.NewRequest(http.MethodPost, "/walk/import", bytes.NewReader(raw)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "topSecretName") || strings.Contains(logs.String(), "topSecretName") {
		t.Fatalf("uploaded text leaked: body=%s log=%s", rec.Body.String(), logs.String())
	}
}
