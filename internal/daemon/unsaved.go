// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// savedOrDiscarded says how a session may end: only when its scenario is kept somewhere, or
// also when the operator gives it up.
type savedOrDiscarded bool

const (
	onlySaved      savedOrDiscarded = false
	discardUnsaved savedOrDiscarded = true
)

// StopSavedSimulation stops a session unless its scenario is kept nowhere else.
func (d *Daemon) StopSavedSimulation(sessionID string) error {
	return d.stopSession(sessionID, onlySaved)
}

// ForgetSavedScenario forgets a saved session unless its scenario is kept nowhere else.
func (d *Daemon) ForgetSavedScenario(sessionID string) error {
	return scrubConfigSecrets(d.forgetSavedSession(sessionID, onlySaved), nil)
}

// SessionScenario reads the scenario of a running session, or of a saved one that did not
// come back. An empty ID is the selected session.
func (d *Daemon) SessionScenario(sessionID string) (api.SessionScenario, error) {
	d.changes.Lock()
	defer d.changes.Unlock()
	var run sessionRun
	var configPath string
	if sim := d.simulation; sessionID == "" && sim != nil {
		run, configPath = sessionRun{sim.SessionID, sim.runtimeGeneration}, sim.ConfigPath
	} else if sim = d.sessions.get(sessionID); sim != nil {
		run, configPath = sessionRun{sim.SessionID, sim.runtimeGeneration}, sim.ConfigPath
	} else if saved := d.savedSession(sessionID); saved.Generation != "" {
		run, configPath = sessionRun{sessionID, saved.Generation}, saved.Request.ConfigPath
	} else {
		return api.SessionScenario{}, api.ErrSimulationSessionNotFound
	}
	content, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return api.SessionScenario{}, fmt.Errorf("read the scenario of session %s: %w", run.sessionID, err)
	}
	return api.SessionScenario{Content: string(content), Unsaved: d.losesScenario(run, configPath)}, nil
}

// losesScenario reports whether discardRun would remove the only copy of a scenario: a file
// that NIAC wrote, no other session needs and no saved scenario or shipped example equals.
func (d *Daemon) losesScenario(run sessionRun, configPath string) bool {
	written, inline := inlineRunAt(configPath)
	if !inline || written != run && !d.ownsInline(written) {
		return false
	}
	// If the saved sessions cannot be read, the stop sets their list aside and removes the file.
	if needed, _ := d.neededBesides(run.sessionID, written); needed {
		return false
	}
	content, err := os.ReadFile(configPath)
	if err != nil {
		return true
	}
	return !contentIn(content, scenarioFiles()) && !library.IsExampleDocument(content)
}
