package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// handleStats serves whichever session is selected. Prefer
// GET /api/v1/sessions/{id}/stats, which names the session it means instead of
// depending on selection.
func (s *Server) handleStats(w http.ResponseWriter, _ *http.Request) {
	payload, ok := s.selectedStatsPayload()
	if !ok {
		http.Error(w, "no simulation running", http.StatusServiceUnavailable)

		return
	}

	s.writeJSON(w, payload)
}

// getDeviceProtocols extracts the list of enabled protocols for a device.
func getDeviceProtocols(dev *config.Device) []string {
	protos := make([]string, 0, protocolCapacity)

	if dev.SNMPConfig.Community != "" || dev.SNMPConfig.WalkFile != "" {
		protos = append(protos, "SNMP")
	}

	if dev.DHCPConfig != nil {
		protos = append(protos, "DHCP")
	}

	if dev.DNSConfig != nil {
		protos = append(protos, "DNS")
	}

	if dev.HTTPConfig != nil {
		protos = append(protos, "HTTP")
	}

	if dev.FTPConfig != nil {
		protos = append(protos, "FTP")
	}

	if dev.LLDPConfig != nil && dev.LLDPConfig.Enabled {
		protos = append(protos, "LLDP")
	}

	if dev.CDPConfig != nil && dev.CDPConfig.Enabled {
		protos = append(protos, "CDP")
	}

	return protos
}

// ipAddressesToStrings converts a slice of [net.IP] to string representations.
func ipAddressesToStrings(ips []net.IP) []string {
	result := make([]string, 0, len(ips))
	for _, ip := range ips {
		result = append(result, ip.String())
	}

	return result
}

// deviceSummary builds the JSON view of a device shared by /api/v1/devices and
// /api/v1/segments: name/type/ips/protocols, plus MAC + vendor/model when the
// YAML sets them (otherwise they would be invisible to operators browsing the
// device or segment lists).
func deviceSummary(dev *config.Device) map[string]any {
	entry := map[string]any{
		"name":      dev.Name,
		"type":      dev.Type,
		"ips":       ipAddressesToStrings(dev.IPAddresses),
		"protocols": getDeviceProtocols(dev),
	}
	if len(dev.MACAddress) > 0 {
		entry["mac"] = dev.MACAddress.String()
	}
	if len(dev.Properties) > 0 {
		entry["properties"] = dev.Properties
		if v, ok := dev.Properties["vendor"]; ok && v != "" {
			entry["vendor"] = v
		}
		if m, ok := dev.Properties["model"]; ok && m != "" {
			entry["model"] = m
		}
	}

	return entry
}

func (s *Server) handleDevices(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	if cfg == nil {
		s.writeJSON(w, []map[string]any{})

		return
	}

	devices := make([]map[string]any, 0, len(cfg.Devices))
	for i := range cfg.Devices {
		devices = append(devices, deviceSummary(&cfg.Devices[i]))
	}

	s.writeJSON(w, devices)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	before, err := historyCursor(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_cursor", "before must be a positive run ID", nil)
		return
	}
	if s.cfg.Storage == nil {
		s.writeJSON(w, []historyRecord{})

		return
	}

	history, err := s.cfg.Storage.ListRunsBefore(historyListLimit, before)
	if err != nil {
		// SECURITY FIX MEDIUM-6: Don't expose internal error details
		s.logger.ErrorContext(r.Context(), "[API] Failed to list run history", "error", err)
		writeError(w, r, http.StatusInternalServerError, "storage_error",
			"Failed to retrieve run history", nil)

		return
	}

	records := make([]historyRecord, len(history))
	for i, run := range history {
		records[i] = newHistoryRecord(run)
	}

	s.writeJSON(w, records)
}

// historyRecord is the wire shape of a stored run. The stored record carries a
// time.Duration, which encoding/json writes as nanoseconds with no unit on the
// wire, so the API states milliseconds explicitly instead.
type historyRecord struct {
	ID              uint64    `json:"id"`
	StartedAt       time.Time `json:"startedAt"`
	DurationMS      int64     `json:"durationMs"`
	Interface       string    `json:"interface"`
	ConfigName      string    `json:"configName"`
	DeviceCount     int       `json:"deviceCount"`
	PacketsSent     uint64    `json:"packetsSent"`
	PacketsReceived uint64    `json:"packetsReceived"`
	Errors          uint64    `json:"errors"`
}

func newHistoryRecord(run storage.RunRecord) historyRecord {
	return historyRecord{
		ID:              run.ID,
		StartedAt:       run.StartedAt,
		DurationMS:      run.Duration.Milliseconds(),
		Interface:       run.Interface,
		ConfigName:      run.ConfigName,
		DeviceCount:     run.DeviceCount,
		PacketsSent:     run.PacketsSent,
		PacketsReceived: run.PacketsReceived,
		Errors:          run.Errors,
	}
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleConfigGet(w, r)
	case http.MethodPut, http.MethodPatch, http.MethodPost:
		s.handleConfigUpdate(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT, PATCH, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// writeConfigNotLoaded answers a config read or write while no scenario is
// loaded. That is the same idle condition every other runtime route reports
// as 503, not a malformed request.
func writeConfigNotLoaded(w http.ResponseWriter, r *http.Request) {
	writeError(w, r, http.StatusServiceUnavailable, "no_active_simulation",
		"No scenario is loaded", nil)
}

func (s *Server) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	doc, status, err := s.readConfigDocument()
	if errors.Is(err, ErrConfigPathNotAvailable) {
		writeConfigNotLoaded(w, r)
		return
	}
	if err != nil {
		// SECURITY FIX MEDIUM-6: Don't expose internal error details
		s.logger.ErrorContext(r.Context(), "[API] Failed to read config", "error", err)
		writeError(w, r, status, "config_read_failed",
			"Failed to read configuration", nil)

		return
	}

	s.writeJSON(w, doc)
}

func (s *Server) handleConfigUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBodySize)

	if s.configPath() == "" {
		writeConfigNotLoaded(w, r)
		return
	}

	content, ok := s.parseConfigUpdateRequest(w, r)
	if !ok {
		return
	}

	newCfg, valid := s.validateConfigContent(w, r, content)
	if !valid {
		return
	}

	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()

	if !s.authorizeConfigReplacement(w, r, newCfg) {
		return
	}

	if !s.applyAndSaveConfig(w, r, newCfg, content) {
		return
	}

	doc, status, err := s.readConfigDocument()
	if err != nil {
		s.logger.ErrorContext(r.Context(), "[API] Failed to read updated config", "error", err)
		writeError(w, r, status, "config_read_failed",
			"Configuration updated but failed to retrieve", nil)
		return
	}
	s.writeJSON(w, doc)
}

func (s *Server) authorizeConfigReplacement(w http.ResponseWriter, r *http.Request, cfg *config.Config) bool {
	if !s.authorizeConfigEntitlements(w, r, cfg) {
		return false
	}
	if runtimeErr := config.ValidateRuntimeRequirements(cfg); runtimeErr != nil {
		writeError(w, r, http.StatusBadRequest, "runtime_requirements_unmet",
			"Configuration runtime requirements are not met",
			[]ErrorDetail{{Field: "ssh.passwordEnv", Issue: runtimeErr.Error()}})
		return false
	}
	return true
}

func (s *Server) authorizeConfigEntitlements(w http.ResponseWriter, r *http.Request, cfg *config.Config) bool {
	switch err := ValidateConfigDeviceCount(cfg, s.deviceBudget()); {
	case errors.Is(err, ErrSimulationDeviceLimitExceeded):
		writeError(w, r, http.StatusBadRequest, "device_limit_reached",
			"Configuration exceeds the maximum supported device count", nil)
	case err != nil:
		writeError(w, r, http.StatusInternalServerError, "config_authorization_failed",
			"Failed to authorize configuration", nil)
	default:
		return true
	}
	return false
}

func (s *Server) parseConfigUpdateRequest(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		Content string `json:"content"`
	}
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return "", false
	}
	if strings.TrimSpace(req.Content) == "" {
		writeError(w, r, http.StatusBadRequest, "validation_failed", "Configuration content is required", nil)
		return "", false
	}
	return req.Content, true
}

func (s *Server) validateConfigContent(
	w http.ResponseWriter, r *http.Request, content string,
) (*config.Config, bool) {
	newCfg, err := config.LoadYAMLBytes([]byte(content))
	if err != nil {
		s.logger.ErrorContext(r.Context(), "[API] Config validation failed", "error", err)

		line, msg := parseYAMLError(err)
		writeError(w, r, http.StatusBadRequest, "config_invalid", "Configuration validation failed",
			[]ErrorDetail{{Issue: msg, Line: line}})

		return nil, false
	}
	return newCfg, true
}

func (s *Server) applyAndSaveConfig(
	w http.ResponseWriter, r *http.Request, newCfg *config.Config, content string,
) bool {
	prevCfg := s.currentConfig()
	if s.cfg.ApplyConfig != nil {
		if err := s.cfg.ApplyConfig(newCfg); err != nil {
			s.logger.ErrorContext(r.Context(), "[API] Failed to apply config", "error", err)
			writeError(w, r, http.StatusInternalServerError, "config_apply_failed",
				"Failed to apply configuration", nil)
			return false
		}
	}

	if err := s.writeConfigFile(content); err != nil {
		if s.cfg.ApplyConfig != nil && prevCfg != nil {
			_ = s.cfg.ApplyConfig(prevCfg)
		}
		s.logger.ErrorContext(r.Context(), "[API] Failed to write config file", "error", err)
		writeError(w, r, http.StatusInternalServerError, "config_write_failed",
			"Failed to save configuration", nil)
		return false
	}
	s.replaceConfig(newCfg)
	return true
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	// FEATURE #132: Graceful degradation when replay engine is unavailable
	if s.cfg.Replay == nil {
		writeError(
			w,
			r,
			http.StatusServiceUnavailable,
			"replay_unavailable",
			"PCAP replay functionality is not available in this mode. Start niac with a configuration to enable replay.",
			nil,
		)

		return
	}

	switch r.Method {
	case http.MethodGet:
		s.writeJSON(w, s.cfg.Replay.Status())
	case http.MethodPost:
		// SECURITY FIX #97: Enforce request body size limit for PCAP uploads.
		// Bug #1e: use MaxPCAPUploadBodySize (accounts for base64 + JSON
		// envelope overhead), not the raw-pcap MaxPCAPUploadSize — see the
		// doc comment on MaxPCAPUploadBodySize in server.go.
		var req ReplayRequest
		if !decodeJSONStrict(w, r, &req, MaxPCAPUploadBodySize) {
			return
		}

		// SECURITY FIX MEDIUM-3: Comprehensive validation
		if validationErrors := validateReplayRequest(req); len(validationErrors) > 0 {
			writeError(w, r, http.StatusBadRequest, "validation_failed",
				"Replay request validation failed", validationErrors)

			return
		}

		prepared, err := s.prepareReplayRequest(req)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "replay_preparation_failed",
				"Failed to prepare replay request", nil)

			return
		}

		state, err := s.cfg.Replay.Start(prepared)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "replay_start_failed",
				"Failed to start replay", nil)

			return
		}

		s.writeJSON(w, state)
	case http.MethodDelete:
		state, err := s.cfg.Replay.Stop()
		if err != nil {
			// SECURITY FIX MEDIUM-6: Don't expose internal error details
			s.logger.ErrorContext(r.Context(), "[API] Failed to stop replay", "error", err)
			writeError(w, r, http.StatusInternalServerError, "replay_stop_failed",
				"Failed to stop replay", nil)

			return
		}

		s.writeJSON(w, state)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")

	// SECURITY FIX MEDIUM-3: Validate query parameter
	allowedKinds := []string{"", "snmp", "config", "pcap", "walks", "pcaps"}
	if err := validateQueryParam("kind", kind, allowedKinds); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter",
			"Invalid query parameter", []ErrorDetail{*err})

		return
	}

	entries, err := s.collectFiles(kind)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "file_collection_failed",
			"Failed to collect files", nil)

		return
	}

	s.writeJSON(w, entries)
}

func (s *Server) handleTopology(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, s.currentTopology())
}

func (s *Server) handleTopologyExport(w http.ResponseWriter, r *http.Request) {
	// Method gating (GET-only) is enforced declaratively by the route registry.
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}

	// SECURITY FIX MEDIUM-3: Validate format parameter
	allowedFormats := []string{"json", "graphml", "dot"}
	if err := validateQueryParam("format", format, allowedFormats); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter",
			"Invalid format parameter", []ErrorDetail{*err})

		return
	}

	graph := s.currentTopology()

	// Note: format is validated above, so only json/graphml/dot can reach here
	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", "attachment; filename=\"topology.json\"")
		s.writeJSON(w, graph)

	case "graphml":
		w.Header().Set("Content-Type", "application/xml")
		w.Header().Set("Content-Disposition", "attachment; filename=\"topology.graphml\"")
		_, _ = fmt.Fprint(w, graph.ExportGraphML())

	case "dot":
		w.Header().Set("Content-Type", "text/vnd.graphviz")
		w.Header().Set("Content-Disposition", "attachment; filename=\"topology.dot\"")
		_, _ = fmt.Fprint(w, graph.ExportDOT())
	}
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, map[string]string{"version": s.cfg.Version})
}

// handleBuildVersion returns full build information for deployment verification.
// This endpoint is intentionally public (no auth) to allow health checks and
// deployment validation scripts to verify the running version.
func (s *Server) handleBuildVersion(w http.ResponseWriter, _ *http.Request) {
	const shortCommitLen = 7
	commit := s.cfg.Commit
	commitShort := commit
	if len(commit) > shortCommitLen {
		commitShort = commit[:shortCommitLen]
	}

	s.writeJSON(w, map[string]any{
		"version":        s.cfg.Version,
		"commit":         commitShort,
		"commitFull":     commit,
		"buildTime":      s.cfg.BuildTime,
		"releaseTrain":   s.cfg.ReleaseTrain,
		"uiBuildHash":    s.cfg.UIBuildHash,
		"goVersion":      runtime.Version(),
		"platform":       runtime.GOOS + "/" + runtime.GOARCH,
		"tlsFingerprint": s.tlsFingerprintForResponse(),
	})
}

func (s *Server) handleNeighbors(w http.ResponseWriter, _ *http.Request) {
	// SECURITY FIX #161: Thread-safe access to Stack
	stack := s.currentStack()
	if stack == nil {
		http.Error(w, "no simulation running", http.StatusServiceUnavailable)

		return
	}

	neighbors := stack.GetNeighbors()
	if neighbors == nil {
		neighbors = []protocols.NeighborRecord{}
	}

	s.writeJSON(w, neighbors)
}

// handleInterfaces lists the host's capture NICs. It is deliberately
// session-agnostic: the same NICs are available to every session, and a
// daemon runs several at once. It used to mark one NIC "current" from
// s.cfg.Interface, the process-wide selected session's interface, so the
// answer depended on which session happened to be selected rather than on
// the caller. A client that wants the NIC a given session runs on reads it
// from that session's own summary in GET /api/v1/sessions.
//
// The simulated devices' interfaces are a different resource entirely:
// GET /api/v1/sessions/{id}/interfaces.
func (s *Server) handleInterfaces(w http.ResponseWriter, r *http.Request) {
	// Method gating (GET-only) is enforced declaratively by the route registry.
	// Check for filter parameter
	filter := r.URL.Query().Get("filter")

	// SECURITY FIX MEDIUM-3: Validate filter parameter
	allowedFilters := []string{"", "usable", "all"}
	if err := validateQueryParam("filter", filter, allowedFilters); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_parameter",
			"Invalid filter parameter", []ErrorDetail{*err})

		return
	}

	// pcap is asked on every request, so an interface created after the
	// daemon started (a feth or veth pair) is listed as soon as it exists.
	ifaces, err := capture.GetAllInterfaces()
	if err != nil {
		s.logger.ErrorContext(r.Context(), "[API] Failed to list interfaces", "error", err)
		writeError(w, r, http.StatusInternalServerError, "interface_list_failed",
			"Failed to retrieve network interfaces", nil)

		return
	}

	var policies []fabric.PhysicalAttachmentPolicy
	if s.daemon != nil {
		policies = s.daemon.AttachmentPolicies()
	}
	s.writeJSON(w, map[string]any{"interfaces": hostInterfaces(ifaces, policies, filter == "usable")})
}

// HostInterface is one interface a simulation could bind, with what the
// operator needs to choose it: whether policy approves it and whether it can
// carry traffic right now.
type HostInterface struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Addresses   []string `json:"addresses"`
	// Approved lists the attachment-policy bindings for this interface
	// ("direct", "access:200"); empty means the policy approves none.
	Approved []string `json:"approved"`
	// Present is false for an approved interface this host does not have.
	Present bool `json:"present"`
	// Up and Link are the interface's state, when the host reports one.
	Up   bool `json:"up"`
	Link bool `json:"link"`
}

// hostInterfaces lists approved interfaces first, then the rest. usableOnly
// keeps the ethernet/Wi-Fi/loopback names plus anything the operator
// approved, whatever its name: approving it is the operator saying it is usable.
func hostInterfaces(
	devices []capture.PcapInterface, policies []fabric.PhysicalAttachmentPolicy, usableOnly bool,
) []HostInterface {
	approved := make(map[string][]string)
	for _, policy := range policies {
		approved[policy.Interface] = append(approved[policy.Interface], policyBindingLabel(policy))
	}
	result := make([]HostInterface, 0, len(devices)+len(approved))
	seen := make(map[string]bool, len(devices))
	for _, device := range devices {
		seen[device.Name] = true
		if usableOnly && !capture.IsUsableInterface(device.Name) && approved[device.Name] == nil {
			continue
		}
		entry := HostInterface{
			Name: device.Name, Description: device.Description,
			Addresses: make([]string, 0, len(device.Addresses)),
			Approved:  slices.Clip(approved[device.Name]), Present: true,
			// Windows capture names are not ones net knows; report them usable
			// rather than guess.
			Up: true, Link: true,
		}
		if entry.Approved == nil {
			entry.Approved = []string{}
		}
		for _, addr := range device.Addresses {
			entry.Addresses = append(entry.Addresses, addr.IP.String())
		}
		if iface, lookupErr := net.InterfaceByName(device.Name); lookupErr == nil {
			entry.Up = iface.Flags&net.FlagUp != 0
			entry.Link = iface.Flags&net.FlagRunning != 0
		}
		result = append(result, entry)
	}
	for name, bindings := range approved {
		if !seen[name] {
			result = append(result, HostInterface{
				Name: name, Addresses: []string{}, Approved: bindings,
			})
		}
	}
	slices.SortStableFunc(result, func(a, b HostInterface) int {
		switch {
		case len(a.Approved) > 0 && len(b.Approved) == 0:
			return -1
		case len(a.Approved) == 0 && len(b.Approved) > 0:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return result
}

// policyBindingLabel is a policy's binding in the policy-file syntax, without
// the interface: "direct", "access:200", "trunk:200,201".
func policyBindingLabel(policy fabric.PhysicalAttachmentPolicy) string {
	return strings.TrimPrefix(attachpolicy.Format(policy), policy.Interface+"=")
}

func (s *Server) handleRuntime(w http.ResponseWriter, _ *http.Request) {
	// Method gating (GET-only) is enforced declaratively by the route registry.
	// SECURITY FIX #161: Thread-safe access to all config fields
	s.configMu.RLock()
	stack := s.cfg.Stack
	cfg := s.cfg.Config
	iface := s.cfg.Interface
	cfgPath := s.cfg.ConfigPath
	s.configMu.RUnlock()

	if stack == nil {
		// Return a JSON envelope rather than the plain-text "no
		// simulation running" message every other endpoint formerly
		// used. Generic JSON clients (the UI, scripted curl, jq
		// pipelines) couldn't parse the text response and were
		// erroring on a valid not-running state. HTTP 200 + running:
		// false matches the contract the simulation status endpoint
		// already exposes.
		s.writeJSON(w, map[string]any{
			"running":        false,
			"version":        s.cfg.Version,
			"uptime_seconds": time.Since(s.startTime).Seconds(),
		})

		return
	}

	stats := stack.GetStats()

	runtimeInfo := map[string]any{
		"running":          true, // API server is running
		"interface":        iface,
		"config_path":      cfgPath,
		"version":          s.cfg.Version,
		"device_count":     0,
		"packets_sent":     stats.PacketsSent,
		"packets_received": stats.PacketsReceived,
		// Non-zero loss means packets_received is an undercount; the UI and
		// any scraper need both numbers to tell a complete capture apart
		// from a lossy one.
		"packets_dropped":    stats.PacketsDropped,
		"packets_if_dropped": stats.PacketsIfDropped,
		"uptime_seconds":     time.Since(s.startTime).Seconds(),
	}

	if cfg != nil {
		runtimeInfo["device_count"] = len(cfg.Devices)
		runtimeInfo["config_name"] = filepath.Base(cfgPath)
	}

	s.writeJSON(w, runtimeInfo)
}

func (s *Server) handleCSRFToken(w http.ResponseWriter, r *http.Request) {
	// Method gating (GET-only) is enforced declaratively by the route registry.
	// #1257: mint or retrieve a per-session CSRF token keyed by the
	// caller's session or bearer (csrfKey).
	// Same caller fetching twice within the 24h expiry gets the same
	// value, so the UI can cache it.
	key, _ := s.csrfKey(r)
	token, err := s.csrf.GetOrCreate(key)
	if err != nil {
		s.logger.ErrorContext(r.Context(), "[API] CSRF token mint failed", "error", err)
		http.Error(w, "csrf token unavailable", http.StatusInternalServerError)

		return
	}
	s.writeJSON(w, map[string]string{
		"token": token,
	})
}
