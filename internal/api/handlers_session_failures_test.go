package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/capture/capturetest"
)

// failureCase is one refusal a handler family answers: the request, and what
// the operator must be told.
type failureCase struct {
	name        string
	do          func(t *testing.T) *httptest.ResponseRecorder
	wantStatus  int
	wantCode    apierr.Code
	wantField   string
	wantMessage string
	wantHint    string
}

func runFailureCases(t *testing.T, tests []failureCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := tt.do(t)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			body := decodeAPIError(t, rec)
			if body.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Code, tt.wantCode)
			}
			if body.Field != tt.wantField {
				t.Errorf("field = %q, want %q", body.Field, tt.wantField)
			}
			if !strings.Contains(body.Message, tt.wantMessage) {
				t.Errorf("message = %q, want it to contain %q", body.Message, tt.wantMessage)
			}
			if !strings.Contains(body.Hint, tt.wantHint) {
				t.Errorf("hint = %q, want it to contain %q", body.Hint, tt.wantHint)
			}
		})
	}
}

func sessionCall(server *Server, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	server.dispatchSessionSubpath(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestSessionFailuresTellTheOperatorTheNextStep(t *testing.T) {
	const pin = `{"mac":"00:c0:17:aa:bb:cc","device":"MED-ACC-SW01","interface":"Gi1/0/20"}`
	idle := func() *Server { return serverWithSessions(map[string][]string{"hospital": {"MED-CORE-SW01"}}) }
	pinned := func(err error) *Server {
		server := idle()
		server.daemon = &preflightDaemon{pinErr: err}
		return server
	}
	runFailureCases(t, []failureCase{
		{
			name: "scenario ID is malformed",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodGet, "/api/v1/sessions/Bad_ID/devices", "")
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "sessionId",
			wantMessage: "scenario ID is not valid", wantHint: "lowercase letters",
		},
		{
			name: "no resource is named",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodGet, "/api/v1/sessions/hospital/", "")
			},
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: "hospital", wantHint: "capture/export",
		},
		{
			name: "resource is unknown",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodGet, "/api/v1/sessions/hospital/behaviors", "")
			},
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: `"behaviors"`, wantHint: "topology, devices",
		},
		{
			name: "scenario is not running",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodGet, "/api/v1/sessions/warehouse/devices", "")
			},
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: `"warehouse"`, wantHint: "`niac status`",
		},
		{
			name: "read resource refuses a write",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodDelete, "/api/v1/sessions/hospital/devices", "")
			},
			wantStatus: http.StatusMethodNotAllowed, wantCode: apierr.InvalidInput,
			wantMessage: "DELETE",
		},
		{
			name: "statistics before the scenario serves traffic",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodGet, "/api/v1/sessions/hospital/stats", "")
			},
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantMessage: "hospital is not serving traffic", wantHint: "niac simulation start",
		},
		{
			name: "notifications for a device the scenario does not run",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodGet, "/api/v1/sessions/hospital/notifications?device=NMS9", "")
			},
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound, wantField: "device",
			wantMessage: "Device NMS9 does not exist in scenario hospital", wantHint: "/devices",
		},
		{
			name: "checkpoint without a name",
			do: func(t *testing.T) *httptest.ResponseRecorder {
				server, _ := serverWithRunningSession(t)
				return sessionCall(server, http.MethodPost, "/api/v1/sessions/hospital/checkpoints", `{"name":""}`)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "name",
			wantMessage: "checkpoint name is required", wantHint: `{"name":"healthy"}`,
		},
		{
			name: "checkpoint on a scenario that serves nothing",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodPost, "/api/v1/sessions/hospital/checkpoints", `{"name":"x"}`)
			},
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "hospital is not serving traffic", wantHint: "niac simulation start",
		},
		{
			name: "restore of a checkpoint nobody saved",
			do: func(t *testing.T) *httptest.ResponseRecorder {
				server, _ := serverWithRunningSession(t)
				return sessionCall(server, http.MethodPost, "/api/v1/sessions/hospital/checkpoints/restore",
					`{"name":"ghost"}`)
			},
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: "No checkpoint named ghost", wantHint: "Save it first",
		},
		{
			name: "checkpoints refuse PUT",
			do: func(t *testing.T) *httptest.ResponseRecorder {
				server, _ := serverWithRunningSession(t)
				return sessionCall(server, http.MethodPut, "/api/v1/sessions/hospital/checkpoints", `{}`)
			},
			wantStatus: http.StatusMethodNotAllowed, wantCode: apierr.InvalidInput, wantMessage: "PUT",
		},
		{
			name: "pin with a malformed MAC",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(pinned(nil), http.MethodPost, "/api/v1/sessions/hospital/pins",
					`{"mac":"nope","device":"MED-ACC-SW01","interface":"Gi1/0/20"}`)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "mac",
			wantMessage: "not a 48-bit address", wantHint: "00:c0:17:aa:bb:cc",
		},
		{
			name: "pin without a port",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(pinned(nil), http.MethodPost, "/api/v1/sessions/hospital/pins",
					`{"mac":"00:c0:17:aa:bb:cc","device":"","interface":""}`)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "port",
			wantMessage: "device and the interface", wantHint: "Gi1/0/20",
		},
		{
			name: "pin without a daemon",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(idle(), http.MethodPost, "/api/v1/sessions/hospital/pins", pin)
			},
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantMessage: "needs NIAC running as a daemon", wantHint: "niac daemon",
		},
		{
			name: "pin to a scenario with no port pool",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(pinned(ErrAttachmentPoolRequired), http.MethodPost,
					"/api/v1/sessions/hospital/pins", pin)
			},
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "hospital does not attach through a port pool", wantHint: "port pool",
		},
		{
			name: "pin to an occupied port",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(pinned(ErrAttachmentPortOccupied), http.MethodPost,
					"/api/v1/sessions/hospital/pins", pin)
			},
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "already plugged into Gi1/0/20 on MED-ACC-SW01", wantHint: "free port",
		},
		{
			name: "pin to a shut port",
			do: func(*testing.T) *httptest.ResponseRecorder {
				return sessionCall(pinned(ErrAttachmentPortShut), http.MethodPost,
					"/api/v1/sessions/hospital/pins", pin)
			},
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "Gi1/0/20 on MED-ACC-SW01 is administratively shut", wantHint: "Bring the port up",
		},
		{
			name: "export with a filter libpcap rejects",
			do: func(t *testing.T) *httptest.ResponseRecorder {
				capturetest.NeedLibrary(t)
				return exportRequest(
					t,
					serverWithCapture(t, nil),
					"/api/v1/sessions/hospital/capture/export?filter=%28%28",
				)
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "filter",
			wantMessage: "BPF filter expression was not accepted", wantHint: "`arp or icmp`",
		},
		{
			name: "export with a bad last",
			do: func(t *testing.T) *httptest.ResponseRecorder {
				return exportRequest(t, serverWithCapture(t, nil), "/api/v1/sessions/hospital/capture/export?last=-3")
			},
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "last",
			wantMessage: "last parameter must be a whole number", wantHint: "?last=N",
		},
		{
			name: "export refuses a write",
			do: func(t *testing.T) *httptest.ResponseRecorder {
				return sessionCall(serverWithCapture(t, nil), http.MethodPost,
					"/api/v1/sessions/hospital/capture/export", "")
			},
			wantStatus: http.StatusMethodNotAllowed, wantCode: apierr.InvalidInput, wantMessage: "POST",
		},
	})
}

func TestSessionExportFilterFindingCarriesTheLibpcapError(t *testing.T) {
	capturetest.NeedLibrary(t)
	rec := exportRequest(t, serverWithCapture(t, nil), "/api/v1/sessions/hospital/capture/export?filter=%28%28")
	body := decodeAPIError(t, rec)
	if len(body.Details) != 1 || body.Details[0].Field != "filter" || body.Details[0].Reason == "" {
		t.Fatalf("details = %+v, want the libpcap compile error on the filter field", body.Details)
	}
}

// fakeCaptureController answers the standalone capture lifecycle from fixed errors.
type fakeCaptureController struct {
	startErr, stopErr error
}

func (f fakeCaptureController) StartCapture(CaptureRequest) error { return f.startErr }
func (f fakeCaptureController) StopCapture() error                { return f.stopErr }
func (fakeCaptureController) GetCaptureStatus() CaptureStatus     { return CaptureStatus{} }

func TestStandaloneCaptureFailuresTellTheOperatorTheNextStep(t *testing.T) {
	call := func(controller CaptureController, method, body string) func(*testing.T) *httptest.ResponseRecorder {
		return func(*testing.T) *httptest.ResponseRecorder {
			server := &Server{captureController: controller}
			rec := httptest.NewRecorder()
			server.handleStandaloneCapture(rec, httptest.NewRequest(method, "/api/v1/capture", strings.NewReader(body)))
			return rec
		}
	}
	const start = `{"interface":"eth0"}`
	runFailureCases(t, []failureCase{
		{
			name: "not a daemon", do: call(nil, http.MethodGet, ""),
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantMessage: "only available when NIAC runs as a daemon", wantHint: "niac daemon",
		},
		{
			name: "method not served", do: call(fakeCaptureController{}, http.MethodPatch, ""),
			wantStatus: http.StatusMethodNotAllowed, wantCode: apierr.InvalidInput, wantMessage: "PATCH",
		},
		{
			name: "no interface", do: call(fakeCaptureController{}, http.MethodPost, `{}`),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "interface",
			wantMessage: "needs an interface", wantHint: "niac list interfaces",
		},
		{
			name:       "already running",
			do:         call(fakeCaptureController{startErr: ErrCaptureAlreadyRunning}, http.MethodPost, start),
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "already running", wantHint: "DELETE /api/v1/capture",
		},
		{
			name:       "simulation holds the interface",
			do:         call(fakeCaptureController{startErr: ErrCaptureConflictsWithSim}, http.MethodPost, start),
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "while a simulation is running", wantHint: "niac simulation stop",
		},
		{
			name:       "interface missing",
			do:         call(fakeCaptureController{startErr: ErrCaptureInterfaceNotFound}, http.MethodPost, start),
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound, wantField: "interface",
			wantMessage: "Interface eth0 was not found", wantHint: "niac list interfaces",
		},
		{
			name: "the daemon refuses",
			do: call(fakeCaptureController{startErr: apierr.New(apierr.Unavailable,
				"NIAC is stopping.", "Try again later.")}, http.MethodPost, start),
			wantStatus: http.StatusServiceUnavailable, wantCode: apierr.Unavailable,
			wantMessage: "is stopping", wantHint: "Try again",
		},
	})
}

func TestStandaloneCaptureFaultsKeepTheCauseInTheLog(t *testing.T) {
	const cause = "open eth0: pcap handle exploded"
	tests := []struct {
		name        string
		controller  fakeCaptureController
		method      string
		wantMessage string
	}{
		{
			"start",
			fakeCaptureController{startErr: errors.New(cause)},
			http.MethodPost,
			"could not be started on eth0",
		},
		{
			"stop",
			fakeCaptureController{stopErr: errors.New(cause)},
			http.MethodDelete,
			"could not be stopped",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			server := &Server{captureController: tt.controller}
			rec := httptest.NewRecorder()
			server.handleStandaloneCapture(rec, httptest.NewRequest(tt.method, "/api/v1/capture",
				strings.NewReader(`{"interface":"eth0"}`)))
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", rec.Code)
			}
			body := decodeAPIError(t, rec)
			if body.Code != apierr.Internal || !strings.Contains(body.Message, tt.wantMessage) ||
				!strings.Contains(body.Hint, "request ID") {
				t.Errorf("body = %+v", body)
			}
			if strings.Contains(rec.Body.String(), "exploded") {
				t.Errorf("body carries the cause: %s", rec.Body.String())
			}
			if log := logs.String(); !strings.Contains(log, "exploded") ||
				!strings.Contains(log, "request_id="+body.RequestID) {
				t.Errorf("log lacks the cause under the request ID: %s", log)
			}
		})
	}
}

func TestCaptureFilterFailuresTellTheOperatorTheNextStep(t *testing.T) {
	call := func(method, body string) func(*testing.T) *httptest.ResponseRecorder {
		return func(*testing.T) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			(&Server{}).handleCaptureFilter(rec, httptest.NewRequest(method, "/api/v1/capture/filter",
				strings.NewReader(body)))
			return rec
		}
	}
	runFailureCases(t, []failureCase{
		{
			name: "method not served", do: call(http.MethodPost, ""),
			wantStatus: http.StatusMethodNotAllowed, wantCode: apierr.InvalidInput, wantMessage: "POST",
		},
		{
			name: "set with no simulation", do: call(http.MethodPut, `{"filter":"arp"}`),
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantMessage: "No simulation is running", wantHint: "niac simulation start",
		},
		{
			name: "clear with no simulation", do: call(http.MethodDelete, ""),
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantMessage: "No simulation is running", wantHint: "niac simulation start",
		},
	})
}

func TestPcapFailuresTellTheOperatorTheNextStep(t *testing.T) {
	upload := func(body string) func(*testing.T) *httptest.ResponseRecorder {
		return func(*testing.T) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			admitted(
				(&Server{}).handlePcapUpload,
			)(
				rec,
				httptest.NewRequest(http.MethodPost, "/api/v1/pcap/upload", strings.NewReader(body)),
			)
			return rec
		}
	}
	analysis := func(path string) func(*testing.T) *httptest.ResponseRecorder {
		return func(*testing.T) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			(&Server{pcapCache: capture.NewCache()}).handlePcapAnalysis(rec,
				httptest.NewRequest(http.MethodGet, path, nil))
			return rec
		}
	}
	runFailureCases(t, []failureCase{
		{
			name: "no data", do: upload(`{"filename":"a.pcap"}`),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "data",
			wantMessage: "carries no capture data", wantHint: "base64",
		},
		{
			name: "data is not base64", do: upload(`{"filename":"a.pcap","data":"***"}`),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "data",
			wantMessage: "not valid base64", wantHint: "standard base64",
		},
		{
			name:        "data is not a capture",
			do:          upload(`{"filename":"a.pcap","data":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`),
			wantStatus:  http.StatusBadRequest,
			wantCode:    apierr.InvalidInput,
			wantField:   "data",
			wantMessage: "not a valid pcap capture",
			wantHint:    "pcapng",
		},
		{
			name: "analysis ID is missing", do: analysis("/api/v1/pcap/"),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput, wantField: "id",
			wantMessage: "no analysis ID", wantHint: "analysisId",
		},
		{
			name: "analysis is gone", do: analysis("/api/v1/pcap/deadbeef"),
			wantStatus: http.StatusNotFound, wantCode: apierr.NotFound,
			wantMessage: "Analysis deadbeef was not found", wantHint: "Upload the capture again",
		},
	})
}

func TestPcapUploadFindingCarriesTheValidatorsText(t *testing.T) {
	rec := httptest.NewRecorder()
	admitted((&Server{}).handlePcapUpload)(rec, httptest.NewRequest(http.MethodPost, "/api/v1/pcap/upload",
		strings.NewReader(`{"filename":"a.pcap","data":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`)))
	body := decodeAPIError(t, rec)
	if len(body.Details) != 1 || body.Details[0].Field != "data" || body.Details[0].Reason == "" {
		t.Fatalf("details = %+v, want the validator's finding on the data field", body.Details)
	}
}

func TestAttachmentLoadFailureKeepsTheCauseInTheLog(t *testing.T) {
	logs := captureLogs(t)
	server := &Server{daemon: &preflightDaemon{attachmentsErr: errors.New("parse /etc/niac/x.yaml: line 4")}}
	rec := httptest.NewRecorder()
	admitted(
		server.handleSimulationAttachments,
	)(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/simulation/attachments",
			strings.NewReader(`{"interface":"eth0","configPath":"x"}`)),
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	body := decodeAPIError(t, rec)
	if body.Code != apierr.ConfigInvalid || !strings.Contains(body.Hint, "niac list scenarios") {
		t.Errorf("body = %+v", body)
	}
	if log := logs.String(); !strings.Contains(log, "request_id="+body.RequestID) {
		t.Errorf("log lacks the request ID: %s", log)
	}
}
