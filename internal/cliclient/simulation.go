package cliclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

const (
	csrfEndpoint         = "/api/v1/csrf-token"
	defaultSessionID     = "default"
	maxErrorResponseSize = 64 << 10
)

type csrfTokenResponse struct {
	Token string `json:"token"`
}

type mutation struct {
	method  string
	path    string
	payload []byte
	output  any
}

// SimulationStatus is the daemon's current simulation selection.
type SimulationStatus struct {
	SessionID string              `json:"sessionId"`
	Running   bool                `json:"running"`
	Sessions  []SimulationStatus  `json:"sessions,omitempty"`
	Warnings  []fabric.Diagnostic `json:"warnings,omitempty"`
}

// SimulationRequest identifies a managed scenario the daemon should compile or run.
type SimulationRequest struct {
	SessionID      string                `json:"sessionId,omitempty"`
	Interface      string                `json:"interface"`
	Attachment     string                `json:"attachment,omitempty"`
	AttachmentMode fabric.AttachmentMode `json:"attachmentMode,omitempty"`
	AccessVLAN     uint16                `json:"accessVlan,omitempty"`
	ConfigPath     string                `json:"configPath,omitempty"`
	ConfigData     string                `json:"configData,omitempty"`
	ScenarioName   string                `json:"scenarioName,omitempty"`
	Radios         []RadioBinding        `json:"radios,omitempty"`
}

// RadioBinding assigns one of the daemon host's Wi-Fi interfaces to a radio of
// the scenario.
type RadioBinding struct {
	Device        string `json:"device"`
	Interface     string `json:"interface"`
	HostInterface string `json:"hostInterface"`
}

// PreflightSimulation compiles a scenario without changing daemon state.
func (c *Client) PreflightSimulation(ctx context.Context, request SimulationRequest) (*fabric.Report, error) {
	var report fabric.Report
	if err := c.mutate(ctx, http.MethodPost, "/api/v1/simulation/preflight", request, &report); err != nil {
		return nil, err
	}

	return &report, nil
}

// StartSimulation asks the daemon to start a managed scenario.
func (c *Client) StartSimulation(ctx context.Context, request SimulationRequest) (*SimulationStatus, error) {
	var status SimulationStatus
	if err := c.mutate(ctx, http.MethodPost, "/api/v1/simulation", request, &status); err != nil {
		return nil, err
	}
	targetSession := request.SessionID
	if targetSession == "" {
		targetSession = defaultSessionID
	}
	for index := range status.Sessions {
		if status.Sessions[index].SessionID == targetSession {
			return &status.Sessions[index], nil
		}
	}
	return &status, nil
}

// SelectSimulation makes sessionID the daemon's selected simulation.
func (c *Client) SelectSimulation(ctx context.Context, sessionID string) (*SimulationStatus, error) {
	request := struct {
		SessionID string `json:"sessionId"`
	}{SessionID: sessionID}
	var status SimulationStatus
	if err := c.mutate(ctx, http.MethodPut, "/api/v1/simulation", request, &status); err != nil {
		return nil, err
	}

	return &status, nil
}

// StopSimulation asks the daemon to stop one scenario by session ID. It refuses one that
// is saved nowhere, unless discardUnsaved.
func (c *Client) StopSimulation(ctx context.Context, sessionID string, discardUnsaved bool) error {
	path := "/api/v1/sessions/" + url.PathEscape(sessionID)
	if discardUnsaved {
		path += "?discardUnsaved=true"
	}
	return c.mutate(ctx, http.MethodDelete, path, struct{}{}, nil)
}

// ForgetSavedSession asks the daemon to drop a saved session that failed
// recovery, so it is no longer retried at every restart. It refuses one whose scenario is
// saved nowhere, unless discardUnsaved.
func (c *Client) ForgetSavedSession(ctx context.Context, sessionID string, discardUnsaved bool) error {
	path := "/api/v1/simulation/recovery?sessionId=" + url.QueryEscape(sessionID)
	if discardUnsaved {
		path += "&discardUnsaved=true"
	}
	return c.mutate(ctx, http.MethodDelete, path, struct{}{}, nil)
}

// SaveSessionScenario saves the scenario of a session into the library under a new name, and
// returns why NIAC would refuse to start it as it is.
func (c *Client) SaveSessionScenario(ctx context.Context, sessionID, name string) ([]apierr.Detail, error) {
	request := struct {
		Name        string `json:"name"`
		FromSession string `json:"fromSession"`
	}{name, sessionID}
	var saved struct {
		Problems []apierr.Detail `json:"problems"`
	}
	err := c.mutate(ctx, http.MethodPost, "/api/v1/library/networks", request, &saved)
	return saved.Problems, err
}

func (c *Client) mutate(ctx context.Context, method, path string, input, output any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	payload, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("encode %s request: %w", path, err)
	}
	reloaded := false
	for range 3 {
		// The CSRF token is keyed to the bearer, so it is fetched again after
		// the credential is re-read.
		csrfToken, tokenErr := c.csrfToken(ctx)
		if tokenErr != nil {
			return tokenErr
		}
		request := mutation{method: method, path: path, payload: payload, output: output}
		retry, requestErr := c.sendMutation(ctx, request, csrfToken)
		if errors.Is(requestErr, ErrUnauthorized) && !reloaded && c.reloadToken() {
			reloaded = true
			continue
		}
		if !retry || requestErr == nil {
			return requestErr
		}
	}

	return fmt.Errorf("%w: %s rejected a refreshed CSRF token", ErrRequestFailed, path)
}

func (c *Client) csrfToken(ctx context.Context) (string, error) {
	var response csrfTokenResponse
	if err := c.get(ctx, csrfEndpoint, &response); err != nil {
		return "", fmt.Errorf("get daemon CSRF token: %w", err)
	}
	if response.Token == "" {
		return "", fmt.Errorf("%w: daemon returned an empty CSRF token", ErrRequestFailed)
	}

	return response.Token, nil
}

func (c *Client) sendMutation(ctx context.Context, mutation mutation, csrfToken string) (bool, error) {
	req, err := http.NewRequestWithContext(
		ctx, mutation.method, c.baseURL+mutation.path, bytes.NewReader(mutation.payload),
	)
	if err != nil {
		return false, fmt.Errorf("build request for %s: %w", mutation.path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", csrfToken)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false, c.transportError(mutation.path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return false, decodeMutationResponse(resp.Body, mutation.path, mutation.output)
	}
	return classifyMutationError(resp, mutation.path)
}

func decodeMutationResponse(body io.Reader, path string, output any) error {
	if output == nil {
		return nil
	}
	if err := json.NewDecoder(body).Decode(output); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func classifyMutationError(resp *http.Response, path string) (bool, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorResponseSize))
	if err != nil {
		return false, fmt.Errorf("read %s response: %w", path, err)
	}
	apiErr := parseAPIError(resp.StatusCode, body)
	if apiErr != nil && resp.StatusCode == http.StatusForbidden && strings.EqualFold(apiErr.Field, csrfHeader) {
		return true, fmt.Errorf("%w: stale CSRF token", ErrRequestFailed)
	}
	return false, responseError(resp, path, body, apiErr)
}

// csrfHeader is the field the daemon names when it refuses a CSRF token.
const csrfHeader = "X-CSRF-Token"

// responseError is the error for a refused request. The daemon's own account
// (message, findings, next step) comes first: a 403 can be an interface the
// attachment policy has not approved as easily as a token's scope, and only
// the body says which. A 401 is always this client's credential.
func responseError(resp *http.Response, path string, body []byte, apiErr *APIError) error {
	if resp.StatusCode == http.StatusUnauthorized {
		// The daemon says why and what to do next (setup still pending, or a
		// credential this account cannot read).
		if apiErr != nil {
			return fmt.Errorf("%w: %w", ErrUnauthorized, apiErr)
		}
		return fmt.Errorf("%w: run as the daemon's account or root to use its local credential, "+
			"or set NIAC_API_TOKEN", ErrUnauthorized)
	}
	if apiErr != nil {
		return apiErr
	}
	if resp.StatusCode == http.StatusForbidden {
		return ErrForbidden
	}
	return fmt.Errorf("%w: %s returned %s: %s", ErrRequestFailed, path, resp.Status, body)
}

// parseAPIError reads the daemon's error body (roots apierr), or returns
// nil when the body is not one.
func parseAPIError(status int, body []byte) *APIError {
	var parsed apierr.Body
	if json.Unmarshal(body, &parsed) == nil && parsed.Code != "" && parsed.Message != "" {
		return &APIError{Body: parsed, Status: status}
	}
	return nil
}

// APIError is the daemon's account of a refused request (roots apierr's
// body): a code from the fleet's closed set, what happened, the findings, the
// operator's next step and the request ID the daemon logged the cause under.
type APIError struct {
	apierr.Body

	Status int
}

// Error reads as the operator should see it: what happened, each finding,
// the next step, then the request ID to quote.
func (e *APIError) Error() string {
	text := apierr.New(e.Code, e.Message, e.Hint).WithDetails(e.Details...).Error()
	if e.RequestID != "" {
		text += fmt.Sprintf("\n(daemon answered %d %s, request ID %s)", e.Status, e.Code, e.RequestID)
	}
	return text
}

// Unwrap keeps errors.Is(err, ErrRequestFailed) true for every daemon refusal,
// and errors.Is(err, ErrForbidden) for a 403.
func (e *APIError) Unwrap() []error {
	if e.Status == http.StatusForbidden {
		return []error{ErrRequestFailed, ErrForbidden}
	}
	return []error{ErrRequestFailed}
}
