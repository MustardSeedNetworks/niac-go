package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	activeSimulationSchemaVersion = 3
	// activeSimulationSchemaV2 is the last schema that predates the
	// per-session runtime generation. It migrates forward rather than
	// stranding the sessions it carries.
	activeSimulationSchemaV2     = 2
	activeSimulationFileName     = "active-simulation.json"
	maxActiveSimulationStateSize = 64 * 1024
	recoveryFileMode             = 0o600
	recoveryStateRecovered       = "recovered"
	recoveryStateFailed          = "failed"
)

type activeSimulationState struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Sessions      []activeSimulationEntry `json:"sessions"`
	SavedAt       time.Time               `json:"savedAt"`
}

type activeSimulationEntry struct {
	Request    api.SimulationRequest `json:"request"`
	Generation string                `json:"generation"`
	// ConfigName is the name the session was started under, which the staged
	// file in Request.ConfigPath no longer carries for an example.
	ConfigName string `json:"configName,omitempty"`
}

// DefaultDataDir returns the directory NIAC keeps its state under: the
// library's parent. It is the single-instance lock's key, so every process
// that builds a runtime -- the daemon, the Windows service and a `--once` run
// -- derives it the same way and cannot disagree about who is alone.
func DefaultDataDir() string {
	return filepath.Dir(libraryroot.Default())
}

// DefaultRecoveryPath returns the platform-aware daemon recovery record path.
func DefaultRecoveryPath() string {
	return filepath.Join(DefaultDataDir(), "state", activeSimulationFileName)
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
	if errors.Is(err, errUnusableRecoveryState) {
		// Startup could not set it aside, or something wrote it since. A start
		// must still succeed (#2092), and the caller is about to replace the
		// file, which can hold the operator's only list of saved sessions.
		aside, asideErr := quarantineRecoveryState(d.cfg.RecoveryPath)
		if asideErr != nil {
			return nil, fmt.Errorf("%w; and it could not be set aside: %w", err, asideErr)
		}
		logging.Warningf("unusable recovery state set aside as %s: %v", aside, err)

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
	state := activeSimulationState{
		SchemaVersion: activeSimulationSchemaVersion,
		SavedAt:       time.Now().UTC(),
	}
	for _, id := range ids {
		state.Sessions = append(state.Sessions, requests[id])
	}
	data, marshalErr := json.MarshalIndent(state, "", "  ")
	if marshalErr != nil {
		return fmt.Errorf("encode recovery state: %w", marshalErr)
	}
	data = append(data, '\n')
	return writeRecoveryState(d.cfg.RecoveryPath, data)
}

func writeRecoveryState(path string, data []byte) error {
	return writeStateFile(filepath.Dir(path), filepath.Base(path), data)
}

func (d *Daemon) clearActiveSimulation() error {
	if d.cfg.RecoveryPath == "" {
		return nil
	}
	removeErr := removeStateFile(filepath.Dir(d.cfg.RecoveryPath), filepath.Base(d.cfg.RecoveryPath))
	if removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		return removeErr
	}
	d.recovery = nil
	return nil
}

func (d *Daemon) recoverActiveSimulation() {
	if d.cfg.RecoveryPath == "" {
		return
	}
	state, readErr := readRecoveryState(d.cfg.RecoveryPath)
	if errors.Is(readErr, fs.ErrNotExist) {
		return
	}
	attemptedAt := time.Now().UTC()
	if readErr != nil {
		if errors.Is(readErr, errUnusableRecoveryState) {
			d.quarantineUnusableState(attemptedAt, readErr)

			return
		}
		d.setRecoveryFailure(attemptedAt, readErr)

		return
	}
	var failed []api.FailedRecoverySession
	for _, session := range state.Sessions {
		if startErr := d.startGeneration(
			session.Request,
			session.Generation,
			session.ConfigName,
			true,
		); startErr != nil {
			failed = append(failed, api.FailedRecoverySession{
				SessionID: session.Request.SessionID,
				Interface: session.Request.Interface,
				Reason:    RefusalText(startErr) + d.migrationHint(session.Request.ConfigPath),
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
	aside, renameErr := quarantineRecoveryState(d.cfg.RecoveryPath)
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

// dropRecoveryFailureLocked removes one session from the failed list. The list
// is replaced, not edited, because GetStatus hands the pointer out.
func (d *Daemon) dropRecoveryFailureLocked(sessionID string) {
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
	return scrubConfigSecrets(d.forgetSavedSession(sessionID), nil)
}

func (d *Daemon) forgetSavedSession(sessionID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.recovery == nil || !slices.ContainsFunc(d.recovery.Failed, func(f api.FailedRecoverySession) bool {
		return f.SessionID == sessionID
	}) {
		return api.ErrSavedSessionNotFound
	}
	saved, err := d.persistedSimulationRequests()
	if err != nil {
		return fmt.Errorf("forget saved session: %w", err)
	}
	entry, recorded := saved[sessionID]
	if persistErr := d.persistSessionsExcluding(sessionID); persistErr != nil {
		return fmt.Errorf("forget saved session: %w", persistErr)
	}
	if recorded {
		d.clearRuntimeState(sessionID, entry.Generation)
		d.removeInlineConfig(sessionID, entry.Generation)
	}
	d.dropRecoveryFailureLocked(sessionID)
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

// errUnusableRecoveryState marks state this build can neither read nor migrate
// forward. Such a file is stale rather than authoritative: the daemon sets it
// aside and carries on, because leaving it in place makes every later start
// fail while the install otherwise looks healthy (#2092).
var errUnusableRecoveryState = errors.New("recovery state is unusable")

func unusableRecoveryState(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errUnusableRecoveryState, fmt.Sprintf(format, args...))
}

// migrateRecoveryState brings state written by an older build up to the current
// schema. Every step so far is additive, so a field the older schema lacked is
// derived here rather than costing the operator their running sessions.
func migrateRecoveryState(state *activeSimulationState) error {
	for state.SchemaVersion < activeSimulationSchemaVersion {
		switch state.SchemaVersion {
		case activeSimulationSchemaV2:
			// Schema 3 gave every session a runtime generation so committed
			// state can be matched to the run that wrote it. Sessions saved
			// before that have none and mint one on the way forward.
			for i := range state.Sessions {
				generation, genErr := newRuntimeGeneration()
				if genErr != nil {
					return genErr
				}
				state.Sessions[i].Generation = generation
			}
		default:
			return unusableRecoveryState(
				"no migration from schema version %d", state.SchemaVersion,
			)
		}
		state.SchemaVersion++
	}
	if state.SchemaVersion != activeSimulationSchemaVersion {
		return unusableRecoveryState(
			"written by a newer build (schema version %d)", state.SchemaVersion,
		)
	}

	return nil
}

// quarantineRecoveryState renames unusable state aside, keeping the bytes for
// diagnosis while leaving nothing behind that a later start would read.
func quarantineRecoveryState(path string) (string, error) {
	aside := fmt.Sprintf("%s.unusable-%s", path, time.Now().UTC().Format("20060102T150405.000000000Z"))
	if err := os.Rename(path, aside); err != nil {
		return "", err
	}

	return aside, nil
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
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var state activeSimulationState
	if decodeErr := decoder.Decode(&state); decodeErr != nil {
		return activeSimulationState{}, unusableRecoveryState("decode: %v", decodeErr)
	}
	if trailingErr := decoder.Decode(new(struct{})); !errors.Is(trailingErr, io.EOF) {
		return activeSimulationState{}, unusableRecoveryState("contains trailing data")
	}
	if migrateErr := migrateRecoveryState(&state); migrateErr != nil {
		return activeSimulationState{}, migrateErr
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
