package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// Read surfaces for one named session. Each takes the session resolved by the
// dispatcher, so none of them can reach process-wide runtime state.
//
// A session that exists but has no stack yet is reported as empty rather than
// as an error: the session is real, it simply is not serving anything yet.

func (s *Server) handleSessionTopology(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, newTopologyResponse(session.config(), session.topology()))
}

func (s *Server) handleSessionDevices(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	cfg := s.readableConfig(r, session.config())
	if cfg == nil {
		resolver().WriteJSON(w, r, http.StatusOK, []map[string]any{})
		return
	}
	devices := make([]map[string]any, 0, len(cfg.Devices))
	for index := range cfg.Devices {
		devices = append(devices, deviceSummary(&cfg.Devices[index]))
	}
	resolver().WriteJSON(w, r, http.StatusOK, devices)
}

func (s *Server) handleSessionSegments(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	cfg := s.readableConfig(r, session.config())
	if cfg == nil {
		resolver().WriteJSON(w, r, http.StatusOK, []segmentResponse{})
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, buildSegmentResponses(cfg))
}

func (s *Server) handleSessionNeighbors(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	stack := session.stack()
	if stack == nil {
		resolver().WriteJSON(w, r, http.StatusOK, []protocols.NeighborRecord{})
		return
	}
	neighbors := stack.GetNeighbors()
	if neighbors == nil {
		neighbors = []protocols.NeighborRecord{}
	}
	resolver().WriteJSON(w, r, http.StatusOK, neighbors)
}

// handleSessionClients reports every MAC seen sourcing traffic into this
// session — the answer to "who is attached to this scenario right now". It is
// a wire observation, not configuration: the scenario's own devices are not
// listed, and a client that never DHCPs or advertises discovery still is.
func (s *Server) handleSessionClients(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	stack := session.stack()
	if stack == nil {
		resolver().WriteJSON(w, r, http.StatusOK, []protocols.ObservedClient{})
		return
	}
	clients := stack.GetObservedClients()
	if clients == nil {
		clients = []protocols.ObservedClient{}
	}
	slices.SortFunc(clients, func(a, b protocols.ObservedClient) int {
		return strings.Compare(a.MAC, b.MAC)
	})
	resolver().WriteJSON(w, r, http.StatusOK, clients)
}

// handleSessionNotifications reports what this session's simulated devices
// received from one another: syslog and SNMP notifications whose receiver is a
// simulated collector, and which therefore never reach the wire (#2410).
// ?device= narrows it to one receiver; a name the session does not run is a
// 404 rather than an empty list, so a typo is not mistaken for silence.
func (s *Server) handleSessionNotifications(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	device := r.URL.Query().Get("device")
	if device != "" && findDeviceByName(session.config(), device) == nil {
		writeAPIError(w, r, apierr.New(apierr.NotFound,
			fmt.Sprintf("Device %s does not exist in scenario %s.", device, session.id),
			"Check the spelling against GET /api/v1/sessions/"+session.id+"/devices.").WithField("device"))
		return
	}
	notifications := session.stack().GetReceivedNotifications(device)
	if notifications == nil {
		notifications = []protocols.ReceivedNotification{}
	}
	resolver().WriteJSON(w, r, http.StatusOK, notifications)
}

// sessionInterfaceResponse names the device an interface belongs to, which the
// per-device response does not need but a whole-session listing does.
type sessionInterfaceResponse struct {
	Device      string `json:"device"`
	Name        string `json:"name"`
	Type        string `json:"type,omitempty"`
	AdminStatus string `json:"adminStatus,omitempty"`
	OperStatus  string `json:"operStatus,omitempty"`
}

// handleSessionInterfaces reports the interfaces of the session's simulated
// devices. The unscoped /api/v1/interfaces reports the host's capture NICs,
// which is a different thing entirely and stays where it is.
func (s *Server) handleSessionInterfaces(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	cfg := session.config()
	if cfg == nil {
		resolver().WriteJSON(w, r, http.StatusOK, []sessionInterfaceResponse{})
		return
	}
	interfaces := make([]sessionInterfaceResponse, 0)
	for index := range cfg.Devices {
		device := &cfg.Devices[index]
		for _, iface := range device.Interfaces {
			interfaces = append(interfaces, sessionInterfaceResponse{
				Device:      device.Name,
				Name:        iface.Name,
				Type:        iface.Type,
				AdminStatus: iface.AdminStatus,
				OperStatus:  iface.OperStatus,
			})
		}
	}
	resolver().WriteJSON(w, r, http.StatusOK, interfaces)
}

func (s *Server) handleSessionStats(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	payload, ok := s.sessionStatsPayload(session)
	if !ok {
		writeAPIError(w, r, apierr.New(apierr.Precondition,
			"Scenario "+session.id+" is not serving traffic, so it has no statistics yet.",
			"Start it with `niac simulation start -i <interface> --scenario <name>`, then retry."))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, payload)
}

func (s *Server) handleSessionRuntime(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	if !requireGet(w, r) {
		return
	}
	stack := session.stack()
	if stack == nil {
		resolver().WriteJSON(w, r, http.StatusOK, map[string]any{
			"running":        false,
			"sessionId":      session.id,
			"version":        s.cfg.Version,
			"uptime_seconds": time.Since(s.startTime).Seconds(),
		})
		return
	}
	stats := stack.GetStats()
	deviceCount := 0
	if cfg := session.config(); cfg != nil {
		deviceCount = cfg.DeviceCount()
	}
	runtimeInfo := map[string]any{
		"running":          true,
		"sessionId":        session.id,
		"version":          s.cfg.Version,
		"interface":        session.iface(),
		"config_path":      session.configPath(),
		"device_count":     deviceCount,
		"packets_sent":     stats.PacketsSent,
		"packets_received": stats.PacketsReceived,
		// Non-zero loss means packets_received is an undercount. The
		// unscoped /runtime is the one going away, so the session runtime
		// is the surface that has to carry these.
		"packets_dropped":    stats.PacketsDropped,
		"packets_if_dropped": stats.PacketsIfDropped,
		"uptime_seconds":     time.Since(s.startTime).Seconds(),
	}
	if path := session.configPath(); path != "" {
		runtimeInfo["config_name"] = filepath.Base(path)
	}
	resolver().WriteJSON(w, r, http.StatusOK, runtimeInfo)
}
