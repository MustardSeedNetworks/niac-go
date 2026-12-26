package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// handleDevicesV2 handles device CRUD operations
// Routes:
//
//	GET    /api/v1/config/devices           - List all devices
//	GET    /api/v1/config/devices/:id       - Get device by hostname
//	POST   /api/v1/config/devices           - Create new device
//	PUT    /api/v1/config/devices/:id       - Update device
//	DELETE /api/v1/config/devices/:id       - Delete device
//	DELETE /api/v1/config/devices           - Batch delete devices
//	POST   /api/v1/config/devices/:id/clone - Clone device
func (s *Server) handleDevicesV2(w http.ResponseWriter, r *http.Request) {
	// Parse the path to determine action
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/config/devices")
	path = strings.TrimPrefix(path, "/")

	// Split path into segments
	segments := strings.Split(path, "/")
	deviceID := ""
	action := ""

	if len(segments) > 0 && segments[0] != "" {
		deviceID = segments[0]
	}

	if len(segments) > 1 {
		action = segments[1]
	}

	switch {
	case r.Method == http.MethodGet && deviceID == "":
		// List all devices
		s.handleDeviceList(w, r)
	case r.Method == http.MethodGet && deviceID != "":
		// Get single device
		s.handleDeviceGet(w, r, deviceID)
	case r.Method == http.MethodPost && deviceID == "":
		// Create new device
		s.handleDeviceCreate(w, r)
	case r.Method == http.MethodPut && deviceID != "":
		// Update device
		s.handleDeviceUpdate(w, r, deviceID)
	case r.Method == http.MethodDelete && deviceID != "":
		// Delete device
		s.handleDeviceDelete(w, r, deviceID)
	case r.Method == http.MethodDelete && deviceID == "":
		// Batch delete devices
		s.handleDeviceBatchDelete(w, r)
	case r.Method == http.MethodPost && action == "clone":
		// Clone device
		s.handleDeviceClone(w, r, deviceID)
	default:
		w.Header().Set("Allow", "GET, POST, PUT, DELETE")
		methodNotAllowed(w, r)
	}
}

// handleDeviceList returns all devices with full details.
func (s *Server) handleDeviceList(w http.ResponseWriter, r *http.Request) {
	cfg := s.readableConfig(r, s.currentConfig())
	if cfg == nil {
		resolver().WriteJSON(w, r, http.StatusOK, DeviceListResponse{Devices: []DeviceResponse{}, TotalCount: 0})

		return
	}

	// Check if details are requested
	includeDetails := r.URL.Query().Get("details") == "true"
	includeYAML := r.URL.Query().Get("yaml") == "true"

	devices := make([]DeviceResponse, 0, len(cfg.Devices))

	for _, dev := range cfg.Devices {
		resp := deviceToResponse(&dev, includeDetails, includeYAML)
		devices = append(devices, resp)
	}

	resolver().WriteJSON(w, r, http.StatusOK, DeviceListResponse{
		Devices:             devices,
		TotalCount:          len(devices),
		ConfigurationLoaded: true,
	})
}

// handleDeviceGet returns a single device by hostname.
func (s *Server) handleDeviceGet(w http.ResponseWriter, r *http.Request, hostname string) {
	cfg := s.readableConfig(r, s.currentConfig())
	if cfg == nil {
		writeAPIError(w, r, errNoConfigLoaded)

		return
	}

	for _, dev := range cfg.Devices {
		if dev.Name == hostname {
			writeDevice(w, r, &dev, true)

			return
		}
	}

	writeAPIError(w, r, deviceNotFound(hostname))
}

const deviceYAMLHint = "Send the whole device as YAML in `rawYaml`, the form a GET of the device answers."

var errNoDeviceYAML = apierr.Invalid("rawYaml", "The request has no device in it.", deviceYAMLHint)

// decodeDevice is decodeJSONStrict for a device: a field it refuses belongs in
// the device's YAML.
func decodeDevice(w http.ResponseWriter, r *http.Request, dst any) bool {
	err := apierr.DecodeJSON(w, r, dst, MaxRequestBodySize)
	if err == nil {
		return true
	}
	if refusal, ok := errors.AsType[*apierr.Error](err); ok && refusal.Field != "body" {
		refusal.Hint = deviceYAMLHint
	}
	writeAPIError(w, r, err)
	return false
}

// handleDeviceCreate creates a new device.
func (s *Server) handleDeviceCreate(w http.ResponseWriter, r *http.Request) {
	var req DeviceCreateRequest
	if !decodeDevice(w, r, &req) {
		return
	}

	if detail := validateHostname(req.Hostname); detail != nil {
		writeAPIError(w, r, invalidHostname(*detail))
		return
	}
	if req.RawYAML == "" {
		writeAPIError(w, r, errNoDeviceYAML)
		return
	}

	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()

	cfg, err := s.validateDeviceCreatePreconditions(w, r, req.Hostname)
	if err != nil {
		return // Error already written
	}

	newDevice, err := s.createAndSaveDevice(w, r, cfg, req)
	if err != nil {
		return // Error already written
	}

	if s.sseHub != nil {
		s.sseHub.BroadcastLog("info", "Device created: "+req.Hostname)
	}

	resolver().WriteJSON(w, r, http.StatusCreated, deviceToResponse(newDevice, true, false))
}

// validateDeviceCreatePreconditions checks config and device limits.

func (s *Server) handleDeviceUpdate(w http.ResponseWriter, r *http.Request, hostname string) {
	revision, ok := requireIfMatchOrAny(w, r, "device")
	if !ok {
		return
	}
	var req DeviceUpdateRequest
	if !decodeDevice(w, r, &req) {
		return
	}
	if req.RawYAML == "" {
		writeAPIError(w, r, errNoDeviceYAML)
		return
	}

	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()

	cfg := s.currentConfig()
	if cfg == nil {
		writeAPIError(w, r, errNoConfigLoaded)
		return
	}

	deviceIdx := findDeviceIndex(cfg.Devices, hostname)
	if deviceIdx == -1 {
		writeAPIError(w, r, deviceNotFound(hostname))
		return
	}
	if !s.deviceIsAt(&cfg.Devices[deviceIdx], revision) {
		writeAPIError(w, r, i18n.RefusedDeviceStale.Refuse(apierr.Conflict, nil))
		return
	}

	newCfg := *deepCopyConfig(cfg)

	updatedDevice, parseErr := parseDeviceFromYAML(req.RawYAML, hostname, s.authoredBase())
	if parseErr != nil {
		writeAPIError(w, r, invalid("The device YAML was not accepted.",
			"Fix the finding listed and save again.", yamlFinding("", parseErr)))
		return
	}
	newCfg.Devices[deviceIdx] = *updatedDevice
	if validationErr := config.ValidateDeviceManagementRequirements(updatedDevice); validationErr != nil {
		writeAPIError(w, r, invalidManagement(validationErr))
		return
	}

	// The operator authored this block as text, so persist it as text:
	// re-serialising the whole config to store one device's edit deletes the
	// comments and spacing they wrote elsewhere in the file (#2173).
	saveErr := s.saveDeviceEditPreservingText(&newCfg, hostname, req.RawYAML)
	if saveErr != nil {
		writeAPIError(w, r, saveFailure(saveErr))
		return
	}

	if s.sseHub != nil {
		s.sseHub.BroadcastLog("info", "Device updated: "+hostname)
	}

	writeDevice(w, r, &newCfg.Devices[deviceIdx], false)
}

// writeDevice answers with one device and the revision a save of it needs.
func writeDevice(w http.ResponseWriter, r *http.Request, dev *config.Device, includeYAML bool) {
	resp := deviceToResponse(dev, true, includeYAML)
	resp.Revision = deviceRevision(dev)
	if resp.Revision != "" {
		w.Header().Set("ETag", quoteETag(resp.Revision))
	}
	resolver().WriteJSON(w, r, http.StatusOK, resp)
}

// deviceRevision identifies one version of a device by its document, so a change
// to another device leaves it alone. It is empty for a device that does not
// serialize, which no save can name.
func deviceRevision(dev *config.Device) string {
	document, err := serializeDeviceToYAML(dev)
	if err != nil {
		return ""
	}

	return revisionOf(document)
}

// deviceIsAt reports whether a save made from revision may replace dev. The
// configuration's own revision will do as well: the Configuration page edits a
// device in the text of the whole file, and while that has not changed neither
// has the device. The caller holds configMutationMu.
func (s *Server) deviceIsAt(dev *config.Device, revision string) bool {
	if revision == anyRevision || revision == deviceRevision(dev) {
		return true
	}
	current, _, err := s.readConfigDocument()

	return err == nil && current.Revision == revision
}

// removeDeviceByHostname returns devices with the named device removed and
// whether it was found. It is the single code path shared by the single- and
// batch-delete handlers so both apply identical removal semantics.
func removeDeviceByHostname(devices []config.Device, hostname string) ([]config.Device, bool) {
	found := false

	newDevices := make([]config.Device, 0, len(devices))

	for _, dev := range devices {
		if dev.Name == hostname {
			found = true

			continue
		}

		newDevices = append(newDevices, dev)
	}

	return newDevices, found
}

// handleDeviceDelete deletes a single device.
func (s *Server) handleDeviceDelete(w http.ResponseWriter, r *http.Request, hostname string) {
	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()

	cfg := s.currentConfig()
	if cfg == nil {
		writeAPIError(w, r, errNoConfigLoaded)

		return
	}

	newCfg := *deepCopyConfig(cfg)

	newDevices, found := removeDeviceByHostname(newCfg.Devices, hostname)
	if !found {
		writeAPIError(w, r, deviceNotFound(hostname))

		return
	}

	newCfg.Devices = newDevices

	err := s.saveConfig(&newCfg)
	if err != nil {
		writeAPIError(w, r, saveFailure(err))

		return
	}

	// Broadcast change via SSE
	if s.sseHub != nil {
		s.sseHub.BroadcastLog("info", "Device deleted: "+hostname)
	}

	resolver().WriteJSON(w, r, http.StatusOK, map[string]string{
		"status":   "deleted",
		"hostname": hostname,
	})
}

// handleDeviceBatchDelete deletes multiple devices in a single request,
// reporting a per-hostname result rather than failing the whole request when
// some hostnames don't exist. The config is persisted once at the end so the
// batch is a single atomic write instead of N sequential saves.
func (s *Server) handleDeviceBatchDelete(w http.ResponseWriter, r *http.Request) {
	var req DeviceBatchDeleteRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}

	if len(req.Hostnames) == 0 {
		writeAPIError(w, r, apierr.Invalid("hostnames", "The delete request names no devices.",
			"List the hostnames of the devices to delete."))

		return
	}

	if len(req.Hostnames) > maxBatchItems {
		writeAPIError(w, r, apierr.Invalid("hostnames",
			fmt.Sprintf("The delete request names more than the %d devices one request may delete.", maxBatchItems),
			"Split the list into several requests."))

		return
	}

	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()

	cfg := s.currentConfig()
	if cfg == nil {
		writeAPIError(w, r, errNoConfigLoaded)

		return
	}

	newCfg := *deepCopyConfig(cfg)

	results := make([]DeviceBatchDeleteResult, 0, len(req.Hostnames))
	deletedHostnames := make([]string, 0, len(req.Hostnames))

	deleted, failed := 0, 0

	for _, hostname := range req.Hostnames {
		newDevices, found := removeDeviceByHostname(newCfg.Devices, hostname)
		if !found {
			failed++

			results = append(results, DeviceBatchDeleteResult{
				Hostname: hostname,
				Success:  false,
				Error:    fmt.Sprintf("Device '%s' not found", hostname),
			})

			continue
		}

		newCfg.Devices = newDevices
		deleted++

		deletedHostnames = append(deletedHostnames, hostname)
		results = append(results, DeviceBatchDeleteResult{
			Hostname: hostname,
			Success:  true,
		})
	}

	if deleted > 0 {
		if err := s.saveConfig(&newCfg); err != nil {
			writeAPIError(w, r, saveFailure(err))

			return
		}

		if s.sseHub != nil {
			s.sseHub.BroadcastLog("info", "Devices deleted: "+strings.Join(deletedHostnames, ", "))
		}
	}

	resolver().WriteJSON(w, r, http.StatusOK, DeviceBatchDeleteResponse{
		Results: results,
		Deleted: deleted,
		Failed:  failed,
	})
}

// handleDeviceClone clones an existing device.
func (s *Server) handleDeviceClone(w http.ResponseWriter, r *http.Request, hostname string) {
	var req DeviceCloneRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}

	// SECURITY FIX #169: Validate new hostname format
	if detail := validateHostname(req.NewHostname); detail != nil {
		detail.Field = "new_hostname"
		writeAPIError(w, r, invalidHostname(*detail))

		return
	}

	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()

	cfg := s.currentConfig()
	if cfg == nil {
		writeAPIError(w, r, errNoConfigLoaded)
		return
	}
	if err := s.validateDeviceAddition(w, r, cfg, req.NewHostname); err != nil {
		return
	}

	// Find source device
	var sourceDevice *config.Device

	for i := range cfg.Devices {
		if cfg.Devices[i].Name == hostname {
			sourceDevice = &cfg.Devices[i]

			break
		}
	}

	if sourceDevice == nil {
		writeAPIError(w, r, deviceNotFound(hostname))

		return
	}

	// Clone device
	clonedDevice := cloneDevice(sourceDevice, req.NewHostname, req.NewIP, req.NewMAC)
	if validationErr := config.ValidateDeviceManagementRequirements(clonedDevice); validationErr != nil {
		writeAPIError(w, r, invalidManagement(validationErr))
		return
	}

	// Add to config and save
	newCfg := *deepCopyConfig(cfg)
	newCfg.Devices = append(newCfg.Devices, *clonedDevice)

	if err := s.saveConfig(&newCfg); err != nil {
		writeAPIError(w, r, saveFailure(err))

		return
	}

	// Broadcast change via SSE
	if s.sseHub != nil {
		s.sseHub.BroadcastLog("info", fmt.Sprintf("Device cloned: %s -> %s", hostname, req.NewHostname))
	}

	resp := deviceToResponse(clonedDevice, true, false)

	resolver().WriteJSON(w, r, http.StatusCreated, resp)
}

// saveConfig saves the config to file and updates the server state.
