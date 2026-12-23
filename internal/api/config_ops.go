package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/configmerge"
)

// MergeConfigsRequest is the body for POST /api/v1/config/merge.
//
// Both fields hold raw YAML text. configmerge.Merge states the rules; the CLI's
// `niac config merge` runs the same code.
type MergeConfigsRequest struct {
	Base    string `json:"base"`
	Overlay string `json:"overlay"`
}

// MergeConfigsResponse is the body for POST /api/v1/config/merge.
type MergeConfigsResponse struct {
	Merged      string `json:"merged"`
	BaseDevices int    `json:"baseDevices"`
	OverlayDevs int    `json:"overlayDevices"`
	MergedDevs  int    `json:"mergedDevices"`
	// Replaced lists the base entries whose content the overlay replaced.
	Replaced []configmerge.Replacement `json:"replaced"`
}

// ConfigImportRequest is the body for POST /api/v1/config/import.
//
// Format is one of "yaml" (passthrough validation only) or "java-dsl"
// (legacy key-value format → YAML, equivalent to `niac config export`).
type ConfigImportRequest struct {
	Format  string `json:"format"`
	Content string `json:"content"`
}

// ConfigImportResponse is the body for POST /api/v1/config/import.
type ConfigImportResponse struct {
	YAML    string `json:"yaml"`
	Devices int    `json:"devices"`
}

// ErrConfigImportFormat is returned when an unsupported `format` is provided.
var ErrConfigImportFormat = errors.New("unsupported import format (use yaml or java-dsl)")

// handleConfigMerge merges two configs and returns the merged YAML. POST only.
func (s *Server) handleConfigMerge(w http.ResponseWriter, r *http.Request) {
	// Method gating (POST-only) is enforced declaratively by the route registry.
	var req MergeConfigsRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	if strings.TrimSpace(req.Base) == "" {
		writeAPIError(w, r, apierr.Invalid("base", "The base configuration is empty.", "Paste the base YAML."))
		return
	}
	if strings.TrimSpace(req.Overlay) == "" {
		writeAPIError(w, r, apierr.Invalid("overlay", "The overlay configuration is empty.", "Paste the overlay YAML."))
		return
	}

	base, err := s.loadCallerScenario([]byte(req.Base), s.unsavedScenarioDir())
	if err != nil {
		writeAPIError(w, r, configLoadRefusal(err, "base", "The base configuration does not load."))
		return
	}
	overlay, err := s.loadCallerScenario([]byte(req.Overlay), s.unsavedScenarioDir())
	if err != nil {
		writeAPIError(w, r, configLoadRefusal(err, "overlay", "The overlay configuration does not load."))
		return
	}

	result, err := configmerge.Merge(base, overlay, s.unsavedScenarioDir(), s.scenarioRoots())
	if err != nil {
		writeAPIError(w, r, mergeRefusal(err))
		return
	}
	if !s.authorizeConfigEntitlements(w, r, result.Config) {
		return
	}

	replaced := result.Replaced
	if replaced == nil {
		replaced = []configmerge.Replacement{}
	}
	resolver().WriteJSON(w, r, http.StatusOK, MergeConfigsResponse{
		Merged:      string(result.YAML),
		BaseDevices: base.DeviceCount(),
		OverlayDevs: overlay.DeviceCount(),
		MergedDevs:  result.Config.DeviceCount(),
		Replaced:    replaced,
	})
}

// mergeRefusal lists why two configurations do not combine.
func mergeRefusal(err error) *apierr.Error {
	conflict, found := errors.AsType[*configmerge.ConflictError](err)
	if !found {
		return internalFault(err, "The merged configuration could not be rendered as YAML.")
	}
	details := make([]apierr.Detail, 0, len(conflict.Conflicts))
	for _, finding := range conflict.Conflicts {
		details = append(details, apierr.Detail{Field: finding.Field, Reason: finding.Message})
	}
	return apierr.Wrap(err, apierr.Conflict, "The two configurations conflict, so they were not merged.",
		"Resolve the conflicts listed in either file, then merge again.").WithDetails(details...)
}

// handleConfigImport converts a non-YAML config (currently: legacy Java DSL)
// to YAML, or normalises an already-YAML config. POST only.
func (s *Server) handleConfigImport(w http.ResponseWriter, r *http.Request) {
	// Method gating (POST-only) is enforced declaratively by the route registry.
	var req ConfigImportRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeAPIError(
			w,
			r,
			apierr.Invalid("content", "The file to import is empty.", "Choose a non-empty configuration file."),
		)
		return
	}

	cfg, err := s.loadAnyFormatBytes(req.Format, req.Content)
	if err != nil {
		writeAPIError(w, r, importRefusal(err))
		return
	}

	if !s.authorizeConfigEntitlements(w, r, cfg) {
		return
	}
	yamlBytes, err := config.MarshalConfigYAMLIn(cfg, s.unsavedScenarioDir())
	if err != nil {
		writeAPIError(w, r, internalFault(err, "The imported configuration could not be rendered as YAML."))
		return
	}

	resolver().WriteJSON(w, r, http.StatusOK, ConfigImportResponse{
		YAML:    string(yamlBytes),
		Devices: len(cfg.Devices),
	})
}

// loadAnyFormatBytes dispatches to the appropriate parser based on `format`.
// "yaml" parses in-memory; "java-dsl" writes to a sandboxed temp file and
// uses config.LoadLegacy (which only accepts paths) before unlinking.
func (s *Server) loadAnyFormatBytes(format, content string) (*config.Config, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "yaml", "yml":
		return s.loadCallerScenario([]byte(content), s.unsavedScenarioDir())
	case "java-dsl", "legacy", "cfg":
		return loadLegacyFromBytes([]byte(content))
	default:
		return nil, ErrConfigImportFormat
	}
}

// errImportStaging marks a failure to stage a legacy import on disk: the
// host's fault (a full or read-only temp directory), not the file's.
var errImportStaging = errors.New("stage legacy import")

// importRefusal says why an imported file was refused: an unknown format, a
// file that does not parse, or a temp directory the daemon cannot write.
func importRefusal(err error) *apierr.Error {
	switch {
	case errors.Is(err, ErrConfigImportFormat):
		return apierr.Wrap(err, apierr.InvalidInput, "The import format is not one NIAC reads.",
			"Choose YAML or the legacy Java DSL (.cfg) format.").WithField("format")
	case errors.Is(err, errImportStaging):
		return hostFailure(err, "The daemon could not stage the file for import.")
	}
	return configLoadRefusal(err, "content", "The file does not load as a NIAC configuration.")
}

// configLoadRefusal is a config_invalid refusal listing what the loader
// found, with the line when the parser reported one.
func configLoadRefusal(err error, field, message string) *apierr.Error {
	details := structTagDetails(err)
	if details == nil {
		details = []apierr.Detail{yamlFinding(field, err)}
	}
	return apierr.Wrap(err, apierr.ConfigInvalid, message, "Fix the problems listed, then try again.").
		WithDetails(details...)
}

// loadLegacyFromBytes shims around config.LoadLegacy by writing the content
// to a unique tempfile under os.TempDir(), parsing it, and unlinking. The
// tempfile path stays inside TempDir() so the inline barrier in the loader
// is happy. This is the temporary bridge until config gets a LoadLegacyBytes.
func loadLegacyFromBytes(content []byte) (*config.Config, error) {
	tmp, err := os.CreateTemp("", "niac-import-*.cfg")
	if err != nil {
		return nil, fmt.Errorf("%w: create temp file: %w", errImportStaging, err)
	}
	tmpPath := tmp.Name()
	defer func() {
		// Inline traversal guard so static analysers see the cleanup is bounded.
		cleaned := filepath.Clean(tmpPath)
		if !strings.Contains(cleaned, "..") {
			_ = os.Remove(cleaned)
		}
	}()

	if _, err = tmp.Write(content); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("%w: write temp file: %w", errImportStaging, err)
	}
	if err = tmp.Close(); err != nil {
		return nil, fmt.Errorf("%w: close temp file: %w", errImportStaging, err)
	}

	cfg, err := config.LoadLegacy(tmpPath)
	if err != nil {
		return nil, fmt.Errorf("parse legacy config: %w", err)
	}
	return cfg, nil
}
