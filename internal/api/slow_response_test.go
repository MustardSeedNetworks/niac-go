package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// slowPreflightDaemon answers a preflight after the server's write timeout has
// passed, as a 300-device pack on a busy host does.
type slowPreflightDaemon struct {
	preflightDaemon

	delay time.Duration
}

func (d *slowPreflightDaemon) PreflightSimulation(req SimulationRequest) (fabric.Report, error) {
	time.Sleep(d.delay)
	return d.preflightDaemon.PreflightSimulation(req)
}

func (d *slowPreflightDaemon) SimulationAttachments(req SimulationRequest) (SimulationAttachments, error) {
	time.Sleep(d.delay)
	return d.preflightDaemon.SimulationAttachments(req)
}

func (d *slowPreflightDaemon) StartSimulation(req SimulationRequest) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.StartSimulation(req)
}

// A scenario request that outlasts the server's write timeout still gets its
// answer, instead of a dropped connection the browser reads as "unreachable".
func TestSlowScenarioRequestsOutlastTheWriteTimeout(t *testing.T) {
	const writeTimeout = 50 * time.Millisecond
	daemon := &slowPreflightDaemon{delay: 4 * writeTimeout}
	server := &Server{daemon: daemon}
	for path, handler := range map[string]http.HandlerFunc{
		"/api/v1/simulation/preflight":   server.handleSimulationPreflight,
		"/api/v1/simulation/attachments": server.handleSimulationAttachments,
		"/api/v1/simulation":             server.handleSimulationStart,
	} {
		t.Run(path, func(t *testing.T) {
			ts := httptest.NewUnstartedServer(handler)
			ts.Config.WriteTimeout = writeTimeout
			ts.Start()
			defer ts.Close()

			resp, err := http.Post(ts.URL+path, "application/json",
				strings.NewReader(`{"interface":"eth0","configData":"devices: []\n"}`))
			if err != nil {
				t.Fatalf("POST %s: %v (the response was cut off at the write timeout)", path, err)
			}
			defer resp.Body.Close()
			if _, readErr := io.ReadAll(resp.Body); readErr != nil {
				t.Fatalf("read %s: %v", path, readErr)
			}
			if resp.StatusCode >= http.StatusInternalServerError {
				t.Errorf("POST %s = %d", path, resp.StatusCode)
			}
		})
	}
}

// The same, through the registered routes (auth, CSRF, limiter and the
// registrar's own response wrapper) on TLS with HTTP/2, which is what the
// browser talks to: a wrapper that hid the connection would make the deadline
// silently unsettable.
func TestSlowScenarioRequestsOutlastTheWriteTimeoutThroughTheRoutes(t *testing.T) {
	const writeTimeout = 50 * time.Millisecond
	server, _, token := newTestServerWithAuth(t)
	server.daemon = &slowPreflightDaemon{delay: 4 * writeTimeout}
	server.writeLimiter = ratelimit.New(WriteRateLimit, WriteBurst)

	ts := httptest.NewUnstartedServer(server.apiHandler())
	ts.EnableHTTP2 = true
	ts.Config.WriteTimeout = writeTimeout
	ts.StartTLS()
	defer ts.Close()

	for _, path := range []string{
		"/api/v1/simulation/preflight",
		"/api/v1/simulation/attachments",
		"/api/v1/simulation",
	} {
		t.Run(path, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+path,
				strings.NewReader(`{"interface":"eth0","configData":"devices: []\n"}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
			resp, err := ts.Client().Do(req)
			if err != nil {
				t.Fatalf("POST %s: %v (the response was cut off at the write timeout)", path, err)
			}
			defer resp.Body.Close()
			body, readErr := io.ReadAll(resp.Body)
			if readErr != nil {
				t.Fatalf("read %s: %v", path, readErr)
			}
			if resp.ProtoMajor != 2 {
				t.Errorf("POST %s spoke HTTP/%d, want 2", path, resp.ProtoMajor)
			}
			if resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusForbidden ||
				resp.StatusCode == http.StatusUnauthorized {
				t.Errorf("POST %s = %d: %s", path, resp.StatusCode, body)
			}
		})
	}
}
