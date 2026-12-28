package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// TestScenarioGenerateRefusals: a request the generator refuses is the
// operator's to change and names the finding; anything else is the
// generator's fault, logged and never quoted back.
func TestScenarioGenerateRefusals(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		err        error
		wantStatus int
		wantCode   apierr.Code
		wantText   string
	}{
		{
			name: "invalid choices", body: `{"sites":[]}`, wantStatus: http.StatusBadRequest,
			wantCode: apierr.InvalidInput, wantText: "sites must contain",
		},
		{
			name: "unknown field", body: `{"sitez":1}`, wantStatus: http.StatusBadRequest,
			wantCode: apierr.InvalidInput, wantText: "sitez",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			rec := httptest.NewRecorder()
			(&Server{}).handleScenarioGenerate(rec,
				httptest.NewRequest(http.MethodPost, "/api/v1/scenario/generate", bytes.NewBufferString(tt.body)))

			body := decodeAPIError(t, rec)
			if rec.Code != tt.wantStatus || body.Code != tt.wantCode || body.Hint == "" {
				t.Fatalf("got %d %+v, want %d %s with a hint", rec.Code, body, tt.wantStatus, tt.wantCode)
			}
			if !strings.Contains(apierr.New(body.Code, body.Message, "").WithDetails(body.Details...).Error(),
				tt.wantText) {
				t.Errorf("refusal %+v does not name %q", body, tt.wantText)
			}
			if !strings.Contains(logs.String(), "request_id="+body.RequestID) {
				t.Errorf("log lacks the request ID: %s", logs.String())
			}
		})
	}

	internal := generateRefusal(errors.New("marshal failed at /srv/x"))
	if internal.Code != apierr.Internal || strings.Contains(internal.Message, "/srv/x") {
		t.Fatalf("internal refusal = %+v, want an internal fault that does not quote the cause", internal)
	}
	if input := generateRefusal(
		fmt.Errorf("%w: sites must contain 1 to 3 entries", scenario.ErrInvalidRequest),
	); input.Code != apierr.InvalidInput ||
		len(input.Details) != 1 ||
		input.Details[0].Reason != "sites must contain 1 to 3 entries" {
		t.Fatalf("input refusal = %+v, want invalid_input naming the finding", input)
	}
}

func TestScenarioGenerationHandlersReturnValidatedFleet(t *testing.T) {
	server := &Server{}
	packRecorder := httptest.NewRecorder()
	server.handleScenarioPacks(
		packRecorder,
		httptest.NewRequest(http.MethodGet, "/api/v1/scenario/packs", nil),
	)
	if packRecorder.Code != http.StatusOK {
		t.Fatalf("packs status = %d, want 200", packRecorder.Code)
	}
	var packs []scenario.Pack
	if err := json.NewDecoder(packRecorder.Body).Decode(&packs); err != nil {
		t.Fatalf("decode packs: %v", err)
	}
	if len(packs) != 7 || packs[0].Manifest.DeviceCount == 0 {
		t.Fatalf("packs = %+v, want seven versioned manifests", packs)
	}

	profilesRecorder := httptest.NewRecorder()
	server.handleScenarioProfiles(
		profilesRecorder,
		httptest.NewRequest(http.MethodGet, "/api/v1/scenario/profiles", nil),
	)
	if profilesRecorder.Code != http.StatusOK {
		t.Fatalf("profiles status = %d, want 200", profilesRecorder.Code)
	}
	var profiles scenarioProfilesResponse
	if err := json.NewDecoder(profilesRecorder.Body).Decode(&profiles); err != nil {
		t.Fatalf("decode profiles: %v", err)
	}
	if len(profiles.Profiles) != len(scenario.Profiles()) {
		t.Fatalf("profiles = %d, want %d", len(profiles.Profiles), len(scenario.Profiles()))
	}

	body, err := json.Marshal(scenario.EnterpriseReferenceRequest())
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	generateRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/scenario/generate",
		bytes.NewReader(body),
	)
	server.handleScenarioGenerate(generateRecorder, request)
	if generateRecorder.Code != http.StatusOK {
		t.Fatalf(
			"generate status = %d, want 200; body=%s",
			generateRecorder.Code,
			generateRecorder.Body.String(),
		)
	}
	var response scenarioGenerateResponse
	if err = json.NewDecoder(generateRecorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode generated scenario: %v", err)
	}
	// The count comes from the pack the request was taken from, not a literal:
	// a third copy of 543 lived here and had to be edited by hand every time the
	// generator moved.
	wantDevices := enterpriseScalePack(t).Manifest.DeviceCount
	if response.Manifest.DeviceCount != wantDevices {
		t.Fatalf("device count = %d, want %d", response.Manifest.DeviceCount, wantDevices)
	}
	if _, err = config.LoadYAMLBytes([]byte(response.Content)); err != nil {
		t.Fatalf("generated content does not load: %v", err)
	}
}

func TestScenarioGenerateRejectsUnknownRequestFields(t *testing.T) {
	server := &Server{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/scenario/generate",
		bytes.NewBufferString(`{"sites":[],"unknown":true}`),
	)
	server.handleScenarioGenerate(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestScenarioRoutesCarryTemplateAuthoringPolicy(t *testing.T) {
	routes := fetchRouteManifest(t)
	packs := routes["/api/v1/scenario/packs"]
	if packs.CSRF || packs.RateLimited {
		t.Fatalf("packs policy = %+v, want an unmetered read", packs)
	}
	profiles := routes["/api/v1/scenario/profiles"]
	if profiles.CSRF || profiles.RateLimited {
		t.Fatalf("profiles policy = %+v, want an unmetered read", profiles)
	}
	captured := routes["/api/v1/scenario/profiles/captured"]
	if !captured.CSRF || !captured.RateLimited ||
		captured.Scope != "" {
		t.Fatalf("captured profile policy = %+v, want config_templates+csrf+rateLimited", captured)
	}
	generate := routes["/api/v1/scenario/generate"]
	if !generate.CSRF || !generate.RateLimited ||
		generate.Scope != "" {
		t.Fatalf("generate policy = %+v, want config_templates+csrf+rateLimited", generate)
	}
}

func enterpriseScalePack(t *testing.T) scenario.Pack {
	t.Helper()
	for _, pack := range scenario.Packs() {
		if pack.ID == "enterprise-scale" {
			return pack
		}
	}
	t.Fatal("no enterprise-scale pack")

	return scenario.Pack{}
}

// TestBuiltinScenarioRoutesAreGone pins the removal of the built-in scenario
// listing (#2131). It scanned on-disk directories that no package creates, so
// every installed host listed nothing while the library, which lists the
// shipped scenarios as examples, listed them all. The library is the one place
// they are listed, and none of the old paths answers.
func TestBuiltinScenarioRoutesAreGone(t *testing.T) {
	server, _, token := newTestServerWithAuth(t)
	mux := server.apiHandler()

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/scenario/builtins"},
		{http.MethodGet, "/api/v1/scenario/builtins/basic-network"},
		{http.MethodPost, "/api/v1/scenario/builtins/copy"},
		{http.MethodGet, "/api/v1/templates"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader([]byte(`{}`)))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: status = %d, want 404: %s", tc.method, tc.path, rec.Code, rec.Body.String())
			}
		})
	}
}
