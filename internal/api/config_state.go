package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/topology"
)

type configDocument struct {
	Path        string    `json:"path"`
	Filename    string    `json:"filename"`
	ModifiedAt  time.Time `json:"modifiedAt"`
	SizeBytes   int64     `json:"sizeBytes"`
	DeviceCount int       `json:"deviceCount"`
	Content     string    `json:"content"`
	// Revision is sent back in If-Match to save an edit of this version.
	Revision string `json:"revision"`
}

func (s *Server) readConfigDocument() (*configDocument, int, error) {
	// SECURITY FIX #161: Thread-safe access to ConfigPath
	cfgPath := s.configPath()
	if cfgPath == "" {
		return nil, http.StatusServiceUnavailable, ErrConfigPathNotAvailable
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, http.StatusNotFound, fmt.Errorf("%w: %s", ErrConfigFileNotFound, cfgPath)
		}

		return nil, http.StatusInternalServerError, fmt.Errorf("reading config: %w", err)
	}

	info, err := os.Stat(cfgPath)
	if err != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("stat config: %w", err)
	}

	cfg := s.currentConfig()

	deviceCount := 0
	if cfg != nil {
		deviceCount = len(cfg.Devices)
	}

	return &configDocument{
		Path:        cfgPath,
		Filename:    filepath.Base(cfgPath),
		ModifiedAt:  info.ModTime().UTC(),
		SizeBytes:   info.Size(),
		DeviceCount: deviceCount,
		Content:     string(data),
		Revision:    revisionOf(data),
	}, http.StatusOK, nil
}

// configFileMode is owner-only: the config can carry SNMP communities and
// other device secrets.
const configFileMode = 0o600

func (s *Server) writeConfigFile(content string) error {
	// SECURITY FIX #161: Thread-safe access to ConfigPath
	cfgPath := s.configPath()
	dir := filepath.Dir(cfgPath)

	mkdirErr := os.MkdirAll(dir, 0o750)
	if mkdirErr != nil {
		return fmt.Errorf("create config directory: %w", mkdirErr)
	}

	if writeErr := atomicfile.WriteFile(cfgPath, []byte(content), configFileMode); writeErr != nil {
		return fmt.Errorf("replace config: %w", writeErr)
	}

	return nil
}

func (s *Server) currentConfig() *config.Config {
	s.configMu.RLock()
	defer s.configMu.RUnlock()

	return s.cfg.Config
}

func (s *Server) currentTopology() topology.Graph {
	s.configMu.RLock()
	stack := s.cfg.Stack
	cached := s.cfg.Topology
	s.configMu.RUnlock()

	if stack != nil {
		return stack.RuntimeTopology()
	}
	return cached
}

func (s *Server) replaceConfig(cfg *config.Config) {
	s.configMu.Lock()
	s.cfg.Config = cfg
	s.cfg.Topology = topology.Build(cfg)
	if state, ok := s.simulations[s.selectedSimulation]; ok {
		state.config = cfg
		s.simulations[s.selectedSimulation] = state
	}
	s.publishSecrets()
	s.configMu.Unlock()
}

// SECURITY FIX #161: Thread-safe access to ConfigPath to prevent race conditions.
func (s *Server) configPath() string {
	s.configMu.RLock()
	defer s.configMu.RUnlock()

	return s.cfg.ConfigPath
}

// SECURITY FIX #161: Thread-safe access to Stack to prevent race conditions.
func (s *Server) currentStack() *protocols.Stack {
	s.configMu.RLock()
	defer s.configMu.RUnlock()

	return s.cfg.Stack
}

// SECURITY FIX #161: Thread-safe access to Interface to prevent race conditions.
func (s *Server) currentInterface() string {
	s.configMu.RLock()
	defer s.configMu.RUnlock()

	return s.cfg.Interface
}
