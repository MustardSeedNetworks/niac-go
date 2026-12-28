package cliclient

import "context"

// Runtime is the selected simulation's state, as served by /api/v1/runtime.
// It carries the uptime and config identity that /api/v1/stats does not.
type Runtime struct {
	Running     bool    `json:"running"`
	Interface   string  `json:"interface"`
	ConfigName  string  `json:"config_name"`
	ConfigPath  string  `json:"config_path"`
	DeviceCount int     `json:"device_count"`
	Uptime      float64 `json:"uptime_seconds"`
	Version     string  `json:"version"`
	PacketsRX   uint64  `json:"packets_received"`
	PacketsTX   uint64  `json:"packets_sent"`
}

// Runtime reads the selected simulation's state.
func (c *Client) Runtime(ctx context.Context) (*Runtime, error) {
	var runtime Runtime
	if err := c.get(ctx, "/api/v1/runtime", &runtime); err != nil {
		return nil, err
	}

	return &runtime, nil
}

// Session is one running scenario as the daemon reports it.
type Session struct {
	SessionID    string `json:"sessionId"`
	Selected     bool   `json:"selected"`
	Running      bool   `json:"running"`
	PhysicalVLAN int    `json:"physicalVlan"`
	DeviceCount  int    `json:"deviceCount"`
	// DegradedReason says what a running scenario can no longer do.
	DegradedReason string `json:"degradedReason,omitempty"`
}

// Simulations is what the daemon runs, and what it is bringing back.
type Simulations struct {
	Sessions []Session `json:"sessions"`
	Recovery *struct {
		State   string `json:"state"`
		Message string `json:"message"`
	} `json:"recovery"`
	// HistoryAside names the run histories the daemon could not use and set aside.
	HistoryAside []string `json:"historyAside"`
}

// Starting says which saved scenarios are still starting after a restart. It is
// empty when none is.
func (s Simulations) Starting() string {
	if s.Recovery == nil || s.Recovery.State != "starting" {
		return ""
	}
	return s.Recovery.Message
}

// Simulations reads the scenarios the daemon is running or bringing back.
func (c *Client) Simulations(ctx context.Context) (Simulations, error) {
	var state Simulations
	err := c.get(ctx, "/api/v1/simulation", &state)
	return state, err
}

// Sessions lists the scenarios the daemon is running.
func (c *Client) Sessions(ctx context.Context) ([]Session, error) {
	state, err := c.Simulations(ctx)
	return state.Sessions, err
}

// TokenFileProblem returns why no token of the daemon's API token file works, or "".
// Only an administrator may ask.
func (c *Client) TokenFileProblem(ctx context.Context) (string, error) {
	var state struct {
		Problem string `json:"problem"`
	}
	err := c.get(ctx, "/api/v1/api-tokens", &state)

	return state.Problem, err
}
