package config

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/oui"
)

// LoadYAML reads and parses a network topology config from filename. It confines
// nothing the document names: it is for the CLI, run by an operator on their
// own files. A document from an API caller goes through LoadYAMLManaged or
// LoadYAMLBytesManaged.
func LoadYAML(filename string) (*Config, error) {
	return loadYAML(filename, nil)
}

// LoadYAMLManaged loads a configuration while confining it and every file it
// names (segment configurations, the include path, walks and the capture) to
// the supplied managed roots.
func LoadYAMLManaged(filename string, roots []string) (*Config, string, error) {
	managedPath, err := ResolveManagedConfigPath(filename, roots)
	if err != nil {
		return nil, "", err
	}

	cfg, err := loadYAML(managedPath, roots)
	return cfg, managedPath, err
}

func loadYAML(filename string, roots []string) (*Config, error) {
	yamlConfig, err := loadYAMLFile(filename)
	if err != nil {
		return nil, err
	}

	return buildConfigFromYAML(yamlConfig, filepath.Dir(filepath.Clean(filename)), roots)
}

// LoadYAMLBytes builds a runtime config from in-memory YAML data that NIAC or
// the operator wrote. Like LoadYAML, it confines nothing.
func LoadYAMLBytes(data []byte) (*Config, error) {
	yamlConfig, err := loadYAMLBytes(data)
	if err != nil {
		return nil, err
	}

	return buildConfigFromYAML(yamlConfig, "", nil)
}

// LoadYAMLBytesManaged builds an in-memory configuration while resolving the
// files it names relative to configDir and confining them to the supplied
// managed roots. configDir is empty for a document with no location; nil roots
// confine nothing. With ErrNoDevicesDefined it returns what the document does
// state.
func LoadYAMLBytesManaged(data []byte, configDir string, roots []string) (*Config, error) {
	yamlConfig, err := loadYAMLBytes(data)
	if err != nil {
		return nil, err
	}

	cfg, err := buildConfigFromYAML(yamlConfig, configDir, roots)
	if err != nil {
		return cfg, err
	}
	if err = cfg.checkCredentialsPresent(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// loadYAMLFile loads and validates a YAML configuration file.
func loadYAMLFile(filename string) (*converter.Config, error) {
	yamlConfig, err := converter.LoadYAMLConfig(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to load YAML config: %w", err)
	}

	return validateYAMLConfig(yamlConfig)
}

func loadYAMLBytes(data []byte) (*converter.Config, error) {
	yamlConfig, err := converter.LoadYAMLConfigFromBytes(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse YAML config: %w", err)
	}

	return validateYAMLConfig(yamlConfig)
}

func validateYAMLConfig(yamlConfig *converter.Config) (*converter.Config, error) {
	err := converter.ValidateConfig(yamlConfig)
	if err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return yamlConfig, nil
}

// buildConfigFromYAML builds the runtime configuration. With
// ErrNoDevicesDefined it still returns what the document states, for an editor
// about to add the first device.
func buildConfigFromYAML(yamlConfig *converter.Config, configDir string, roots []string) (*Config, error) {
	var registry *oui.Registry
	if usesVendorIdentity(yamlConfig) {
		var err error
		registry, err = oui.LoadEmbedded()
		if err != nil {
			return nil, fmt.Errorf("load IEEE OUI registry: %w", err)
		}
	}
	cfg := createBaseConfig(yamlConfig)
	scope := newPathScope(roots)
	cfg.IncludePath = scope.relocate(configDir, cfg.IncludePath)
	if err := scope.confineReference("include_path", configDir, cfg.IncludePath); err != nil {
		return nil, err
	}
	if cfg.CapturePlayback != nil {
		cfg.CapturePlayback.FileName = scope.relocate(configDir, cfg.CapturePlayback.FileName)
		err := scope.confineReference("capture_playbacks[0].file_name", configDir, cfg.CapturePlayback.FileName)
		if err != nil {
			return nil, err
		}
	}
	cfg.IncludePath = resolveIncludePath(configDir, cfg.IncludePath)
	base := walkBase{dir: cfg.IncludePath, scope: scope}

	for _, yamlDevice := range yamlConfig.Devices {
		device, deviceErr := convertYAMLDevice(yamlDevice, base, registry)
		if deviceErr != nil {
			return nil, deviceErr
		}

		cfg.Devices = append(cfg.Devices, device)
	}

	segments, err := buildSegments(cfg, yamlConfig, base, configDir, roots, registry)
	if err != nil {
		return nil, err
	}

	cfg.Segments = segments
	cfg.ApplyDiscoveryDefaults()
	if err = validateBehaviorTargets(cfg); err != nil {
		return nil, err
	}
	if err = validateAuthoredFaults(cfg); err != nil {
		return nil, err
	}

	// A config must describe at least one device somewhere — either flat, or
	// inline in a segment. (Segments that only reference a `config:` file are
	// resolved later by the loader, so they legitimately have no inline devices.)
	if len(cfg.Devices) == 0 && !configHasDevices(cfg.Segments) {
		return cfg, ErrNoDevicesDefined
	}

	return cfg, nil
}

func usesVendorIdentity(cfg *converter.Config) bool {
	return slices.ContainsFunc(cfg.Devices, func(device converter.Device) bool {
		return strings.TrimSpace(device.Vendor) != ""
	}) || slices.ContainsFunc(cfg.Segments, func(segment converter.Segment) bool {
		return slices.ContainsFunc(segment.Devices, func(device converter.Device) bool {
			return strings.TrimSpace(device.Vendor) != ""
		})
	})
}

// buildSegments converts and validates the multi-VLAN segment bindings (ADR
// 0008). Segments and a top-level device list are mutually exclusive.
func buildSegments(
	cfg *Config,
	yamlConfig *converter.Config,
	base walkBase,
	configDir string,
	roots []string,
	registry *oui.Registry,
) ([]Segment, error) {
	if len(yamlConfig.Segments) == 0 {
		return nil, nil
	}

	if len(yamlConfig.Devices) > 0 {
		return nil, ErrSegmentsAndTopLevelDevices
	}
	if len(yamlConfig.Networks) > 0 || len(yamlConfig.Attachments) > 0 {
		return nil, ErrSegmentsAndNetworks
	}

	segments := make([]Segment, 0, len(yamlConfig.Segments))
	segmentTags := make(map[int]int, len(yamlConfig.Segments))

	for index, ySeg := range yamlConfig.Segments {
		tag, err := parseSegmentTag(string(ySeg.Tag))
		if err != nil {
			return nil, err
		}
		if first, duplicate := segmentTags[tag]; duplicate {
			return nil, fmt.Errorf(
				"%w: segments[%d].tag and segments[%d].tag normalize to %d",
				ErrDuplicateSegmentTag,
				first,
				index,
				tag,
			)
		}
		segmentTags[tag] = index

		seg, err := buildSegment(cfg, ySeg, tag, base, configDir, roots, registry)
		if err != nil {
			return nil, err
		}

		segments = append(segments, seg)
	}

	return segments, nil
}

func buildSegment(
	cfg *Config,
	ySeg converter.Segment,
	tag int,
	base walkBase,
	configDir string,
	roots []string,
	registry *oui.Registry,
) (Segment, error) {
	hasInline := len(ySeg.Devices) > 0
	hasConfig := ySeg.Config != ""

	if hasInline == hasConfig {
		return Segment{}, fmt.Errorf("%w: tag %q", ErrSegmentDevicesXORConfig, ySeg.Tag)
	}

	seg := Segment{Tag: tag}

	if hasConfig {
		return resolveSegmentConfig(cfg, seg, ySeg.Config, configDir, roots)
	}

	for _, yamlDevice := range ySeg.Devices {
		device, convErr := convertYAMLDevice(yamlDevice, base, registry)
		if convErr != nil {
			return Segment{}, convErr
		}

		seg.Devices = append(seg.Devices, device)
	}

	return seg, nil
}

// resolveSegmentConfig loads a segment's `config:` file (a whole demo), uses its
// devices as the segment's device set and gives the rest to cfg, the scenario
// being loaded. The path is relative to the parent config's directory.
func resolveSegmentConfig(cfg *Config, seg Segment, path, configDir string, roots []string) (Segment, error) {
	path = newPathScope(roots).relocate(configDir, path)
	if !filepath.IsAbs(path) && configDir != "" {
		path = filepath.Join(configDir, path)
	}

	var (
		loaded *Config
		err    error
	)
	if roots != nil {
		loaded, _, err = LoadYAMLManaged(path, roots)
	} else {
		loaded, err = LoadYAML(path)
	}
	if err != nil {
		return Segment{}, fmt.Errorf("segment tag %d config %q: %w", seg.Tag, path, err)
	}

	if err = cfg.adoptSegmentConfig(loaded, path); err != nil {
		return Segment{}, fmt.Errorf("segment tag %d config %q: %w", seg.Tag, path, err)
	}

	seg.Devices = loaded.Devices

	return seg, nil
}

// parseSegmentTag maps a segment tag string to a VLAN id: "untagged" -> 0, else
// a decimal VLAN id in 1..4094.
func parseSegmentTag(tag string) (int, error) {
	if strings.EqualFold(tag, "untagged") {
		return UntaggedTag, nil
	}

	vlan, err := strconv.Atoi(tag)
	if err != nil || vlan < minVLANID || vlan > maxVLANID {
		return 0, fmt.Errorf("%w: %q (want \"untagged\" or 1..4094)", ErrInvalidSegmentTag, tag)
	}

	return vlan, nil
}

func configHasDevices(segments []Segment) bool {
	return slices.ContainsFunc(segments, func(seg Segment) bool {
		return len(seg.Devices) > 0
	})
}

func resolveIncludePath(configDir, includePath string) string {
	switch {
	case includePath == "":
		return configDir
	case filepath.IsAbs(includePath) || configDir == "":
		return includePath
	default:
		return filepath.Join(configDir, includePath)
	}
}

// createBaseConfig creates the base configuration with global settings.
func createBaseConfig(yamlConfig *converter.Config) *Config {
	cfg := &Config{
		Devices:           make([]Device, 0, len(yamlConfig.Devices)),
		IncludePath:       yamlConfig.IncludePath,
		Networks:          convertNetworks(yamlConfig.Networks),
		Attachments:       convertLogicalAttachments(yamlConfig.Attachments),
		BehaviorTimelines: convertBehaviorTimelines(yamlConfig.BehaviorTimelines),
	}

	// Copy CapturePlayback if present (use first one from array for now)
	if len(yamlConfig.CapturePlaybacks) > 0 {
		cfg.CapturePlayback = &CapturePlayback{
			FileName:  yamlConfig.CapturePlaybacks[0].FileName,
			LoopTime:  yamlConfig.CapturePlaybacks[0].LoopTime,
			ScaleTime: yamlConfig.CapturePlaybacks[0].ScaleTime,
		}
	}

	// Copy DiscoveryProtocols if present
	if yamlConfig.DiscoveryProtocols != nil {
		cfg.DiscoveryProtocols = &DiscoveryProtocols{}

		if yamlConfig.DiscoveryProtocols.LLDP != nil {
			cfg.DiscoveryProtocols.LLDP = &ProtocolConfig{
				Enabled:  yamlConfig.DiscoveryProtocols.LLDP.Enabled,
				Interval: yamlConfig.DiscoveryProtocols.LLDP.Interval,
			}
		}

		if yamlConfig.DiscoveryProtocols.CDP != nil {
			cfg.DiscoveryProtocols.CDP = &ProtocolConfig{
				Enabled:  yamlConfig.DiscoveryProtocols.CDP.Enabled,
				Interval: yamlConfig.DiscoveryProtocols.CDP.Interval,
			}
		}

		if yamlConfig.DiscoveryProtocols.EDP != nil {
			cfg.DiscoveryProtocols.EDP = &ProtocolConfig{
				Enabled:  yamlConfig.DiscoveryProtocols.EDP.Enabled,
				Interval: yamlConfig.DiscoveryProtocols.EDP.Interval,
			}
		}

		if yamlConfig.DiscoveryProtocols.FDP != nil {
			cfg.DiscoveryProtocols.FDP = &ProtocolConfig{
				Enabled:  yamlConfig.DiscoveryProtocols.FDP.Enabled,
				Interval: yamlConfig.DiscoveryProtocols.FDP.Interval,
			}
		}
	}

	return cfg
}
