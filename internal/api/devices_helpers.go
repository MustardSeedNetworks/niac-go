package api

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// errNoConfigLoaded refuses a device read or change while no scenario is loaded.
var errNoConfigLoaded = apierr.New(apierr.Precondition,
	"No scenario is loaded, so there are no devices to read or change.",
	"Start a scenario on the Simulation page or with `niac simulation start -i <interface> --scenario <name>`, "+
		"then retry.")

func deviceNotFound(hostname string) *apierr.Error {
	return apierr.New(apierr.NotFound,
		fmt.Sprintf("Device %s does not exist in the loaded scenario.", hostname),
		"Pick a device from the Devices page.").WithField("hostname")
}

func invalidHostname(finding apierr.Detail) *apierr.Error {
	return invalid("The device hostname is not valid.",
		"Change the hostname as the finding describes and try again.", finding)
}

func invalidManagement(cause error) *apierr.Error {
	return apierr.Wrap(cause, apierr.ConfigInvalid,
		"The device's management settings are not valid.",
		"Fix the finding listed and save again.").
		WithDetails(apierr.Detail{Reason: cause.Error()})
}

// updateFinding names the input a rejected partial update refused, when the
// refusal says which.
func updateFinding(err error) apierr.Detail {
	switch {
	case errors.Is(err, ErrInvalidMACAddress):
		return apierr.Detail{Field: "mac", Reason: err.Error()}
	case errors.Is(err, ErrInvalidIPAddress):
		return apierr.Detail{Field: "ip", Reason: err.Error()}
	}
	return apierr.Detail{Reason: err.Error()}
}

// saveFailure explains a configuration that could not be written back: an
// operating-system condition the operator can fix, or a fault in the daemon.
func saveFailure(err error) *apierr.Error {
	return hostFailure(err, "The configuration could not be saved.")
}

func (s *Server) validateDeviceCreatePreconditions(
	w http.ResponseWriter, r *http.Request, hostname string,
) (*config.Config, error) {
	cfg := s.currentConfig()
	if cfg == nil {
		writeAPIError(w, r, errNoConfigLoaded)
		return nil, errValidationFailed
	}
	if err := s.validateDeviceAddition(w, r, cfg, hostname); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (s *Server) validateDeviceAddition(
	w http.ResponseWriter, r *http.Request, cfg *config.Config, hostname string,
) error {
	deviceCount := cfg.DeviceCount()
	if deviceCount >= s.deviceBudget() {
		writeAPIError(w, r, apierr.New(apierr.Precondition,
			fmt.Sprintf("This installation is at its limit of %d devices.", s.deviceBudget()),
			"Delete a device you no longer need, then add this one again."))
		return errValidationFailed
	}

	if len(cfg.Segments) > 0 {
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			"This configuration is split into segments, so its devices cannot be changed one at a time.",
			"Edit the whole configuration on the Configuration page and save it."))
		return errValidationFailed
	}

	if deviceExists(cfg.Devices, hostname) {
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			fmt.Sprintf("Device %s already exists in the loaded scenario.", hostname),
			"Pick another name.").WithField("hostname"))
		return errValidationFailed
	}
	return nil
}

// deviceExists checks if a device with the given hostname exists.
func deviceExists(devices []config.Device, hostname string) bool {
	return slices.ContainsFunc(devices, func(dev config.Device) bool {
		return dev.Name == hostname
	})
}

func deepCopyConfig(cfg *config.Config) *config.Config {
	if cfg == nil {
		return nil
	}

	copied := *cfg
	copied.Devices = make([]config.Device, len(cfg.Devices))
	for i := range cfg.Devices {
		copied.Devices[i] = *deepCopyDevice(&cfg.Devices[i])
	}

	return &copied
}

func deepCopyDevice(dev *config.Device) *config.Device {
	if dev == nil {
		return nil
	}

	copied := *dev
	copied.MACAddress = copyHardwareAddr(dev.MACAddress)
	copied.MapToIP = copyIP(dev.MapToIP)
	copied.IPAddresses = copyIPSlice(dev.IPAddresses)
	copied.Interfaces = append([]config.Interface(nil), dev.Interfaces...)
	copied.PortChannels = append([]config.PortChannel(nil), dev.PortChannels...)
	copied.TrunkPorts = append([]config.TrunkPort(nil), dev.TrunkPorts...)
	if dev.Properties != nil {
		copied.Properties = make(map[string]string, len(dev.Properties))
		maps.Copy(copied.Properties, dev.Properties)
	}

	return &copied
}

func copyHardwareAddr(addr net.HardwareAddr) net.HardwareAddr {
	if addr == nil {
		return nil
	}

	return append(net.HardwareAddr(nil), addr...)
}

func copyIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}

	return append(net.IP(nil), ip...)
}

func copyIPSlice(ips []net.IP) []net.IP {
	if ips == nil {
		return nil
	}

	copied := make([]net.IP, len(ips))
	for i := range ips {
		copied[i] = copyIP(ips[i])
	}

	return copied
}

// createAndSaveDevice creates a device from request and saves the config.
func (s *Server) createAndSaveDevice(
	w http.ResponseWriter, r *http.Request, cfg *config.Config, req DeviceCreateRequest,
) (*config.Device, error) {
	newDevice, err := createDeviceFromRequest(req, s.authoredBase())
	if err != nil {
		writeAPIError(w, r, invalid("The device could not be created from this request.",
			"Fix the finding listed and add the device again.", yamlFinding("", err)))

		return nil, err
	}

	if validationErr := config.ValidateDeviceManagementRequirements(newDevice); validationErr != nil {
		writeAPIError(w, r, invalidManagement(validationErr))
		return nil, validationErr
	}

	newCfg := *deepCopyConfig(cfg)
	newCfg.Devices = append(newCfg.Devices, *newDevice)

	if saveErr := s.saveConfig(&newCfg); saveErr != nil {
		writeAPIError(w, r, saveFailure(saveErr))
		return nil, saveErr
	}

	return newDevice, nil
}

// authoredBase is what the paths in a device sent to the editor resolve against
// and are confined to.
type authoredBase struct {
	dir   string
	roots []string
}

func (s *Server) authoredBase() authoredBase {
	return authoredBase{dir: s.authoredIncludeDir(), roots: s.scenarioRoots()}
}

func (b authoredBase) resolveWalk(walkFile, deviceName string) (string, error) {
	walkFile = strings.TrimSpace(walkFile)
	if walkFile == "" {
		return "", nil
	}

	return config.ResolveWalkFile(b.dir, b.roots, walkFile, deviceName)
}

// authoredIncludeDir is the directory a device document's relative paths --
// snmp_agent.walk_file above all -- resolve against, and which they are confined
// to. It is the same base the config file's own loader uses: the config's
// resolved include_path when it declares one, and otherwise the directory the
// config lives in.
//
// Getting the base from the loaded config rather than from the config path
// alone is what makes the editor able to save a device it can read. The editor
// posts back the document the daemon serialized (DeviceDetailResponse.rawYaml),
// which carries the *resolved* walk path -- for a library scenario that is
// <root>/walks/x.walk, reached through `include_path: ../walks` from
// <root>/networks. Confining that to <root>/networks would refuse the daemon's
// own read-back.
//
// Without any base at all -- which is what this path had before -- it broke in
// both directions instead: `walk_file: walks/x.walk`, the spelling every config
// file and built-in scenario uses, resolved against the daemon's working directory and
// came back "walk file not found"; and an absolute path anywhere on the host
// was accepted, because the containment check is skipped when there is no base.
func (s *Server) authoredIncludeDir() string {
	if cfg := s.currentConfig(); cfg != nil && cfg.IncludePath != "" {
		// Already absolute: the loader resolves include_path against the
		// config's directory when it builds the Config.
		return cfg.IncludePath
	}
	if path := s.configPath(); path != "" {
		return filepath.Dir(path)
	}
	// No config file to save to. "." still gives the loader a base to confine
	// against, which is what an empty string does not.
	return "."
}

// findDeviceIndex finds the index of a device by hostname, returns -1 if not found.
func findDeviceIndex(devices []config.Device, hostname string) int {
	for i, dev := range devices {
		if dev.Name == hostname {
			return i
		}
	}

	return -1
}

// updateDeviceFromYAML updates a device from raw YAML content.
func updateDeviceFromYAML(rawYAML, hostname string, base authoredBase) (*config.Device, error) {
	if validateErr := validateYAMLInput(rawYAML); validateErr != nil {
		return nil, validateErr
	}

	return parseDeviceFromYAML(rawYAML, hostname, base)
}

// applyPartialDeviceUpdate applies partial updates to a device.
func applyPartialDeviceUpdate(dev *config.Device, req DeviceUpdateRequest, base authoredBase) error {
	if req.Type != "" {
		dev.Type = req.Type
	}

	if req.MAC != "" {
		mac, parseErr := parseMAC(req.MAC)
		if parseErr != nil {
			return parseErr
		}

		dev.MACAddress = mac
	}

	if req.IP != "" {
		ip, parseErr := parseIP(req.IP)
		if parseErr != nil {
			return parseErr
		}

		dev.IPAddresses = []net.IP{ip}
	}

	if err := applyDeviceScalarFields(dev, req.IPs, req.VLAN, req.Babble, req.MapToIP); err != nil {
		return err
	}

	interfaceUpdates := coalesceInterfaceUpdates(req.Interfaces, req.InterfaceDetails)
	if interfaceUpdates != nil {
		interfaces, err := interfaceUpdatesToConfig(interfaceUpdates)
		if err != nil {
			return err
		}
		dev.Interfaces = interfaces
	}
	if req.SNMPAgent != nil {
		if err := applySNMPAgentRequest(dev, req.SNMPAgent, base); err != nil {
			return err
		}
	}
	applyManagementRequests(dev, req.SSH, req.Syslog)
	if err := applyDiscoveryProtocolRequests(dev, req.LLDP, req.CDP, req.EDP, req.FDP, req.STP); err != nil {
		return err
	}

	serviceErr := applyServiceProtocolRequests(
		dev, req.DHCP, req.DHCPv6, req.DNS, req.HTTP, req.FTP, req.NetBIOS,
	)
	if serviceErr != nil {
		return serviceErr
	}

	if err := applyHostProtocolRequests(dev, req.ICMP, req.ICMPv6, req.TTL, req.OSFingerprint, req.IPerf3); err != nil {
		return err
	}

	return nil
}

// applySNMPAgentRequest resolves the walks as loading the device's document
// does: the agent opens whatever path is stored here.
func applySNMPAgentRequest(dev *config.Device, src *SNMPAgentRequest, base authoredBase) error {
	walkFile, err := base.resolveWalk(src.WalkFile, dev.Name)
	if err != nil {
		return err
	}
	walkFiles := make([]string, 0, len(src.WalkFiles))
	for _, walk := range src.WalkFiles {
		resolved, walkErr := base.resolveWalk(walk, dev.Name)
		if walkErr != nil {
			return walkErr
		}
		walkFiles = append(walkFiles, resolved)
	}

	dst := &dev.SNMPConfig
	dst.Community = strings.TrimSpace(src.Community)
	dst.SysName = strings.TrimSpace(src.SysName)
	dst.SysDescr = strings.TrimSpace(src.SysDescr)
	dst.SysContact = strings.TrimSpace(src.SysContact)
	dst.SysLocation = strings.TrimSpace(src.SysLocation)
	dst.WalkFile = walkFile
	dst.WalkFiles = walkFiles
	dst.AddMibs = make([]config.AddMib, 0, len(src.AddMibs))
	for _, mib := range src.AddMibs {
		dst.AddMibs = append(
			dst.AddMibs,
			config.AddMib{OID: mib.OID, Type: mib.Type, Value: mib.Value},
		)
	}

	return nil
}

func applyManagementRequests(
	dev *config.Device,
	ssh *SSHConfigRequest,
	syslog *SyslogConfigRequest,
) {
	if ssh != nil {
		dev.SSHConfig = &config.SSHConfig{
			Enabled: ssh.Enabled, Username: strings.TrimSpace(ssh.Username),
			PasswordEnv: strings.TrimSpace(ssh.PasswordEnv),
		}
	}
	if syslog != nil {
		dev.SyslogConfig = &config.SyslogConfig{
			Enabled: syslog.Enabled, Receivers: append([]string(nil), syslog.Receivers...),
		}
	}
}

func interfaceUpdatesToConfig(updates []DeviceInterfaceUpdate) ([]config.Interface, error) {
	interfaces := make([]config.Interface, 0, len(updates))
	seen := make(map[string]bool, len(updates))

	for _, update := range updates {
		name := strings.TrimSpace(update.Name)
		if name == "" {
			return nil, errors.New("invalid_interface: interface name is required")
		}
		if seen[name] {
			return nil, fmt.Errorf("invalid_interface: duplicate interface %s", name)
		}
		seen[name] = true

		if update.Speed < 0 {
			return nil, fmt.Errorf("invalid_interface: speed must be zero or greater for %s", name)
		}
		if update.Duplex != "" && !isAllowedInterfaceValue(update.Duplex, "full", "half", "auto") {
			return nil, fmt.Errorf(
				"invalid_interface: duplex must be full, half, or auto for %s",
				name,
			)
		}
		if update.AdminStatus != "" && !isAllowedInterfaceValue(update.AdminStatus, "up", "down") {
			return nil, fmt.Errorf(
				"invalid_interface: admin_status must be up or down for %s",
				name,
			)
		}
		if update.OperStatus != "" &&
			!isAllowedInterfaceValue(update.OperStatus, "up", "down", "testing") {
			return nil, fmt.Errorf(
				"invalid_interface: oper_status must be up, down, or testing for %s",
				name,
			)
		}

		interfaces = append(interfaces, config.Interface{
			Name:        name,
			Speed:       update.Speed,
			Duplex:      strings.ToLower(strings.TrimSpace(update.Duplex)),
			AdminStatus: strings.ToLower(strings.TrimSpace(update.AdminStatus)),
			OperStatus:  strings.ToLower(strings.TrimSpace(update.OperStatus)),
			Description: strings.TrimSpace(update.Description),
			VLANs:       update.VLANs,
		})
	}

	return interfaces, nil
}

func coalesceInterfaceUpdates(
	interfaces, interfaceDetails []DeviceInterfaceUpdate,
) []DeviceInterfaceUpdate {
	if interfaceDetails != nil {
		return interfaceDetails
	}
	return interfaces
}

func isAllowedInterfaceValue(value string, allowed ...string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return slices.Contains(allowed, value)
}

// saveDeviceEditPreservingText persists a single device's edit as a byte
// splice of the file on disk, so the comments and spacing an operator wrote
// everywhere else in the config survive. Re-serialising the whole config to
// store one device's change deletes them silently, which is what a per-device
// save used to do once it stopped going through the whole-config endpoint
// (#2173).
//
// It falls back to saveConfig when the device's block cannot be located or the
// splice would not parse back to the same devices: a re-serialised file is
// still correct, just less faithful, and that beats writing a file we cannot
// account for. Partial (non-YAML) device updates stay on saveConfig — they
// carry no operator text for that device.
func (s *Server) saveDeviceEditPreservingText(cfg *config.Config, hostname, rawYAML string) error {
	source, readErr := os.ReadFile(s.configPath())
	if readErr != nil {
		return s.saveConfig(cfg)
	}

	fragment, found := config.FindDeviceFragment(string(source), hostname)
	if !found {
		s.logger.Warn("[API] Device block not found in the config text; re-serialising",
			"device", hostname)

		return s.saveConfig(cfg)
	}

	spliced := config.SpliceDeviceFragment(string(source), fragment, rawYAML)
	if !sameDeviceNames(spliced, cfg) {
		s.logger.Warn("[API] Spliced config did not describe the same devices; re-serialising",
			"device", hostname)

		return s.saveConfig(cfg)
	}

	if writeErr := s.writeConfigFile(spliced); writeErr != nil {
		return writeErr
	}

	s.replaceConfig(cfg)

	if s.cfg.ApplyConfig != nil {
		if applyErr := s.cfg.ApplyConfig(cfg); applyErr != nil {
			s.logger.Warn("[API] Failed to apply config", "error", applyErr)
		}
	}

	return nil
}

// sameDeviceNames reports whether spliced YAML still lists exactly the devices
// cfg does, in order. The splice is textual, so this is what proves the file
// about to be written still describes the configuration that was validated.
func sameDeviceNames(spliced string, cfg *config.Config) bool {
	var probe struct {
		Devices []struct {
			Name string `yaml:"name"`
		} `yaml:"devices"`
	}

	if err := yaml.Unmarshal([]byte(spliced), &probe); err != nil {
		return false
	}

	if len(probe.Devices) != len(cfg.Devices) {
		return false
	}

	for i := range probe.Devices {
		if probe.Devices[i].Name != cfg.Devices[i].Name {
			return false
		}
	}

	return true
}

func (s *Server) saveConfig(cfg *config.Config) error {
	// A device added or edited here may leave a discovery protocol to the fleet.
	cfg.ApplyDiscoveryDefaults()

	// Serialize to YAML
	yamlContent, err := serializeConfigToYAML(cfg)
	if err != nil {
		return err
	}

	// Write to file
	if writeErr := s.writeConfigFile(yamlContent); writeErr != nil {
		return writeErr
	}

	// Update in-memory config
	s.replaceConfig(cfg)

	// Apply config if handler is set
	if s.cfg.ApplyConfig != nil {
		applyErr := s.cfg.ApplyConfig(cfg)
		if applyErr != nil {
			s.logger.Warn("[API] Failed to apply config", "error", applyErr)
			// Don't fail - file is saved, runtime may be restarted
		}
	}

	return nil
}

func createDeviceFromRequest(req DeviceCreateRequest, base authoredBase) (*config.Device, error) {
	dev := &config.Device{
		Name: req.Hostname,
		Type: req.Type,
	}

	if req.MAC != "" {
		mac, err := parseMAC(req.MAC)
		if err != nil {
			return nil, err
		}

		dev.MACAddress = mac
	}

	if req.IP != "" {
		ip, err := parseIP(req.IP)
		if err != nil {
			return nil, err
		}

		dev.IPAddresses = []net.IP{ip}
	}

	if err := applyDeviceScalarFields(dev, req.IPs, req.VLAN, req.Babble, req.MapToIP); err != nil {
		return nil, err
	}

	interfaceUpdates := coalesceInterfaceUpdates(req.Interfaces, req.InterfaceDetails)
	if interfaceUpdates != nil {
		interfaces, err := interfaceUpdatesToConfig(interfaceUpdates)
		if err != nil {
			return nil, err
		}
		dev.Interfaces = interfaces
	}
	if req.SNMPAgent != nil {
		if err := applySNMPAgentRequest(dev, req.SNMPAgent, base); err != nil {
			return nil, err
		}
	}
	applyManagementRequests(dev, req.SSH, req.Syslog)
	if err := applyDiscoveryProtocolRequests(dev, req.LLDP, req.CDP, req.EDP, req.FDP, req.STP); err != nil {
		return nil, err
	}

	serviceErr := applyServiceProtocolRequests(
		dev, req.DHCP, req.DHCPv6, req.DNS, req.HTTP, req.FTP, req.NetBIOS,
	)
	if serviceErr != nil {
		return nil, serviceErr
	}

	if err := applyHostProtocolRequests(dev, req.ICMP, req.ICMPv6, req.TTL, req.OSFingerprint, req.IPerf3); err != nil {
		return nil, err
	}

	if req.RawYAML != "" {
		parsed, err := parseDeviceFromYAML(req.RawYAML, req.Hostname, base)
		if err != nil {
			return nil, err
		}

		return parsed, nil
	}

	return dev, nil
}

func parseMAC(s string) (net.HardwareAddr, error) {
	mac, err := net.ParseMAC(s)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidMACAddress, s)
	}

	return mac, nil
}

func parseIP(s string) (net.IP, error) {
	ip := net.ParseIP(s)
	if ip == nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidIPAddress, s)
	}

	return ip, nil
}

// parseDeviceFromYAML reads one device document the way the rest of the product
// reads a config. It used to have its own reader that understood two fields, so
// an operator who edited one line in the device editor got a device with its
// addresses, agent and interfaces silently dropped - the read path serializes
// all of them and the write path threw them away.
func parseDeviceFromYAML(yamlStr, hostname string, base authoredBase) (*config.Device, error) {
	// SECURITY FIX #153: Validate YAML input before parsing
	if validateErr := validateYAMLInput(yamlStr); validateErr != nil {
		return nil, fmt.Errorf("YAML validation failed: %w", validateErr)
	}
	var depthCheck map[string]any
	if unmarshalErr := yaml.Unmarshal([]byte(yamlStr), &depthCheck); unmarshalErr != nil {
		return nil, fmt.Errorf("invalid YAML: %w", unmarshalErr)
	}
	// SECURITY FIX #153: Check YAML depth to prevent DoS attacks
	if depthErr := checkYAMLDepth(depthCheck, 0); depthErr != nil {
		return nil, depthErr
	}

	// KnownFields, because this is the device editor's save path: a key the
	// authored Device does not declare is a misnamed field, and dropping it
	// silently is the failure this whole rewrite exists to remove. The loader
	// below is strict too, but it never sees the key -- the re-encode only
	// carries fields that decoded here.
	var authored converter.Device
	decoder := yaml.NewDecoder(strings.NewReader(yamlStr))
	decoder.KnownFields(true)
	if unmarshalErr := decoder.Decode(&authored); unmarshalErr != nil && !errors.Is(unmarshalErr, io.EOF) {
		return nil, fmt.Errorf("invalid device: %w", unmarshalErr)
	}
	// The request names the device; that is what a rename and a clone rely on.
	authored.Name = hostname

	document, marshalErr := yaml.Marshal(converter.Config{Devices: []converter.Device{authored}})
	if marshalErr != nil {
		return nil, fmt.Errorf("re-encode device: %w", marshalErr)
	}
	loaded, loadErr := config.LoadYAMLBytesManaged(document, base.dir, base.roots)
	if loadErr != nil {
		return nil, fmt.Errorf("invalid device: %w", loadErr)
	}
	if len(loaded.Devices) != 1 {
		return nil, fmt.Errorf("%w: %s", ErrInvalidDeviceDocument, hostname)
	}

	return &loaded.Devices[0], nil
}

func cloneDevice(src *config.Device, newHostname, newIP, newMAC string) *config.Device {
	// Deep copy the device
	cloned := *src
	cloned.Name = newHostname

	// Update IP if provided
	if newIP != "" {
		if ip, parseErr := parseIP(newIP); parseErr == nil {
			cloned.IPAddresses = []net.IP{ip}
		}
	}

	// Update MAC if provided
	if newMAC != "" {
		if mac, parseErr := parseMAC(newMAC); parseErr == nil {
			cloned.MACAddress = mac
		}
	}

	// Update hostname in protocol configs where applicable
	if cloned.SNMPConfig.SysName != "" {
		cloned.SNMPConfig.SysName = newHostname
	}
	// CDP/LLDP derive device ID/system name from hostname automatically
	if cloned.NetBIOSConfig != nil && cloned.NetBIOSConfig.Name != "" {
		cloned.NetBIOSConfig.Name = strings.ToUpper(newHostname)
	}

	return &cloned
}

func serializeDeviceToYAML(dev *config.Device) ([]byte, error) {
	yamlData, err := config.MarshalDeviceYAML(dev)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal device YAML: %w", err)
	}

	return yamlData, nil
}

func serializeConfigToYAML(cfg *config.Config) (string, error) {
	yamlBytes, err := config.MarshalConfigYAML(cfg)
	if err != nil {
		return "", fmt.Errorf("failed to marshal config YAML: %w", err)
	}

	return string(yamlBytes), nil
}
