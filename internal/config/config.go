// Package config provides configuration file loading and parsing for network device simulation
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
	"github.com/MustardSeedNetworks/niac-go/internal/pathconfine"
)

// Load reads and parses a configuration file
// Automatically detects format based on file extension:
// - .yaml -> YAML format (converted from Java DSL)
// - .cfg, .conf, or other -> legacy key-value format.
func Load(filename string) (*Config, error) {
	ext := filepath.Ext(filename)

	// Route to YAML loader for .yaml files
	if ext == ".yaml" || ext == ".yml" {
		return LoadYAML(filename)
	}

	// Route to legacy format loader
	return LoadLegacy(filename)
}

// GetDeviceByMAC finds a device by MAC address.
func (c *Config) GetDeviceByMAC(mac net.HardwareAddr) *Device {
	for i := range c.Devices {
		if c.Devices[i].MACAddress.String() == mac.String() {
			return &c.Devices[i]
		}
	}

	return nil
}

// GetDeviceByIP finds a device by IP address.
func (c *Config) GetDeviceByIP(ip net.IP) *Device {
	for i := range c.Devices {
		for _, deviceIP := range c.Devices[i].IPAddresses {
			if deviceIP.Equal(ip) {
				return &c.Devices[i]
			}
		}
	}

	return nil
}

// ParseSimpleConfig parses a flat "name type ip mac [walkfile]" device list — one device per line.
func ParseSimpleConfig(lines []string) (*Config, error) {
	cfg := &Config{
		Devices: make([]Device, 0),
	}

	for lineNum, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) < minSimpleConfigParts {
			return nil, fmt.Errorf("%w: line %d", ErrInsufficientFields, lineNum+1)
		}

		mac, err := net.ParseMAC(parts[3])
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid MAC address: %w", lineNum+1, err)
		}

		ip := net.ParseIP(parts[2])
		if ip == nil {
			return nil, fmt.Errorf("%w: line %d", ErrInvalidIPAddress, lineNum+1)
		}

		device := Device{
			Name:        parts[0],
			Type:        parts[1],
			MACAddress:  mac,
			IPAddresses: []net.IP{ip},
			Properties:  make(map[string]string),
			SNMPConfig: SNMPConfig{
				Community: "public",
				SysName:   parts[0],
			},
		}

		if len(parts) >= simpleConfigWithWalk {
			device.SNMPConfig.WalkFile = parts[4]
		}

		cfg.Devices = append(cfg.Devices, device)
	}

	return cfg, nil
}

// GenerateMAC generates a random MAC address.
func GenerateMAC() net.HardwareAddr {
	mac := make(net.HardwareAddr, macAddressBytes)
	// Set locally administered bit
	mac[0] = 0x02
	for i := 1; i < 6; i++ {
		mac[i] = byte(i * macPatternMultiplier) // Simple pattern for testing
	}

	return mac
}

// walkBase is what a document's walk files resolve against.
type walkBase struct {
	// dir is the resolved include path, or empty for a document with no
	// location.
	dir   string
	scope *pathScope
}

// ResolveWalkFile resolves and checks a walk file named for one device exactly
// as loading a document in dir does, confined to roots.
func ResolveWalkFile(dir string, roots []string, walkFile, deviceName string) (string, error) {
	return validateWalkFilePath(walkBase{dir: dir, scope: newPathScope(roots)}, walkFile, deviceName)
}

// validateWalkFilePath validates and resolves an SNMP walk file path against
// base.dir, refusing traversal, a path outside the base, a symlink and a file
// that is not there.
//
// A walk NIAC ships for the scenario packs, named bare, is the one exception
// to "not there": when the base does not hold it, it resolves to the content
// library's copy, which library.Open installs. A generated pack is loaded from
// wherever it was saved or staged, and from no directory at all while it is
// being generated, so the library is the one place all of them can reach.
//
// base.scope is where the resolved file may be. The base alone does not confine
// an API caller, who authors include_path as well as the walk.
func validateWalkFilePath(base walkBase, walkFile, deviceName string) (string, error) {
	cleanPath := filepath.Clean(walkFile)

	if strings.Contains(cleanPath, "..") {
		return "", fmt.Errorf("device %s: %w: %s", deviceName, ErrPathTraversalDetected, walkFile)
	}

	// The library copy itself, which is what a document the daemon serialized
	// carries back: the device editor posts it to a base it lies outside.
	if name := filepath.Base(cleanPath); packwalks.Has(name) &&
		cleanPath == filepath.Join(libraryroot.Walks(libraryroot.Default()), name) {
		return shippedWalkPath(name, deviceName)
	}

	fullPath := resolveWalkFilePath(base.dir, cleanPath)

	if err := verifyPathWithinBase(base.dir, fullPath, walkFile, deviceName); err != nil {
		return "", err
	}
	if err := base.scope.confine(fullPath); err != nil {
		if packwalks.Has(walkFile) {
			return shippedWalkPath(walkFile, deviceName)
		}
		return "", fmt.Errorf("device %s: walk file %s: %w", deviceName, walkFile, err)
	}

	resolved, err := verifyWalkFileAccess(fullPath, deviceName)
	if errors.Is(err, ErrWalkFileNotFound) && packwalks.Has(walkFile) {
		return shippedWalkPath(walkFile, deviceName)
	}
	return resolved, err
}

// shippedWalkPath is a shipped pack walk's place in the content library. The
// copy there is checked like any walk; one not installed yet resolves anyway,
// because its content is the binary's: the SNMP agent serves it from there
// until the library restores the file on its next open.
func shippedWalkPath(name, deviceName string) (string, error) {
	path := filepath.Join(libraryroot.Walks(libraryroot.Default()), name)
	resolved, err := verifyWalkFileAccess(path, deviceName)
	if errors.Is(err, ErrWalkFileNotFound) {
		return path, nil
	}
	return resolved, err
}

// resolveWalkFilePath resolves the full path of a walk file from its base and clean path.
func resolveWalkFilePath(basePath, cleanPath string) string {
	switch {
	case filepath.IsAbs(cleanPath):
		return cleanPath
	case basePath != "":
		return filepath.Join(basePath, cleanPath)
	default:
		return cleanPath
	}
}

// verifyPathWithinBase ensures the resolved path stays within the base directory.
func verifyPathWithinBase(basePath, fullPath, walkFile, deviceName string) error {
	if basePath == "" {
		return nil
	}

	absBase, err := filepath.Abs(basePath)
	if err != nil {
		return fmt.Errorf("device %s: invalid base path: %w", deviceName, err)
	}

	absFull, err := filepath.Abs(fullPath)
	if err != nil {
		return fmt.Errorf("device %s: invalid file path: %w", deviceName, err)
	}

	if !strings.HasPrefix(absFull+string(filepath.Separator), absBase+string(filepath.Separator)) {
		return fmt.Errorf("device %s: %w: %s", deviceName, ErrPathOutsideBaseDir, walkFile)
	}

	return nil
}

// verifyWalkFileAccess checks that the walk file exists, is not a symlink, and is a regular file.
func verifyWalkFileAccess(fullPath, deviceName string) (string, error) {
	// The include path is authored too, so it can climb where the walk's own
	// name was refused.
	if strings.Contains(filepath.Clean(fullPath), "..") {
		return "", fmt.Errorf("device %s: %w: %s", deviceName, ErrPathTraversalDetected, fullPath)
	}
	info, err := pathconfine.Lstat(fullPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("device %s: %w: %s", deviceName, ErrWalkFileNotFound, fullPath)
		}

		return "", fmt.Errorf("device %s: cannot access walk file %s: %w", deviceName, fullPath, err)
	}

	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("device %s: %w: %s", deviceName, ErrWalkFileIsSymlink, fullPath)
	}

	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("device %s: %w: %s", deviceName, ErrWalkFileNotRegular, fullPath)
	}

	return fullPath, nil
}

// ParseSpeed parses interface speed (e.g., "100M", "1G", "10G").
func ParseSpeed(speedStr string) (int, error) {
	speedStr = strings.ToUpper(strings.TrimSpace(speedStr))

	if val, found := strings.CutSuffix(speedStr, "G"); found {
		num, err := strconv.Atoi(val)
		if err != nil {
			return 0, fmt.Errorf("failed to parse speed value: %w", err)
		}

		return num * gbpsToMbps, nil // Convert to Mbps
	}

	if val, found := strings.CutSuffix(speedStr, "M"); found {
		num, err := strconv.Atoi(val)
		if err != nil {
			return 0, fmt.Errorf("failed to parse speed value: %w", err)
		}
		return num, nil
	}

	num, err := strconv.Atoi(speedStr)
	if err != nil {
		return 0, fmt.Errorf("failed to parse speed value: %w", err)
	}
	return num, nil
}
