package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

const (
	activeSimulationSchemaVersion = 3
	activeSimulationFileName      = "active-simulation.json"
	maxActiveSimulationStateSize  = 64 * 1024
	recoveryFileMode              = 0o600
	recoveryStateRecovered        = "recovered"
	recoveryStateFailed           = "failed"
)

type activeSimulationState struct {
	Sessions []activeSimulationEntry `json:"sessions"`
	SavedAt  time.Time               `json:"savedAt"`
}

// activeSimulationFormat numbers active-simulation.json in its field schemaVersion.
func activeSimulationFormat() fileformat.Format {
	return storedfile.Schema(activeSimulationSchemaVersion)
}

type activeSimulationEntry struct {
	Request    api.SimulationRequest `json:"request"`
	Generation string                `json:"generation"`
	// ConfigName is the name the session was started under, which the staged
	// file in Request.ConfigPath no longer carries for an example.
	ConfigName string `json:"configName,omitempty"`
}

// DefaultDataDir returns the directory NIAC keeps its state under. It is the single-instance lock's key, so every process
// that builds a runtime -- the daemon, the Windows service and a `--once` run
// -- derives it the same way and cannot disagree about who is alone.
func DefaultDataDir() string {
	return libraryroot.Data()
}

// RecoveryPathIn is the recovery record of a daemon with this data directory.
func RecoveryPathIn(dataDir string) string {
	return filepath.Join(dataDir, "state", activeSimulationFileName)
}

// DefaultRecoveryPath returns the platform-aware daemon recovery record path.
func DefaultRecoveryPath() string {
	return RecoveryPathIn(DefaultDataDir())
}

func (d *Daemon) persistActiveSimulation(sim *Simulation) error {
	if d.cfg.RecoveryPath == "" {
		return nil
	}
	requests, err := d.persistedSimulationRequests()
	if err != nil {
		return err
	}
	for id, simulation := range d.sessions.sessions {
		requests[id] = activeSimulationEntry{
			Request:    simulation.Request,
			Generation: simulation.runtimeGeneration,
			ConfigName: simulation.ConfigName,
		}
	}
	requests[sim.SessionID] = activeSimulationEntry{
		Request:    sim.Request,
		Generation: sim.runtimeGeneration,
		ConfigName: sim.ConfigName,
	}
	return d.persistSimulationRequests(requests)
}

func (d *Daemon) persistSessionsExcluding(sessionID string) error {
	if d.cfg.RecoveryPath == "" {
		return nil
	}
	requests, err := d.persistedSimulationRequests()
	if err != nil {
		return err
	}
	for id, simulation := range d.sessions.sessions {
		requests[id] = activeSimulationEntry{
			Request:    simulation.Request,
			Generation: simulation.runtimeGeneration,
			ConfigName: simulation.ConfigName,
		}
	}
	delete(requests, sessionID)
	if len(requests) == 0 {
		return d.clearActiveSimulation()
	}
	return d.persistSimulationRequests(requests)
}

func (d *Daemon) persistedSimulationRequests() (map[string]activeSimulationEntry, error) {
	requests := make(map[string]activeSimulationEntry, d.sessions.len()+1)
	state, err := readRecoveryState(d.cfg.RecoveryPath)
	if errors.Is(err, fs.ErrNotExist) {
		return requests, nil
	}
	if storedfile.Unreadable(err) {
		// Startup could not set it aside, or something wrote it since. A start
		// must still succeed (#2092), and the caller is about to replace the
		// file, which can hold the operator's only list of saved sessions.
		aside, asideErr := d.setSessionsAside()
		if asideErr != nil {
			return nil, fmt.Errorf("%w; and it could not be set aside: %w", err, asideErr)
		}
		logging.Warningf("unreadable recovery state set aside as %s: %v", aside, err)

		return requests, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read recovery state: %w", err)
	}
	for _, session := range state.Sessions {
		requests[session.Request.SessionID] = session
	}
	return requests, nil
}

func (d *Daemon) persistSimulationRequests(requests map[string]activeSimulationEntry) error {
	ids := make([]string, 0, len(requests))
	for id := range requests {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	state := activeSimulationState{SavedAt: time.Now().UTC()}
	for _, id := range ids {
		state.Sessions = append(state.Sessions, requests[id])
	}
	data, encodeErr := activeSimulationFormat().Encode(state)
	if encodeErr != nil {
		return fmt.Errorf("encode recovery state: %w", encodeErr)
	}
	return d.writeState(filepath.Dir(d.cfg.RecoveryPath), filepath.Base(d.cfg.RecoveryPath), data)
}

func (d *Daemon) clearActiveSimulation() error {
	if d.cfg.RecoveryPath == "" {
		return nil
	}
	removeErr := removeStateFile(filepath.Dir(d.cfg.RecoveryPath), filepath.Base(d.cfg.RecoveryPath))
	if removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		return removeErr
	}
	d.mu.Lock()
	d.recovery = nil
	d.mu.Unlock()
	return nil
}

// announceSavedSessions tells the status, before the API answers for the first
// time, that saved sessions are about to start. A record that cannot be read is
// left to recoverSavedSessionsLocked.
func (d *Daemon) announceSavedSessions() {
	if d.cfg.RecoveryPath == "" {
		return
	}
	state, err := readRecoveryState(d.cfg.RecoveryPath)
	if err != nil || len(state.Sessions) == 0 {
		return
	}
	message := fmt.Sprintf("%d saved simulations are starting again after a restart of NIAC.", len(state.Sessions))
	if len(state.Sessions) == 1 {
		message = "A saved simulation is starting again after a restart of NIAC."
	}
	d.mu.Lock()
	d.recovery = &api.SimulationRecovery{
		State:       api.RecoveryStarting,
		Message:     message,
		AttemptedAt: time.Now().UTC(),
	}
	d.mu.Unlock()
}

func (d *Daemon) recoverSavedSessionsLocked() {
	if d.cfg.RecoveryPath == "" {
		return
	}
	state, readErr := readRecoveryState(d.cfg.RecoveryPath)
	if errors.Is(readErr, fs.ErrNotExist) {
		return
	}
	attemptedAt := time.Now().UTC()
	if readErr != nil {
		if storedfile.Unreadable(readErr) {
			d.quarantineUnusableState(attemptedAt, readErr)

			return
		}
		d.setRecoveryFailure(attemptedAt, readErr)

		return
	}
	var failed []api.FailedRecoverySession
	for _, session := range state.Sessions {
		var startErr error = errStopping
		if !d.stopping.Load() {
			startErr = d.startGenerationLocked(session.Request, session.Generation, session.ConfigName, true)
		}
		if startErr != nil {
			failed = append(failed, api.FailedRecoverySession{
				SessionID: session.Request.SessionID,
				Interface: session.Request.Interface,
				Reason:    RefusalText(startErr),
			})
		}
	}
	if len(failed) != 0 {
		d.setSessionRecoveryFailure(attemptedAt, failed, len(state.Sessions))
		return
	}
	d.mu.Lock()
	d.recovery = &api.SimulationRecovery{
		State:       recoveryStateRecovered,
		Message:     fmt.Sprintf("%d active simulation sessions restored.", len(state.Sessions)),
		AttemptedAt: attemptedAt,
	}
	d.mu.Unlock()
	logging.Successf("✓ %d active simulation sessions recovered", len(state.Sessions))
}

// quarantineUnusableState sets stale state aside and reports where it went.
// The previous wording asked the operator to remove the file themselves, which
// left the daemon unable to start anything until they did (#2092).
func (d *Daemon) quarantineUnusableState(attemptedAt time.Time, recoveryErr error) {
	aside, renameErr := d.setSessionsAside()
	if renameErr != nil {
		d.setRecoveryFailure(attemptedAt, fmt.Errorf("%w; and it could not be set aside: %w", recoveryErr, renameErr))

		return
	}
	message := fmt.Sprintf(
		"Previous simulation state could not be read (%v) and was set aside as %s. Simulations can be started normally.",
		recoveryErr,
		aside,
	)
	d.mu.Lock()
	d.recovery = &api.SimulationRecovery{
		State:       recoveryStateFailed,
		Message:     message,
		AttemptedAt: attemptedAt,
	}
	d.mu.Unlock()
	logging.Warningf("%s", message)
}

// setSessionRecoveryFailure records saved sessions that did not come back. The
// others restarted, and nothing here stops a new start: the daemon keeps the
// failed records so a session returns when its interface does, and says how to
// let one go instead of asking the operator to edit a root-owned file.
func (d *Daemon) setSessionRecoveryFailure(attemptedAt time.Time, failed []api.FailedRecoverySession, saved int) {
	d.mu.Lock()
	d.recovery = &api.SimulationRecovery{
		State:       recoveryStateFailed,
		Message:     failedRecoveryMessage(failed),
		AttemptedAt: attemptedAt,
		Failed:      failed,
	}
	d.mu.Unlock()
	logging.Warningf("%s (%d of %d saved sessions restored)", failedRecoveryMessage(failed), saved-len(failed), saved)
}

func failedRecoveryMessage(failed []api.FailedRecoverySession) string {
	parts := make([]string, len(failed))
	for i, session := range failed {
		parts[i] = fmt.Sprintf("session %q: %s", session.SessionID, session.Reason)
	}
	return fmt.Sprintf(
		"Recovery failed: %s. The saved session is kept and retried at every restart; "+
			"other scenarios start normally. Forget it to stop retrying.",
		strings.Join(parts, "; "),
	)
}

// dropRecoveryFailure removes one session from the failed list. The list
// is replaced, not edited, because GetStatus hands the pointer out.
func (d *Daemon) dropRecoveryFailure(sessionID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.recovery == nil {
		return
	}
	index := slices.IndexFunc(d.recovery.Failed, func(f api.FailedRecoverySession) bool {
		return f.SessionID == sessionID
	})
	if index < 0 {
		return
	}
	next := *d.recovery
	next.Failed = slices.Delete(slices.Clone(d.recovery.Failed), index, index+1)
	if len(next.Failed) == 0 {
		d.recovery = nil
		return
	}
	next.Message = failedRecoveryMessage(next.Failed)
	d.recovery = &next
}

// ForgetSavedSession deletes a saved session that failed recovery -- its
// record, runtime state and inline configuration -- so it is not retried again.
// Only sessions listed in the recovery status qualify: a running session is
// stopped, not forgotten, and the daemon never drops a record on its own, since
// the interface may be a USB adapter that is simply unplugged.
func (d *Daemon) ForgetSavedSession(sessionID string) error {
	return scrubConfigSecrets(d.forgetSavedSession(sessionID, discardUnsaved), nil)
}

func (d *Daemon) forgetSavedSession(sessionID string, may savedOrDiscarded) error {
	d.changes.Lock()
	defer d.changes.Unlock()
	d.mu.RLock()
	recovery := d.recovery
	d.mu.RUnlock()
	if recovery == nil || !slices.ContainsFunc(recovery.Failed, func(f api.FailedRecoverySession) bool {
		return f.SessionID == sessionID
	}) {
		return api.ErrSavedSessionNotFound
	}
	saved, err := d.persistedSimulationRequests()
	if err != nil {
		return fmt.Errorf("forget saved session: %w", err)
	}
	entry, recorded := saved[sessionID]
	if recorded && may == onlySaved &&
		d.losesScenario(sessionRun{sessionID, entry.Generation}, entry.Request.ConfigPath) {
		return &api.UnsavedScenarioError{SessionID: sessionID}
	}
	if persistErr := d.persistSessionsExcluding(sessionID); persistErr != nil {
		return fmt.Errorf("forget saved session: %w", persistErr)
	}
	if recorded {
		d.discardRun(sessionRun{sessionID, entry.Generation}, entry.Request.ConfigPath)
	}
	d.dropRecoveryFailure(sessionID)
	logging.Infof("Forgot saved session %q", sessionID)
	return nil
}

func (d *Daemon) setRecoveryFailure(attemptedAt time.Time, recoveryErr error) {
	message := fmt.Sprintf(
		"Recovery failed: %v. Correct or remove %s before restarting.",
		recoveryErr,
		d.cfg.RecoveryPath,
	)
	d.mu.Lock()
	d.recovery = &api.SimulationRecovery{
		State:       recoveryStateFailed,
		Message:     message,
		AttemptedAt: attemptedAt,
	}
	d.mu.Unlock()
	logging.Warningf("%s", message)
}

// ErrStateRefused reports saved data that this version must not use. NIAC does not
// start on it and changes nothing in it.
var ErrStateRefused = errors.New("NIAC does not start on this data")

// CheckState refuses a start on saved sessions or a run history that a later version of
// NIAC wrote. It only reads.
//
// Those that are damaged or have no number pass: the daemon sets the file aside and
// carries on, because leaving it in place makes every later start fail while the install
// otherwise looks healthy (#2092).
func CheckState(recoveryPath, storagePath string) error {
	if recoveryPath != "" {
		if _, err := readRecoveryState(recoveryPath); storedfile.Later(err) {
			return fmt.Errorf("%w: %w", ErrStateRefused,
				storedfile.Advise(recoveryPath, "no saved simulation starts again", err))
		}
	}
	if err := storage.Check(storagePath); storedfile.Later(err) {
		return fmt.Errorf("%w: %w", ErrStateRefused,
			storedfile.Advise(storagePath, "NIAC begins a new run history", err))
	}
	return nil
}

// setSessionsAside renames the saved sessions out of the way, and returns where to.
func (d *Daemon) setSessionsAside() (string, error) {
	return storedfile.SetAside(d.cfg.RecoveryPath)
}

func readRecoveryState(path string) (activeSimulationState, error) {
	info, statErr := os.Lstat(path)
	if statErr != nil {
		return activeSimulationState{}, statErr
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return activeSimulationState{}, errors.New("recovery state cannot be a symbolic link")
	}
	if !info.Mode().IsRegular() {
		return activeSimulationState{}, errors.New("recovery state is not a regular file")
	}
	if info.Size() > maxActiveSimulationStateSize {
		return activeSimulationState{}, errors.New("recovery state exceeds the maximum size")
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		return activeSimulationState{}, readErr
	}
	var state activeSimulationState
	if decodeErr := activeSimulationFormat().Decode(data, &state); decodeErr != nil {
		return activeSimulationState{}, decodeErr
	}
	if len(state.Sessions) == 0 {
		return activeSimulationState{}, errors.New("recovery state contains no sessions")
	}
	seen := make(map[string]struct{}, len(state.Sessions))
	for _, session := range state.Sessions {
		request := session.Request
		if !validRuntimeGeneration(session.Generation) {
			return activeSimulationState{}, errors.New("recovery state contains an invalid generation")
		}
		if request.SessionID == "" || request.Interface == "" || request.ConfigPath == "" {
			return activeSimulationState{}, errors.New(
				"recovery state is missing session, interface, or configuration path",
			)
		}
		if _, duplicate := seen[request.SessionID]; duplicate {
			return activeSimulationState{}, errors.New(
				"recovery state contains a duplicate session ID",
			)
		}
		seen[request.SessionID] = struct{}{}
		if request.ConfigData != "" || request.ScenarioName != "" {
			return activeSimulationState{}, errors.New(
				"recovery state must reference persisted configuration paths",
			)
		}
	}
	return state, nil
}

// RefusalText is what a refused start says where no API response carries its
// hint: the recovery card, a `daemon --once` run. A refusal's error text alone
// omits the next step, such as the command that approves a binding.
func RefusalText(err error) string {
	if refusal, ok := apierr.As(err); ok && refusal.Hint != "" {
		return refusal.Message + " " + refusal.Hint
	}
	topology, ok := errors.AsType[*fabric.UnsafeTopologyError](err)
	if !ok {
		return err.Error()
	}
	findings := make([]string, 0, len(topology.Diagnostics))
	for _, diagnostic := range topology.Diagnostics {
		finding := diagnostic.Message
		if diagnostic.Hint != "" {
			finding += ". " + diagnostic.Hint
		}
		findings = append(findings, finding)
	}
	return strings.Join(findings, "; ")
}
