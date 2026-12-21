package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// inlineConfigName names the file a session's inline ConfigData is written to.
// Keying it on the runtime generation, which the recovery record persists,
// lets the session's owner find the file again after a restart. A request's
// own ConfigPath can never carry this name: the generation is minted at start.
func inlineConfigName(sessionID, generation string) string {
	return fmt.Sprintf("_running.%s.%s.inline.yaml", sessionID, generation)
}

// The finish callback owns only this newly created file, not a request's
// ConfigPath. Retaining the root also prevents directory swaps redirecting cleanup.
func stageInlineSessionConfig(content, sessionID, generation string) (string, func(bool), error) {
	if !api.ValidSessionID(sessionID) {
		return "", nil, fmt.Errorf("%w: %q", errInvalidInlineSessionID, sessionID)
	}
	if !validRuntimeGeneration(generation) {
		return "", nil, fmt.Errorf("invalid runtime generation %q", generation)
	}
	directory, err := inlineConfigDir()
	if err != nil {
		return "", nil, err
	}
	name := inlineConfigName(sessionID, generation)
	root, err := openStateRoot(directory)
	if err != nil {
		return "", nil, err
	}
	if err = writeRootStateFile(root, name, []byte(content)); err != nil {
		_ = root.Close()
		return "", nil, err
	}
	finish := func(committed bool) {
		defer func() { _ = root.Close() }()
		if !committed {
			if removeErr := root.Remove(name); removeErr != nil {
				logging.Warningf("Could not remove uncommitted inline configuration: %v", removeErr)
			}
		}
	}
	// Recovery reloads the file by path, and config.ResolveManagedConfigPath
	// hands back its real path. Recording the real path here keeps the
	// session's ConfigPath the same across a restart when the configs
	// directory is reached through a symlink (macOS: /var is /private/var).
	path, err := filepath.Abs(filepath.Join(directory, name))
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		finish(false)
		return "", nil, err
	}
	return path, finish, nil
}

// removeInlineConfig deletes the inline file a session generation wrote, once
// that generation is replaced or stopped. A generation that started from a
// ConfigPath or a scenario wrote none, so a missing file is not an error. The
// configs directory is also a config root, so a running session may have been
// started from this file by path; it then stays until that session lets go.
func (d *Daemon) removeInlineConfig(sessionID, generation string) {
	directory, err := inlineConfigDir()
	if err != nil {
		logging.Warningf("Could not locate inline configuration for session %s: %v", sessionID, err)
		return
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logging.Warningf("Could not open inline configuration directory: %v", err)
		}
		return
	}
	defer func() { _ = root.Close() }()
	name := inlineConfigName(sessionID, generation)
	info, err := root.Stat(name)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logging.Warningf("Could not inspect inline configuration for session %s: %v", sessionID, err)
		}
		return
	}
	if d.inlineConfigInUse(info) {
		return
	}
	if removeErr := root.Remove(name); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		logging.Warningf("Could not remove inline configuration for session %s: %v", sessionID, removeErr)
	}
}

func (d *Daemon) inlineConfigInUse(info fs.FileInfo) bool {
	for _, sim := range d.sessions.sessions {
		if sim.ConfigPath == "" {
			continue
		}
		if other, err := os.Stat(sim.ConfigPath); err == nil && os.SameFile(info, other) {
			return true
		}
	}
	return false
}

// removeStaleInlineConfigs deletes the inline files an older build named
// `_running.<session>.inline.yaml`, with no generation. No session owns that
// name, so a stop never removed them, and the library listed them as networks
// that no longer load (#3615). A file a running or saved session still names
// as its configuration stays. It runs after recovery, so recovered sessions
// count as running.
func (d *Daemon) removeStaleInlineConfigs() {
	directory, err := inlineConfigDir()
	if err != nil {
		logging.Warningf("Could not locate inline configurations: %v", err)
		return
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logging.Warningf("Could not open inline configuration directory: %v", err)
		}
		return
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		logging.Warningf("Could not read inline configuration directory: %v", err)
		return
	}

	d.mu.RLock()
	defer d.mu.RUnlock()
	saved, err := d.persistedSimulationRequests()
	if err != nil {
		logging.Warningf("Could not read saved sessions; keeping old inline configurations: %v", err)
		return
	}
	for _, entry := range entries {
		session, ok := strings.CutPrefix(entry.Name(), "_running.")
		if !ok {
			continue
		}
		session, ok = strings.CutSuffix(session, ".inline.yaml")
		// A session ID has no dot, so a current name, which carries the
		// generation after the session, never parses as one.
		if !ok || !api.ValidSessionID(session) || entry.IsDir() {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || d.inlineConfigInUse(info) || savedSessionUses(saved, info) {
			continue
		}
		if removeErr := root.Remove(entry.Name()); removeErr != nil {
			logging.Warningf("Could not remove old inline configuration %s: %v", entry.Name(), removeErr)
			continue
		}
		logging.Infof("Removed old inline configuration %s, left by an earlier version", entry.Name())
	}
}

func savedSessionUses(saved map[string]activeSimulationEntry, info fs.FileInfo) bool {
	for _, entry := range saved {
		if entry.Request.ConfigPath == "" {
			continue
		}
		if other, err := os.Stat(entry.Request.ConfigPath); err == nil && os.SameFile(info, other) {
			return true
		}
	}
	return false
}
