package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// The operator's approved bindings only reach the UI if the daemon publishes
// them: before AP-0 the policies were a CLI flag with no reader, so preflight
// guessed a mode and a VLAN and the guess was right only by coincidence.
func TestHandleAttachmentPoliciesPublishesApprovedBindings(t *testing.T) {
	daemon := &preflightDaemon{policies: []fabric.PhysicalAttachmentPolicy{
		{Interface: "eth0", Mode: fabric.ModeAccess, AccessVLAN: 200},
		{Interface: "eth0", Mode: fabric.ModeTrunk, AllowedVLANs: []uint16{200, 201}},
		{Interface: "eth1", Mode: fabric.ModeDirect},
	}}
	server := &Server{daemon: daemon}
	rec := httptest.NewRecorder()

	server.handleAttachmentPolicies(rec, httptest.NewRequest(
		http.MethodGet, "/api/v1/attachment-policies", nil,
	))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response AttachmentPoliciesResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	want := []AttachmentPolicy{
		{Interface: "eth0", Mode: "access", AccessVLAN: 200},
		{Interface: "eth0", Mode: "trunk", AllowedVLANs: []uint16{200, 201}},
		{Interface: "eth1", Mode: "direct"},
	}
	if len(response.Policies) != len(want) {
		t.Fatalf("policies = %#v, want %#v", response.Policies, want)
	}
	for i, policy := range response.Policies {
		if policy.Interface != want[i].Interface || policy.Mode != want[i].Mode ||
			policy.AccessVLAN != want[i].AccessVLAN ||
			len(policy.AllowedVLANs) != len(want[i].AllowedVLANs) {
			t.Fatalf("policies[%d] = %#v, want %#v", i, policy, want[i])
		}
	}
}

// A daemon started with no --attachment-policy approves nothing. The UI has to
// be able to say so, which it cannot do if an empty list marshals as null.
func TestHandleAttachmentPoliciesReturnsEmptyArrayNotNull(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{}}
	rec := httptest.NewRecorder()

	server.handleAttachmentPolicies(rec, httptest.NewRequest(
		http.MethodGet, "/api/v1/attachment-policies", nil,
	))

	var response struct {
		Policies json.RawMessage `json:"policies"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if string(response.Policies) != "[]" {
		t.Fatalf("policies = %s, want []", response.Policies)
	}
}

func TestHandleAttachmentPoliciesRequiresDaemonMode(t *testing.T) {
	server := &Server{}
	rec := httptest.NewRecorder()

	server.handleAttachmentPolicies(rec, httptest.NewRequest(
		http.MethodGet, "/api/v1/attachment-policies", nil,
	))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}
	if body := decodeAPIError(t, rec); body.Code != apierr.Precondition || !strings.Contains(body.Hint, "niac daemon") {
		t.Fatalf("body = %+v, want a precondition naming `niac daemon`", body)
	}
}

// Every generated pack names its attachment `cyberscope`; preflight defaulted
// to the literal `tester`, so the out-of-box path failed with
// unknown_attachment and nothing named the valid choice (D1).
func TestHandleSimulationAttachmentsNamesTheConfigsAttachments(t *testing.T) {
	daemon := &preflightDaemon{attachments: SimulationAttachments{
		Routed: true, Attachments: []string{"cyberscope"},
	}}
	server := &Server{daemon: daemon}
	rec := httptest.NewRecorder()

	server.handleSimulationAttachments(rec, httptest.NewRequest(
		http.MethodPost, "/api/v1/simulation/attachments",
		strings.NewReader(`{"interface":"eth0","scenarioName":"hospital"}`),
	))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response SimulationAttachments
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if !response.Routed || len(response.Attachments) != 1 ||
		response.Attachments[0] != "cyberscope" {
		t.Fatalf("response = %#v", response)
	}
	if daemon.request.ScenarioName != "hospital" {
		t.Fatalf("daemon saw request %#v", daemon.request)
	}
}

// A flat scenario has no attachment to name and needs no policy in direct or
// access mode, so the caller must be able to tell the two cases apart rather
// than blocking a start that would have succeeded.
func TestHandleSimulationAttachmentsReportsFlatScenario(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{
		attachments: SimulationAttachments{Attachments: []string{}},
	}}
	rec := httptest.NewRecorder()

	server.handleSimulationAttachments(rec, httptest.NewRequest(
		http.MethodPost, "/api/v1/simulation/attachments",
		strings.NewReader(`{"interface":"eth0","configData":"devices: []"}`),
	))

	var response struct {
		Routed      bool            `json:"routed"`
		Attachments json.RawMessage `json:"attachments"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.Routed || string(response.Attachments) != "[]" {
		t.Fatalf("response = %+v, attachments = %s", response, response.Attachments)
	}
}

func TestHandleSimulationAttachmentsReportsLoadFailure(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{attachmentsErr: config.ErrPathOutsideManagedRoots}}
	rec := httptest.NewRecorder()

	server.handleSimulationAttachments(rec, httptest.NewRequest(
		http.MethodPost, "/api/v1/simulation/attachments",
		strings.NewReader(`{"interface":"eth0","configPath":"/etc/niac.yaml"}`),
	))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	body := decodeAPIError(t, rec)
	if body.Code != apierr.InvalidInput || body.Field != "config_path" ||
		!strings.Contains(body.Hint, "niac list scenarios") {
		t.Fatalf("body = %+v", body)
	}
}

// Approving an interface puts simulated devices on a real network, so only an
// administrator may, through CSRF; every scope still reads the list.
func TestApproveAttachment(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		scope      tokenstore.TokenScope
		csrf       bool
		body       string
		approveErr error
		wantStatus int
		wantCode   apierr.Code
		wantPolicy bool
	}{
		{
			"admin API token cannot confirm",
			http.MethodPost,
			tokenstore.ScopeAdmin,
			true,
			`{"interface":"en10","mode":"direct"}`,
			nil,
			http.StatusForbidden,
			apierr.PermissionDenied,
			false,
		},
		{
			"read-write is refused",
			http.MethodPost,
			tokenstore.ScopeReadWrite,
			true,
			`{"interface":"en10","mode":"direct"}`,
			nil,
			http.StatusForbidden,
			apierr.PermissionDenied,
			false,
		},
		{
			"read-only is refused",
			http.MethodPost,
			tokenstore.ScopeReadOnly,
			true,
			`{"interface":"en10","mode":"direct"}`,
			nil,
			http.StatusForbidden,
			apierr.PermissionDenied,
			false,
		},
		{
			"missing CSRF is refused",
			http.MethodPost,
			tokenstore.ScopeAdmin,
			false,
			`{"interface":"en10","mode":"direct"}`,
			nil,
			http.StatusForbidden,
			apierr.PermissionDenied,
			false,
		},
		{"read-only still reads", http.MethodGet, tokenstore.ScopeReadOnly, false, "", nil, http.StatusOK, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, mux, token := newLibraryInstallServer(t, tt.scope)
			daemon := &preflightDaemon{approveErr: tt.approveErr}
			server.daemon = daemon
			req := httptest.NewRequest(tt.method, "/api/v1/attachment-policies", strings.NewReader(tt.body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			if tt.csrf {
				req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantCode != "" {
				if body := decodeAPIError(t, rec); body.Code != tt.wantCode || body.Hint == "" {
					t.Fatalf("body = %+v, want code %s with a hint", body, tt.wantCode)
				}
			}
			if got := len(daemon.policies) == 1; got != tt.wantPolicy {
				t.Fatalf("daemon policies = %v, want approved = %v", daemon.policies, tt.wantPolicy)
			}
		})
	}
}

func TestApproveAttachmentRoutePolicy(t *testing.T) {
	policy := fetchRouteManifest(t)["/api/v1/attachment-policies"]
	if !policy.CSRF || !policy.RateLimited || policy.Scope != scopeAdmin {
		t.Fatalf("route policy = %+v, want csrf + rate limit + admin scope", policy)
	}
}

// D-NIAC-86: an approval that switches modes asks the daemon to replace what
// it contradicts and reports what it replaced.
func TestApproveAttachmentForwardsReplaceAndReportsReplaced(t *testing.T) {
	daemon := &preflightDaemon{replaced: []string{"en10=direct"}}
	server := &Server{daemon: daemon, logger: slog.New(slog.DiscardHandler)}
	rec := httptest.NewRecorder()
	server.approveAttachment(rec, httptest.NewRequest(http.MethodPost, "/api/v1/attachment-policies",
		strings.NewReader(`{"interface":"en10","mode":"access","accessVlan":200,"replace":true}`)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if !daemon.approval.Replace || daemon.approval.AccessVLAN != 200 {
		t.Fatalf("daemon saw %+v, want replace with access VLAN 200", daemon.approval)
	}
	var response AttachmentApprovalResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if len(response.Replaced) != 1 || response.Replaced[0] != "en10=direct" {
		t.Fatalf("replaced = %v, want [en10=direct]", response.Replaced)
	}
}
