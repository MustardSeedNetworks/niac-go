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

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

type failureWant struct {
	status  int
	code    apierr.Code
	message string
	hint    string
}

func assertFailure(t *testing.T, rec *httptest.ResponseRecorder, want failureWant) apierr.Body {
	t.Helper()
	if rec.Code != want.status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, want.status, rec.Body.String())
	}
	body := decodeAPIError(t, rec)
	if body.Code != want.code {
		t.Errorf("code = %q, want %q", body.Code, want.code)
	}
	if !strings.Contains(body.Message, want.message) {
		t.Errorf("message %q lacks %q", body.Message, want.message)
	}
	if !strings.Contains(body.Hint, want.hint) {
		t.Errorf("hint %q lacks %q", body.Hint, want.hint)
	}
	return body
}

func TestHandlersAnswerNoSimulationWithAPreconditionRefusal(t *testing.T) {
	server, _ := createTestServer(t)
	server.cfg.Stack = nil

	tests := []struct {
		name    string
		method  string
		target  string
		handler func(http.ResponseWriter, *http.Request)
	}{
		{"stats", http.MethodGet, "/api/v1/stats", server.handleStats},
		{"neighbors", http.MethodGet, "/api/v1/neighbors", server.handleNeighbors},
		{"metrics", http.MethodGet, "/metrics", server.handleMetrics},
		{"errors", http.MethodGet, "/api/v1/errors", server.handleErrors},
		{"device action", http.MethodPost, "/api/v1/device-actions", server.handleDeviceAction},
		{"debug level", http.MethodGet, "/api/v1/debug/level", server.handleDebugLevel},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			test.handler(rec, httptest.NewRequest(test.method, test.target, nil))
			assertFailure(t, rec, failureWant{
				status: http.StatusUnprocessableEntity, code: apierr.Precondition,
				message: "No simulation is running.", hint: "niac simulation start",
			})
		})
	}
}

func TestDeviceRoutesRefuseWithTheNextStep(t *testing.T) {
	tests := []struct {
		name   string
		method string
		target string
		body   string
		want   failureWant
	}{
		{
			name: "unknown device", method: http.MethodGet, target: "/api/v1/config/devices/ghost",
			want: failureWant{http.StatusNotFound, apierr.NotFound, "Device ghost does not exist", "Devices page"},
		},
		{
			name:   "duplicate hostname",
			method: http.MethodPost,
			target: "/api/v1/config/devices",
			body:   deviceAddition("router1", ""),
			want: failureWant{
				http.StatusConflict,
				apierr.Conflict,
				"Device router1 already exists",
				"Pick another name.",
			},
		},
		{
			name: "bad hostname", method: http.MethodPost, target: "/api/v1/config/devices",
			body: deviceAddition("bad name!", ""),
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "hostname is not valid", "hostname"},
		},
		{
			name: "empty batch delete", method: http.MethodDelete, target: "/api/v1/config/devices",
			body: `{"hostnames":[]}`,
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "names no devices", "List the hostnames"},
		},
		{
			name: "unparseable YAML edit", method: http.MethodPut, target: "/api/v1/config/devices/router1",
			body: `{"rawYaml":"name: [unterminated"}`,
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "YAML was not accepted", "Fix the finding"},
		},
		{
			name: "single field", method: http.MethodPut, target: "/api/v1/config/devices/router1",
			body: `{"dhcp":{"enabled":true}}`,
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "does not accept: dhcp", "`rawYaml`"},
		},
		{
			name: "single field of a new device", method: http.MethodPost, target: "/api/v1/config/devices",
			body: `{"hostname":"new","rawYaml":"type: router","mac":"02:00:00:00:00:07"}`,
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "does not accept: mac", "`rawYaml`"},
		},
		{
			name: "no device", method: http.MethodPut, target: "/api/v1/config/devices/router1", body: `{}`,
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "no device in it", "`rawYaml`"},
		},
		{
			name: "no new device", method: http.MethodPost, target: "/api/v1/config/devices",
			body: `{"hostname":"new"}`,
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "no device in it", "`rawYaml`"},
		},
		{
			name: "another name", method: http.MethodPut, target: "/api/v1/config/devices/router1",
			body: deviceEdit("router2", "router", ""),
			want: failureWant{http.StatusBadRequest, apierr.InvalidInput, "YAML was not accepted", "Fix the finding"},
		},
		{
			name: "unsupported method", method: http.MethodPatch, target: "/api/v1/config/devices/router1",
			want: failureWant{http.StatusMethodNotAllowed, apierr.InvalidInput, "does not accept PATCH", ""},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := newDeviceTestServer(t)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(test.method, test.target, strings.NewReader(test.body))
			req.Header.Set("If-Match", anyRevision)
			server.handleDevicesV2(rec, req)
			assertFailure(t, rec, test.want)
		})
	}
}

func TestDeviceYAMLEditFailureKeepsTheSourceLine(t *testing.T) {
	server := newDeviceTestServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/config/devices/router1",
		strings.NewReader(`{"rawYaml":"name: router1\ntype: [unterminated"}`))
	req.Header.Set("If-Match", anyRevision)
	server.handleDevicesV2(rec, req)

	body := assertFailure(t, rec, failureWant{
		status: http.StatusBadRequest, code: apierr.InvalidInput,
		message: "YAML was not accepted", hint: "Fix the finding",
	})
	if len(body.Details) == 0 || !strings.Contains(body.Details[0].Field, "line ") {
		t.Fatalf("details %+v do not carry the source line", body.Details)
	}
}

func TestDeviceActionRefusalsNameTheDevice(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want failureWant
	}{
		{
			"unknown action", devicestate.ErrDeviceActionInvalid,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "Action reboot is not one", "Fault injection page"},
		},
		{
			"cannot be observed", protocols.ErrDeviceActionUnobservable,
			failureWant{http.StatusConflict, apierr.Conflict, "Device gw cannot show the effect of reboot", "target"},
		},
		{
			"history full", devicestate.ErrDeviceActionLimit,
			failureWant{http.StatusTooManyRequests, apierr.RateLimited, "Too many device actions", "Wait a moment"},
		},
		{
			"unknown device", errors.New("device not found"),
			failureWant{http.StatusNotFound, apierr.NotFound, "Device gw does not exist", "Fault injection page"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeAPIError(rec, httptest.NewRequest(http.MethodPost, "/", nil),
				deviceActionRefusal(test.err, deviceActionRequest{Device: "gw", Action: "reboot"}))
			assertFailure(t, rec, test.want)
		})
	}
}

func TestFaultRefusalsSayWhatToChange(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want failureWant
	}{
		{
			"device missing",
			protocols.ErrFaultDeviceNotFound,
			failureWant{
				http.StatusNotFound,
				apierr.NotFound,
				"not a device in the running simulation",
				"Fault injection page",
			},
		},
		{
			"address matches two", protocols.ErrFaultDeviceAmbiguous,
			failureWant{http.StatusConflict, apierr.Conflict, "more than one device", "by name"},
		},
		{
			"no counters", protocols.ErrFaultUnobservable,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "no SNMP interface counters", "switch or router"},
		},
		{
			"no PSE port", protocols.ErrFaultNoPSEPort,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "synthesized PoE port", "PoE budget"},
		},
		{
			"service absent", fmt.Errorf("device gw: %w", protocols.ErrFaultServiceAbsent),
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "does not run the service", "Pick a device"},
		},
		{
			"conflict peer absent", protocols.ErrFaultConflictAbsent,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "active peer", "same segment"},
		},
		{
			"interface missing",
			devicestate.ErrInterfaceNotFound,
			failureWant{
				http.StatusBadRequest,
				apierr.InvalidInput,
				"no interface with that name",
				"Fault injection page",
			},
		},
		{
			"unknown type", errInterfaceFaultTypeInvalid,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "not one NIAC supports", "Fault injection page"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeInterfaceFaultError(rec, httptest.NewRequest(http.MethodPost, "/", nil), test.err)
			assertFailure(t, rec, test.want)
		})
	}
}

// The handler knows every fault type's maximum, and the stores take that much.
// Otherwise a value that the handler lets through would come back from the store
// as a fault of the daemon.
func TestEveryFaultTypeRefusesMoreThanItsMaximum(t *testing.T) {
	type faultType struct {
		label, iface string
		maximum      int
		set          func(value int) error
	}
	store := devicestate.NewStore(devicestate.Identity{})
	var types []faultType
	for _, definition := range devicestate.InterfaceFaultDefinitions() {
		types = append(types, faultType{
			definition.Label, "eth0", errorInjectionMaximum(definition.Label),
			func(value int) error { return store.SetInterfaceFault("eth0", definition.Type, value) },
		})
	}
	for _, definition := range devicestate.DeviceFaultDefinitions() {
		types = append(types, faultType{
			definition.Label, "", definition.MaxValue,
			func(value int) error { return store.SetDeviceFault(definition.Type, value) },
		})
	}
	server, _ := createTestServer(t)
	for _, test := range types {
		t.Run(test.label, func(t *testing.T) {
			request, err := json.Marshal(errorInjectionRequest{
				Device: "gw", Interface: test.iface, ErrorType: test.label, Value: new(test.maximum + 1),
			})
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			server.handleErrorInjection(rec,
				httptest.NewRequest(http.MethodPost, "/api/v1/errors", bytes.NewReader(request)), nil)
			body := assertFailure(t, rec, failureWant{
				http.StatusBadRequest, apierr.InvalidInput, "outside the range",
				fmt.Sprintf("between 0 and %d.", test.maximum),
			})
			if body.Text == nil || body.Text.Code != string(i18n.RefusedFaultValueOutOfRange) {
				t.Errorf("text = %+v, want %s", body.Text, i18n.RefusedFaultValueOutOfRange)
			}
			if err = test.set(test.maximum); errors.Is(err, devicestate.ErrFaultValueInvalid) {
				t.Errorf("the store refuses %d, which the handler lets through", test.maximum)
			}
		})
	}
}

func TestInputRefusalsOnSmallRoutes(t *testing.T) {
	server, _ := createTestServer(t)
	tests := []struct {
		name    string
		method  string
		target  string
		body    string
		handler func(http.ResponseWriter, *http.Request)
		want    failureWant
	}{
		{
			"debug level", http.MethodPut, "/api/v1/debug/level", `{"level":"loud"}`, server.handleDebugLevel,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "debug level is not one", "off, basic, info"},
		},
		{
			"debug level method", http.MethodDelete, "/api/v1/debug/level", "", server.handleDebugLevel,
			failureWant{http.StatusMethodNotAllowed, apierr.InvalidInput, "does not accept DELETE", ""},
		},
		{
			"alerts method", http.MethodDelete, "/api/v1/alerts", "", server.handleAlerts,
			failureWant{http.StatusMethodNotAllowed, apierr.InvalidInput, "does not accept DELETE", ""},
		},
		{
			"fault request", http.MethodPost, "/api/v1/errors", `{"errorType":"FCS Errors"}`, server.handleErrors,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "fault request is not valid", "send it again"},
		},
		{
			"clear interface alone",
			http.MethodDelete,
			"/api/v1/errors?interface=eth0",
			"",
			server.handleErrors,
			failureWant{
				http.StatusBadRequest,
				apierr.InvalidInput,
				"only be cleared together with its device",
				"device name",
			},
		},
		{
			"history cursor", http.MethodGet, "/api/v1/history?before=-1", "", server.handleHistory,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "positive run ID", "last run"},
		},
		{
			"files kind", http.MethodGet, "/api/v1/files?kind=nope", "", server.handleFiles,
			failureWant{http.StatusBadRequest, apierr.InvalidInput, "kind parameter is not valid", "snmp, config"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			test.handler(rec, httptest.NewRequest(test.method, test.target, strings.NewReader(test.body)))
			assertFailure(t, rec, test.want)
		})
	}
}

func TestDaemonSideFailuresKeepTheCauseOutOfTheBody(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want failureWant
	}{
		{
			"config save", saveFailure(errors.New("serialize: disk on fire")),
			failureWant{http.StatusInternalServerError, apierr.Internal, "could not be saved", "request ID"},
		},
		{
			"config read",
			configReadFailure(errors.New("reading config: disk on fire"), "The configuration could not be read."),
			failureWant{http.StatusInternalServerError, apierr.Internal, "could not be read", "request ID"},
		},
		{
			"config file gone", configReadFailure(fmt.Errorf("%w: /x", ErrConfigFileNotFound), "unused"),
			failureWant{http.StatusNotFound, apierr.NotFound, "no longer exists on disk", "niac simulation start"},
		},
		{
			"config apply", asAPIError(t, applyFailure(errors.New("apply: disk on fire"))),
			failureWant{http.StatusInternalServerError, apierr.Internal, "could not be applied", "request ID"},
		},
		{
			"file listing", filesFailure(errors.New("walk: disk on fire")),
			failureWant{http.StatusInternalServerError, apierr.Internal, "file list could not be read", "request ID"},
		},
		{
			"replay start", replayStartFailure(errors.New("open: disk on fire")),
			failureWant{http.StatusUnprocessableEntity, apierr.Precondition, "could not be started", "niac status"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			logs := captureLogs(t)
			rec := httptest.NewRecorder()
			writeAPIError(rec, httptest.NewRequest(http.MethodGet, "/", nil), test.err)
			body := assertFailure(t, rec, test.want)
			if strings.Contains(rec.Body.String(), "disk on fire") {
				t.Errorf("body carries the cause: %s", rec.Body.String())
			}
			if test.name == "config file gone" || test.name == "config apply" {
				return // a cause that is classified, or one the daemon withholds from the log
			}
			if !strings.Contains(logs.String(), "disk on fire") ||
				!strings.Contains(logs.String(), "request_id="+body.RequestID) {
				t.Errorf("log lacks the cause under request_id=%s: %s", body.RequestID, logs.String())
			}
		})
	}
}

func asAPIError(t *testing.T, err error) *apierr.Error {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok {
		t.Fatalf("%v is not an *apierr.Error", err)
	}
	return e
}
