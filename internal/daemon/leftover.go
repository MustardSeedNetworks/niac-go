// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// A sessionRun is one start of a session, with the two files it can leave: its inline
// configuration and its runtime state. The state is written first and removed last. So a
// state file shows that NIAC wrote the configuration of the same name, which a name alone
// does not: somebody can put a file there under one.
type sessionRun struct{ sessionID, generation string }

// asideName is what a file of r that nobody saved is renamed to. No run has such a name.
func (r sessionRun) asideName(extension string) string {
	return "unsaved-" + r.sessionID + "-" + r.generation + extension
}

func parseSessionRun(name, prefix, suffix string) (sessionRun, bool) {
	rest, hasPrefix := strings.CutPrefix(name, prefix)
	rest, hasSuffix := strings.CutSuffix(rest, suffix)
	sessionID, generation, _ := strings.Cut(rest, ".")
	run := sessionRun{sessionID, generation}
	return run, hasPrefix && hasSuffix && runtimeStateName(sessionID, generation) != ""
}

// inlineRunAt is the run whose inline configuration is at path.
func inlineRunAt(path string) (sessionRun, bool) {
	directory, err := inlineConfigDir()
	if err != nil {
		return sessionRun{}, false
	}
	run, ok := parseSessionRun(filepath.Base(path), "_running.", ".inline.yaml")
	return run, ok && sameFile(path, filepath.Join(directory, filepath.Base(path)))
}

func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// ownsInline reports whether NIAC wrote the inline configuration of run.
func (d *Daemon) ownsInline(run sessionRun) bool {
	path := d.runtimeStateFile(run.sessionID, run.generation)
	info, err := os.Lstat(path)
	return path != "" && err == nil && info.Mode().IsRegular()
}

// stageRun writes the state of a new run and then its inline configuration, if it has one.
// It returns the path of the configuration, which is configPath without an inline one, and
// a function that removes both again unless the run was committed.
func (d *Daemon) stageRun(
	run sessionRun, content, configPath string, stack *protocols.Stack, recovering bool,
) (string, func(bool), error) {
	finishState := func(bool) {}
	if !recovering {
		if err := d.writeRuntimeState(run.sessionID, run.generation, stack); err != nil {
			return "", nil, fmt.Errorf("persist active simulation: %w", err)
		}
		finishState = func(committed bool) {
			if !committed {
				d.clearRuntimeState(run.sessionID, run.generation)
			}
		}
	}
	if content == "" {
		return configPath, finishState, nil
	}
	path, finishInline, err := stageInlineSessionConfig(content, run.sessionID, run.generation)
	if err != nil {
		finishState(false)
		return "", nil, fmt.Errorf("persist inline config: %w", err)
	}
	return path, func(committed bool) {
		finishInline(committed)
		finishState(committed)
	}, nil
}

// savedSession is what is recorded for a session, or nothing.
func (d *Daemon) savedSession(sessionID string) activeSimulationEntry {
	state, err := readRecoveryState(d.cfg.RecoveryPath)
	if err != nil {
		return activeSimulationEntry{}
	}
	for _, session := range state.Sessions {
		if session.Request.SessionID == sessionID {
			return session
		}
	}
	return activeSimulationEntry{}
}

// runInUse reports whether a running or a saved session needs the files of run. Saved
// sessions that cannot be read may need any.
func (d *Daemon) runInUse(run sessionRun) bool {
	needed, err := d.neededBesides("", run)
	return needed || err != nil
}

// neededBesides reports whether a session other than except needs the files of run. It
// fails when the saved sessions cannot be read.
func (d *Daemon) neededBesides(except string, run sessionRun) (bool, error) {
	needs := func(sessionID, generation, configPath string) bool {
		if sessionID == except {
			return false
		}
		other, inline := inlineRunAt(configPath)
		return run == (sessionRun{sessionID, generation}) || inline && run == other
	}
	for _, sim := range d.sessions.sessions {
		if needs(sim.SessionID, sim.runtimeGeneration, sim.ConfigPath) {
			return true, nil
		}
	}
	if d.cfg.RecoveryPath == "" {
		return false, nil
	}
	state, err := readRecoveryState(d.cfg.RecoveryPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return false, err
	}
	for _, session := range state.Sessions {
		if needs(session.Request.SessionID, session.Generation, session.Request.ConfigPath) {
			return true, nil
		}
	}
	return false, nil
}

// discardRun removes what a session leaves that the operator stopped or forgot. That
// includes the inline configuration of another session it was started from, once nobody
// needs it.
func (d *Daemon) discardRun(run sessionRun, configPath string) {
	d.removeRun(run)
	if source, inline := inlineRunAt(configPath); inline && source != run && d.ownsInline(source) {
		d.removeRun(source)
	}
}

func (d *Daemon) removeRun(run sessionRun) {
	if d.runInUse(run) {
		return
	}
	removeInlineConfig(run.sessionID, run.generation)
	d.clearRuntimeState(run.sessionID, run.generation)
}

// settleReplacedRun is for a saved session that did not come back and was started again
// under its name: nobody said that what it ran can go.
func (d *Daemon) settleReplacedRun(old activeSimulationEntry, sim *Simulation) {
	if old.Generation == "" {
		return
	}
	run := sessionRun{old.Request.SessionID, old.Generation}
	d.settleRun(run, sim)
	if source, inline := inlineRunAt(old.Request.ConfigPath); inline && source != run && d.ownsInline(source) {
		d.settleRun(source, sim)
	}
}

// settleOrphanedRuns settles the runs that no session needs, after the saved ones were
// started: NIAC ended before it recorded or removed them. Without the list of saved
// sessions nobody knows which those are, so nothing is changed while one is set aside.
func (d *Daemon) settleOrphanedRuns() {
	if d.cfg.RecoveryPath == "" {
		return
	}
	if asides, err := storedfile.Asides(d.cfg.RecoveryPath); err != nil || len(asides) > 0 {
		return
	}
	entries, err := os.ReadDir(d.runtimeStateDir())
	if err != nil {
		return // no state, so no run
	}
	for _, entry := range entries {
		if run, ok := parseSessionRun(entry.Name(), "", ".json"); ok && entry.Type().IsRegular() {
			d.settleRun(run, nil)
		}
	}
}

// settleRun removes the files of run if nothing in them can be lost, and otherwise renames
// them. now is the session that took the place of run, if one did.
func (d *Daemon) settleRun(run sessionRun, now *Simulation) {
	if d.runInUse(run) {
		return
	}
	kept, ok := d.settleInlineConfig(run, now)
	if !ok {
		return // the state stays too, and shows whose the configuration is
	}
	if now != nil && !kept && d.sameRuntimeState(run, now) {
		d.clearRuntimeState(run.sessionID, run.generation)
		return
	}
	keepUnsaved(d.runtimeStateDir(), run.sessionID+"."+run.generation+".json", run.asideName(".json"),
		"The state of simulation %q, which did not come back,", run.sessionID)
}

// settleInlineConfig reports whether the configuration of run was kept under another name,
// and whether it was settled.
func (d *Daemon) settleInlineConfig(run sessionRun, now *Simulation) (bool, bool) {
	directory, err := inlineConfigDir()
	if err != nil {
		return false, false
	}
	name := inlineConfigName(run.sessionID, run.generation)
	info, err := os.Lstat(filepath.Join(directory, name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, true
	}
	if err != nil || !info.Mode().IsRegular() {
		return false, false
	}
	saved := scenarioFiles()
	if now != nil {
		saved = append(saved, now.ConfigPath)
	}
	content, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		return false, false
	}
	if contentIn(content, saved) || library.IsExampleDocument(content) {
		removeInlineConfig(run.sessionID, run.generation)
		return false, true
	}
	return true, keepUnsaved(directory, name, run.asideName(".yaml"),
		"The scenario of simulation %q, which did not come back and is saved nowhere else,", run.sessionID)
}

// scenarioFiles are the scenarios somebody saved, in the folders a scenario is started from.
func scenarioFiles() []string {
	var files []string
	for _, directory := range simulationConfigRoots() {
		entries, err := os.ReadDir(directory)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			extension := filepath.Ext(entry.Name())
			if (extension == ".yaml" || extension == ".yml") && !library.IsSessionSpill(entry.Name()) {
				files = append(files, filepath.Join(directory, entry.Name()))
			}
		}
	}
	return files
}

// contentIn reports whether one of files holds content. A file that cannot be read does not.
func contentIn(content []byte, files []string) bool {
	return slices.ContainsFunc(files, func(file string) bool {
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(content)) {
			return false
		}
		other, err := os.ReadFile(file)
		return err == nil && bytes.Equal(content, other)
	})
}

// sameRuntimeState reports whether run holds nothing that the devices of now do not have:
// no fault, edit or checkpoint. What only shows that time passed does not count.
func (d *Daemon) sameRuntimeState(run sessionRun, now *Simulation) bool {
	old, err := d.loadRuntimeState(run.sessionID, run.generation)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil || now.stack == nil {
		return false
	}
	current := now.stack.ExportDeviceStates()
	before, errBefore := withoutProgress(old)
	after, errAfter := withoutProgress(current)
	return errBefore == nil && errAfter == nil && bytes.Equal(before, after)
}

// withoutProgress encodes states, since what was read from a file has empty lists where a
// running device has none.
func withoutProgress(states map[string]devicestate.State) ([]byte, error) {
	settings := make(map[string]devicestate.State, len(states))
	for name, state := range states {
		state.Telemetry = devicestate.DeviceTelemetry{}
		state.ConsumedActions, state.CarrierLost, state.Events, state.Version = nil, nil, nil, 0
		settings[name] = state
	}
	return json.Marshal(settings)
}

// keepUnsaved renames a file and says so in the log. what names it, with a place for the
// session. It never replaces a file.
func keepUnsaved(directory, name, aside, what, sessionID string) bool {
	path := filepath.Join(directory, aside)
	err := renameToFree(directory, name, aside)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true
	case err != nil:
		logging.Warningf(what+" cannot be renamed to %s and stays %s: %v", sessionID, path, name, err)
		return false
	}
	logging.Warningf(what+" is now %s", sessionID, path)
	return true
}

func renameToFree(directory, name, aside string) error {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if _, err = root.Lstat(aside); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return root.Rename(name, aside)
}
