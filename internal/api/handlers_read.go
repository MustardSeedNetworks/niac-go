package api

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/buildinfo"
	"github.com/MustardSeedNetworks/roots/pkg/fleet"

	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// handleStats serves whichever session is selected. Prefer
// GET /api/v1/sessions/{id}/stats, which names the session it means instead of
// depending on selection.
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	payload, ok := s.selectedStatsPayload()
	if !ok {
		writeAPIError(w, r, errNoSimulation)

		return
	}

	resolver().WriteJSON(w, r, http.StatusOK, payload)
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

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	cfg := s.readableConfig(r, s.currentConfig())
	if cfg == nil {
		resolver().WriteJSON(w, r, http.StatusOK, []map[string]any{})

		return
	}

	leftOut := s.currentStack().WalkRowsLeftOut()
	devices := make([]map[string]any, 0, len(cfg.Devices))
	for i := range cfg.Devices {
		device := deviceSummary(&cfg.Devices[i])
		if rows, some := leftOut[cfg.Devices[i].Name]; some {
			device["walkRowsLeftOut"] = rows
		}
		devices = append(devices, device)
	}

	resolver().WriteJSON(w, r, http.StatusOK, devices)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	before, err := historyCursor(r)
	if err != nil {
		writeAPIError(w, r, apierr.Invalid("before", "The history cursor must be a positive run ID.",
			"Send the ID of the last run you were shown, or leave it out to start from the newest."))
		return
	}
	if s.cfg.Storage == nil {
		resolver().WriteJSON(w, r, http.StatusOK, []historyRecord{})

		return
	}

	history, err := s.cfg.Storage.ListRunsBefore(historyListLimit, before)
	if err != nil {
		writeAPIError(w, r, internalFault(err, "The run history could not be read."))

		return
	}

	records := make([]historyRecord, len(history))
	for i, run := range history {
		records[i] = newHistoryRecord(run)
	}

	resolver().WriteJSON(w, r, http.StatusOK, records)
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
		methodNotAllowed(w, r)
	}
}

// writeConfigNotLoaded answers a config read or write while no scenario is
// loaded. That is the same idle condition every other runtime route reports,
// not a malformed request.
func writeConfigNotLoaded(w http.ResponseWriter, r *http.Request) {
	writeAPIError(w, r, errNoSimulation)
}

// configReadFailure explains a configuration file that could not be read:
// gone from disk, an operating-system condition the operator can fix, or a
// fault in the daemon (internalMessage says what could not be done).
func configReadFailure(err error, internalMessage string) *apierr.Error {
	if errors.Is(err, ErrConfigFileNotFound) {
		return apierr.Wrap(err, apierr.NotFound,
			"The scenario's configuration file no longer exists on disk.",
			"Restore the file, or start the scenario again with "+
				"`niac simulation start -i <interface> --scenario <name>`.")
	}
	return hostFailure(err, internalMessage)
}

// applyFailure explains a configuration the daemon could not apply to the
// running simulation. The daemon's own refusals keep their code and hint.
func applyFailure(err error) error {
	if _, ok := apierr.As(err); ok {
		return daemonFailure(err)
	}
	return internalFault(daemonCause(err), "The configuration could not be applied to the running simulation.")
}

func (s *Server) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	doc, _, err := s.readConfigDocument()
	if errors.Is(err, ErrConfigPathNotAvailable) {
		writeConfigNotLoaded(w, r)
		return
	}
	if err != nil {
		writeAPIError(w, r, configReadFailure(err, "The configuration could not be read."))

		return
	}

	s.writeConfigDocument(w, r, doc)
}

// writeConfigDocument answers with the document. A read-only token gets no
// revision: it cannot save, and one is a digest of the text it is not shown.
func (s *Server) writeConfigDocument(w http.ResponseWriter, r *http.Request, doc *configDocument) {
	if hidesCredentials(r) {
		doc.Content, doc.Revision = s.readableScenario(r, doc.Path, doc.Content), ""
		doc.SizeBytes = int64(len(doc.Content))
	} else {
		w.Header().Set("ETag", quoteETag(doc.Revision))
	}
	resolver().WriteJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handleConfigUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBodySize)

	if s.configPath() == "" {
		writeConfigNotLoaded(w, r)
		return
	}

	revision, ok := requireIfMatchOrAny(w, r, "configuration")
	if !ok {
		return
	}
	content, ok := s.parseConfigUpdateRequest(w, r)
	if !ok {
		return
	}

	configDir := s.unsavedScenarioDir()
	if path := s.configPath(); path != "" {
		configDir = filepath.Dir(path)
	}
	newCfg, valid := s.validateConfigContent(w, r, content, configDir)
	if !valid {
		return
	}

	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()

	if !s.configIsAt(w, r, revision) {
		return
	}
	if !s.authorizeConfigReplacement(w, r, newCfg) {
		return
	}

	if !s.applyAndSaveConfig(w, r, newCfg, content) {
		return
	}

	doc, _, err := s.readConfigDocument()
	if err != nil {
		writeAPIError(w, r, configReadFailure(err, "The configuration was saved but could not be read back."))
		return
	}
	s.writeConfigDocument(w, r, doc)
}

// configIsAt refuses a save made from another version of the file than the one
// on disk. The caller holds configMutationMu, so the answer stands until its
// own write.
func (s *Server) configIsAt(w http.ResponseWriter, r *http.Request, revision string) bool {
	if revision == anyRevision {
		return true
	}
	current, _, err := s.readConfigDocument()
	if err != nil {
		writeAPIError(w, r, configReadFailure(err, "The configuration could not be read."))
		return false
	}
	if current.Revision != revision {
		writeAPIError(w, r, i18n.RefusedConfigurationStale.Refuse(apierr.Conflict, nil))
		return false
	}
	return true
}

func (s *Server) authorizeConfigReplacement(w http.ResponseWriter, r *http.Request, cfg *config.Config) bool {
	if !s.authorizeConfigEntitlements(w, r, cfg) {
		return false
	}
	if runtimeErr := config.ValidateRuntimeRequirements(cfg); runtimeErr != nil {
		writeAPIError(w, r, apierr.New(apierr.Precondition,
			"The configuration needs something this host does not provide.",
			"Set the environment variable the finding names, then save again.").
			WithDetails(apierr.Detail{Field: "ssh.passwordEnv", Reason: runtimeErr.Error()}))
		return false
	}
	return true
}

func (s *Server) authorizeConfigEntitlements(w http.ResponseWriter, r *http.Request, cfg *config.Config) bool {
	switch err := ValidateConfigDeviceCount(cfg, s.deviceBudget()); {
	case errors.Is(err, ErrSimulationDeviceLimitExceeded):
		writeAPIError(w, r, apierr.Wrap(
			err,
			apierr.Precondition,
			fmt.Sprintf(
				"The configuration holds more devices than the %d this installation supports.",
				s.deviceBudget(),
			),
			"Remove devices from the configuration until it is within the limit, then save again.",
		))
	case err != nil:
		writeAPIError(w, r, internalFault(err, "The configuration's device count could not be checked."))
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
		writeAPIError(w, r, apierr.Invalid("content", "The configuration content is empty.",
			"Write or paste the scenario YAML, then save again."))
		return "", false
	}
	return req.Content, true
}

func (s *Server) validateConfigContent(
	w http.ResponseWriter, r *http.Request, content, configDir string,
) (*config.Config, bool) {
	newCfg, err := s.loadCallerScenario([]byte(content), configDir)
	if err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.ConfigInvalid,
			"The configuration could not be parsed or validated.",
			"Fix the finding listed, then save again.").WithDetails(yamlFinding("", err)))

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
			writeAPIError(w, r, applyFailure(err))
			return false
		}
	}

	if err := s.writeConfigFile(content); err != nil {
		if s.cfg.ApplyConfig != nil && prevCfg != nil {
			_ = s.cfg.ApplyConfig(prevCfg)
		}
		writeAPIError(w, r, saveFailure(err))
		return false
	}
	s.replaceConfig(newCfg)
	return true
}

func replayStartFailure(err error) *apierr.Error {
	if e := classify.Cause(err); e != nil {
		return e
	}
	return apierr.Wrap(err, apierr.Precondition,
		"The replay could not be started.",
		"Check that a simulation is running with `niac status` and that the capture is a readable PCAP, "+
			"then try again.")
}

// filesFailure explains a capture, walk or config folder that could not be
// listed: an operating-system condition the operator can fix, or a daemon fault.
func filesFailure(err error) *apierr.Error {
	return hostFault(err, i18n.RefusedFilesNotListed, nil)
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	// FEATURE #132: Graceful degradation when replay engine is unavailable
	if s.cfg.Replay == nil {
		writeAPIError(w, r, apierr.New(apierr.Unavailable,
			"PCAP replay is not available in this mode.",
			"Start NIAC with a scenario (`niac simulation start -i <interface> --scenario <name>`) to enable replay."))

		return
	}

	switch r.Method {
	case http.MethodGet:
		resolver().WriteJSON(w, r, http.StatusOK, s.cfg.Replay.Status())
	case http.MethodPost:
		// SECURITY FIX #97: Enforce request body size limit for PCAP uploads.
		// Bug #1e: use MaxPCAPUploadBodySize (accounts for base64 + JSON
		// envelope overhead), not the raw-pcap MaxPCAPUploadSize — see the
		// doc comment on MaxPCAPUploadBodySize in server.go.
		var req ReplayRequest
		if !decodeRechecked(w, r, &req, MaxPCAPUploadBodySize) {
			return
		}

		// SECURITY FIX MEDIUM-3: Comprehensive validation
		if validationErrors := validateReplayRequest(req); len(validationErrors) > 0 {
			writeAPIError(w, r, invalid("The replay request is not valid.",
				"Fix the fields listed and send it again.", validationErrors...))

			return
		}

		prepared, err := s.prepareReplayRequest(req)
		if err != nil {
			writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput,
				"The capture to replay could not be used.",
				"Name a PCAP file in one of NIAC's capture folders, or upload the capture with the request.").
				WithField("file"))

			return
		}

		state, err := s.cfg.Replay.Start(prepared)
		if err != nil {
			writeAPIError(w, r, replayStartFailure(err))

			return
		}

		resolver().WriteJSON(w, r, http.StatusOK, state)
	case http.MethodDelete:
		state, err := s.cfg.Replay.Stop()
		if err != nil {
			writeAPIError(w, r, internalFault(err, "The replay could not be stopped."))

			return
		}

		resolver().WriteJSON(w, r, http.StatusOK, state)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		methodNotAllowed(w, r)
	}
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")

	// SECURITY FIX MEDIUM-3: Validate query parameter
	allowedKinds := []string{"", "snmp", "config", "pcap", "walks", "pcaps"}
	if err := validateQueryParam("kind", kind, allowedKinds); err != nil {
		writeAPIError(w, r, invalid("The kind parameter is not valid.",
			"Use one of: snmp, config, pcap, walks, pcaps, or leave it out.", *err))

		return
	}

	entries, err := s.collectFiles(kind)
	if err != nil {
		writeAPIError(w, r, filesFailure(err))

		return
	}

	resolver().WriteJSON(w, r, http.StatusOK, entries)
}

func (s *Server) handleTopology(w http.ResponseWriter, r *http.Request) {
	resolver().WriteJSON(w, r, http.StatusOK, newTopologyResponse(s.currentConfig(), s.currentTopology()))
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
		writeAPIError(w, r, invalid("The format parameter is not valid.",
			"Use one of: json, graphml, dot, or leave it out.", *err))

		return
	}

	graph := s.currentTopology()

	// Note: format is validated above, so only json/graphml/dot can reach here
	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", "attachment; filename=\"topology.json\"")
		resolver().WriteJSON(w, r, http.StatusOK, graph)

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

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	resolver().WriteJSON(w, r, http.StatusOK, map[string]string{"version": s.cfg.Version})
}

// buildVersionHandler serves GET /__version for deployment verification:
// the contract keys plus the full commit, release train, toolchain, platform
// and the active certificate's fingerprint.
func (s *Server) buildVersionHandler() http.Handler {
	const shortCommitLen = 7
	return buildinfo.Handler(
		func() buildinfo.Info {
			return buildinfo.Info{
				Product:     fleet.NIAC,
				Version:     s.cfg.Version,
				Commit:      s.cfg.Commit[:min(len(s.cfg.Commit), shortCommitLen)],
				BuildTime:   s.cfg.BuildTime,
				UIBuildHash: s.cfg.UIBuildHash,
			}.Resolve()
		},
		func() map[string]string {
			return map[string]string{
				"commitFull":     s.cfg.Commit,
				"releaseTrain":   s.cfg.ReleaseTrain,
				"goVersion":      runtime.Version(),
				"platform":       runtime.GOOS + "/" + runtime.GOARCH,
				"tlsFingerprint": s.tlsFingerprintForResponse(),
				// A restart changes it: the client waiting out a restart
				// polls until it differs.
				"startedAt": s.startedAt(),
			}
		},
	)
}

func (s *Server) handleNeighbors(w http.ResponseWriter, r *http.Request) {
	// SECURITY FIX #161: Thread-safe access to Stack
	stack := s.currentStack()
	if stack == nil {
		writeAPIError(w, r, errNoSimulation)

		return
	}

	neighbors := stack.GetNeighbors()
	if neighbors == nil {
		neighbors = []protocols.NeighborRecord{}
	}

	resolver().WriteJSON(w, r, http.StatusOK, neighbors)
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
		writeAPIError(w, r, invalid("The filter parameter is not valid.",
			"Use one of: usable, all, or leave it out.", *err))

		return
	}

	// pcap is asked on every request, so an interface created after the
	// daemon started (a feth or veth pair) is listed as soon as it exists.
	ifaces, err := capture.GetAllInterfaces()
	if err != nil {
		writeAPIError(w, r, HostInterfaceListFailure(err))

		return
	}

	resolver().WriteJSON(w, r, http.StatusOK, map[string]any{"interfaces": hostInterfaces(ifaces, s.attachmentPolicies(), filter == "usable")})
}

// HostInterfaceListFailure classifies a failure to list the host's capture
// interfaces. A host without Npcap is the operator's to fix, so it is a
// precondition naming Npcap; anything else is an internal fault.
func HostInterfaceListFailure(err error) *apierr.Error {
	if errors.Is(err, capture.ErrCaptureLibraryMissing) {
		return apierr.Wrap(err, apierr.Precondition,
			"The network interfaces could not be listed because Npcap is not installed.",
			capture.CaptureLibraryHint)
	}
	return internalFault(err, "The network interfaces could not be listed.")
}

// HostInterface is one interface a simulation could bind, with what the
// operator needs to choose it: whether policy approves it and whether it can
// carry traffic right now.
type HostInterface struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Addresses   []string `json:"addresses"`
	// Approved lists the attachment-policy bindings for this interface;
	// empty means the policy approves none.
	Approved []AttachmentPolicy `json:"approved"`
	// Present is false for an approved interface this host does not have.
	Present bool `json:"present"`
	// Up and Link are the interface's state, when the host reports one.
	Up   bool `json:"up"`
	Link bool `json:"link"`
	// Kind is wired, wireless or loopback; empty for an approved interface
	// this host does not have.
	Kind string `json:"kind,omitempty"`
}

// kindRank orders interface kinds for the picker; an unknown kind sorts last.
func kindRank(kind string) int {
	order := []string{capture.KindWired, capture.KindWireless, capture.KindLoopback}
	if rank := slices.Index(order, kind); rank >= 0 {
		return rank
	}
	return len(order)
}

// hostInterfaces lists approved interfaces first, then the rest. usableOnly
// keeps the ethernet/Wi-Fi/loopback names plus anything the operator
// approved, whatever its name: approving it is the operator saying it is usable.
func hostInterfaces(
	devices []capture.PcapInterface, policies []AttachmentPolicy, usableOnly bool,
) []HostInterface {
	approved := make(map[string][]AttachmentPolicy)
	for _, policy := range policies {
		approved[policy.Interface] = append(approved[policy.Interface], policy)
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
			Kind: capture.InterfaceKind(device),
			// Windows capture names are not ones net knows; report them usable
			// rather than guess.
			Up: true, Link: true,
		}
		if entry.Approved == nil {
			entry.Approved = []AttachmentPolicy{}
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
	// Approved first, then wired before Wi-Fi before loopback: a tester is
	// cabled to a wired port, so that is the one to find first.
	slices.SortStableFunc(result, func(a, b HostInterface) int {
		switch {
		case len(a.Approved) > 0 && len(b.Approved) == 0:
			return -1
		case len(a.Approved) == 0 && len(b.Approved) > 0:
			return 1
		}
		if byKind := cmp.Compare(kindRank(a.Kind), kindRank(b.Kind)); byKind != 0 {
			return byKind
		}
		return strings.Compare(a.Name, b.Name)
	})
	return result
}

func (s *Server) handleRuntime(w http.ResponseWriter, r *http.Request) {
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
		resolver().WriteJSON(w, r, http.StatusOK, map[string]any{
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

	resolver().WriteJSON(w, r, http.StatusOK, runtimeInfo)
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
		writeAPIError(w, r, internalFault(err, "A CSRF token could not be issued."))

		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, map[string]string{
		"token": token,
	})
}
