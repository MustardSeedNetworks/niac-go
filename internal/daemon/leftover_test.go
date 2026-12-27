// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

const changedScenario = "# changed in the page\n" + runtimeStateConfig

// A leftoverLab is a daemon's configuration and state directories, which outlive the daemon.
type leftoverLab struct{ configs, state string }

func newLeftoverLab(t *testing.T) leftoverLab {
	t.Helper()
	t.Setenv(e2eDryRunEnv, "true")
	lab := leftoverLab{configs: t.TempDir(), state: t.TempDir()}
	t.Setenv("NIAC_CONFIGS_DIR", lab.configs)
	return lab
}

func (l leftoverLab) recoveryPath() string { return filepath.Join(l.state, activeSimulationFileName) }

// start is the service's own order: the saved sessions, then what nobody needs.
func (l leftoverLab) start(t *testing.T) *Daemon {
	t.Helper()
	d := recoveryTestDaemon(t, l.recoveryPath())
	bringBack(d)
	return d
}

func bringBack(d *Daemon) {
	d.recoverActiveSimulation()
	d.changes.Lock()
	defer d.changes.Unlock()
	d.settleOrphanedRuns()
}

func shutDown(t *testing.T, d *Daemon) {
	t.Helper()
	d.stopAllSimulations()
	if d.sessions.len() != 0 {
		t.Fatal("sessions still run after the shutdown")
	}
}

func startInline(t *testing.T, d *Daemon, sessionID, iface string) sessionRun {
	t.Helper()
	if err := d.StartSimulation(api.SimulationRequest{
		SessionID: sessionID, Interface: iface, ConfigData: runtimeStateConfig,
	}); err != nil {
		t.Fatal(err)
	}
	return sessionRun{sessionID, d.sessions.get(sessionID).runtimeGeneration}
}

func (l leftoverLab) inline(run sessionRun) string {
	return filepath.Join(l.configs, inlineConfigName(run.sessionID, run.generation))
}

func (l leftoverLab) snapshot(run sessionRun) string {
	return runtimeStatePath(l.state, run.sessionID, run.generation)
}

func (l leftoverLab) asideInline(run sessionRun) string {
	return filepath.Join(l.configs, run.asideName(".yaml"))
}

func (l leftoverLab) asideSnapshot(run sessionRun) string {
	return filepath.Join(l.state, runtimeStateDirName, run.asideName(".json"))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// want checks every file but the list of saved sessions.
func (l leftoverLab) want(t *testing.T, paths ...string) {
	t.Helper()
	got := filesUnder(t, l.configs)
	maps.Copy(got, filesUnder(t, l.state))
	delete(got, l.recoveryPath())
	names := slices.Sorted(maps.Keys(got))
	slices.Sort(paths)
	if !slices.Equal(names, paths) {
		t.Fatalf("files =\n  %s\nwant\n  %s", strings.Join(names, "\n  "), strings.Join(paths, "\n  "))
	}
}

func contentOf(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// failedSession leaves one saved session that did not come back, because its interface
// is not approved any more. before changes what it leaves.
func (l leftoverLab) failedSession(t *testing.T, before func(*Daemon, sessionRun)) (*Daemon, sessionRun) {
	t.Helper()
	first := l.start(t)
	run := startInline(t, first, "lab", "recovery0")
	if before != nil {
		before(first, run)
	}
	shutDown(t, first)
	second := recoveryTestDaemon(t, l.recoveryPath())
	approved := second.cfg.AttachmentPolicies
	second.cfg.AttachmentPolicies = directPolicies("recovery1")
	bringBack(second)
	if got := failedIDs(second.GetStatus()); !slices.Equal(got, []string{"lab"}) {
		t.Fatalf("failed = %v, want the session that lost its interface", got)
	}
	second.cfg.AttachmentPolicies = approved
	return second, run
}

func TestFailedSessionKeepsItsFiles(t *testing.T) {
	lab := newLeftoverLab(t)
	_, run := lab.failedSession(t, nil)
	lab.want(t, lab.inline(run), lab.snapshot(run))
}

func TestReplacedSessionLeavesNothingThatIsKeptElsewhere(t *testing.T) {
	lab := newLeftoverLab(t)
	d, _ := lab.failedSession(t, nil)
	now := startInline(t, d, "lab", "recovery0")
	lab.want(t, lab.inline(now), lab.snapshot(now))
}

func TestReplacedSessionKeepsAChangedScenario(t *testing.T) {
	lab := newLeftoverLab(t)
	d, run := lab.failedSession(t, func(_ *Daemon, run sessionRun) {
		write(t, lab.inline(run), changedScenario)
	})
	now := startInline(t, d, "lab", "recovery0")
	lab.want(t, lab.inline(now), lab.snapshot(now), lab.asideInline(run), lab.asideSnapshot(run))
	if got := contentOf(t, lab.asideInline(run)); got != changedScenario {
		t.Fatalf("kept scenario = %q, want the changed one", got)
	}
	// What was kept is a scenario like any other: it survives the stop and the next start.
	if err := d.StopSimulation("lab"); err != nil {
		t.Fatal(err)
	}
	lab.start(t)
	lab.want(t, lab.asideInline(run), lab.asideSnapshot(run))
}

func TestReplacedSessionDropsAChangedScenarioThatIsSaved(t *testing.T) {
	lab := newLeftoverLab(t)
	d, _ := lab.failedSession(t, func(_ *Daemon, run sessionRun) {
		write(t, lab.inline(run), changedScenario)
	})
	saved := filepath.Join(lab.configs, "saved.yaml")
	write(t, saved, changedScenario)
	now := startInline(t, d, "lab", "recovery0")
	lab.want(t, saved, lab.inline(now), lab.snapshot(now))
}

func TestReplacedSessionKeepsAChangedState(t *testing.T) {
	lab := newLeftoverLab(t)
	d, run := lab.failedSession(t, func(d *Daemon, _ sessionRun) {
		if err := runtimeTestStack(t, d).SetDeviceFault("runtime-switch", devicestate.FaultLatency, 777); err != nil {
			t.Fatal(err)
		}
	})
	before := contentOf(t, lab.snapshot(run))
	now := startInline(t, d, "lab", "recovery0")
	lab.want(t, lab.inline(now), lab.snapshot(now), lab.asideSnapshot(run))
	if got := contentOf(t, lab.asideSnapshot(run)); got != before {
		t.Fatal("the kept state is not the one the session had")
	}
}

// NIAC ended after it wrote the files and before it recorded the session, or after it took
// the session off the list and before it removed them.
func TestOrphanedRunIsSettledAtTheNextStart(t *testing.T) {
	for _, tt := range []struct {
		name  string
		saved bool
	}{{"saved nowhere else", false}, {"saved as a scenario", true}} {
		t.Run(tt.name, func(t *testing.T) {
			lab := newLeftoverLab(t)
			first := lab.start(t)
			run := startInline(t, first, "lab", "recovery0")
			shutDown(t, first)
			if err := os.Remove(lab.recoveryPath()); err != nil {
				t.Fatal(err)
			}
			want := []string{lab.asideSnapshot(run)}
			if tt.saved {
				saved := filepath.Join(lab.configs, "saved.yaml")
				write(t, saved, runtimeStateConfig)
				want = append(want, saved)
			} else {
				want = append(want, lab.asideInline(run))
			}
			lab.start(t)
			lab.want(t, want...)
			lab.start(t)
			lab.want(t, want...)
		})
	}
}

func TestUnreadableSessionsLeaveEveryFile(t *testing.T) {
	lab := newLeftoverLab(t)
	first := lab.start(t)
	run := startInline(t, first, "lab", "recovery0")
	shutDown(t, first)
	kept := func() {
		t.Helper()
		for _, path := range []string{lab.inline(run), lab.snapshot(run)} {
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("a file that the unreadable list may name is gone: %v", err)
			}
		}
	}
	// A folder in its place cannot be read, and is not set aside either.
	if err := os.Remove(lab.recoveryPath()); err != nil {
		t.Fatal(err)
	}
	d := recoveryTestDaemon(t, lab.recoveryPath())
	if err := os.Mkdir(lab.recoveryPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	bringBack(d)
	kept()
	if err := os.Remove(lab.recoveryPath()); err != nil {
		t.Fatal(err)
	}
	write(t, lab.recoveryPath(), "{")
	for range 2 { // the second start finds the damaged list set aside, and no other
		lab.start(t)
		kept()
	}
}

// Without a list of saved sessions only the running ones say what is needed.
func TestFileOfARunningSessionStaysWithoutSavedSessions(t *testing.T) {
	lab := newLeftoverLab(t)
	d := recoveryTestDaemon(t, "")
	first := startInline(t, d, "hospital", "recovery-hospital")
	if err := d.StartSimulation(api.SimulationRequest{
		SessionID: "warehouse", Interface: "recovery-warehouse", ConfigPath: lab.inline(first),
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.StopSimulation("hospital"); err != nil {
		t.Fatal(err)
	}
	lab.want(t, lab.inline(first))
}

func TestSessionStartedFromAnothersFile(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	first := startInline(t, d, "hospital", "recovery-hospital")
	if err := d.StartSimulation(api.SimulationRequest{
		SessionID: "warehouse", Interface: "recovery-warehouse", ConfigPath: lab.inline(first),
	}); err != nil {
		t.Fatal(err)
	}
	second := sessionRun{"warehouse", d.sessions.get("warehouse").runtimeGeneration}
	if err := d.StopSimulation("hospital"); err != nil {
		t.Fatal(err)
	}
	lab.want(t, lab.inline(first), lab.snapshot(first), lab.snapshot(second))
	shutDown(t, d)
	d = lab.start(t)
	lab.want(t, lab.inline(first), lab.snapshot(first), lab.snapshot(second))
	if err := d.StopSimulation("warehouse"); err != nil {
		t.Fatal(err)
	}
	lab.want(t)
}

// Files with the exact name of a run, but without the state that NIAC writes first.
func TestHandPlacedFileIsNeverTouched(t *testing.T) {
	lab := newLeftoverLab(t)
	placed := lab.inline(sessionRun{"lab", testInlineGeneration})
	write(t, placed, runtimeStateConfig)
	write(t, filepath.Join(lab.configs, "saved.yaml"), runtimeStateConfig)
	files := []string{placed, filepath.Join(lab.configs, "saved.yaml")}
	d := lab.start(t)
	lab.want(t, files...)
	for _, end := range []func(){
		func() {
			if err := d.StopSimulation("lab"); err != nil {
				t.Fatal(err)
			}
		},
		func() { shutDown(t, d) },
	} {
		if err := d.StartSimulation(api.SimulationRequest{
			SessionID: "lab", Interface: "recovery0", ConfigPath: placed,
		}); err != nil {
			t.Fatal(err)
		}
		end()
		if got := contentOf(t, placed); got != runtimeStateConfig {
			t.Fatalf("placed file = %q", got)
		}
	}
	// Replaced after it did not come back.
	d = recoveryTestDaemon(t, lab.recoveryPath())
	now := startInline(t, d, "lab", "recovery0")
	lab.want(t, append(files, lab.inline(now), lab.snapshot(now))...)
}

func TestKeptFileIsNotReplaced(t *testing.T) {
	lab := newLeftoverLab(t)
	d, run := lab.failedSession(t, func(_ *Daemon, run sessionRun) {
		write(t, lab.inline(run), changedScenario)
	})
	write(t, lab.asideInline(run), "mine")
	now := startInline(t, d, "lab", "recovery0")
	lab.want(t, lab.inline(now), lab.snapshot(now), lab.asideInline(run), lab.inline(run), lab.snapshot(run))
	if contentOf(t, lab.asideInline(run)) != "mine" || contentOf(t, lab.inline(run)) != changedScenario {
		t.Fatal("a kept file was replaced")
	}
}

func TestFailedStartLeavesNoFiles(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	write(t, filepath.Join(lab.state, "keep"), "")
	if err := os.Mkdir(lab.recoveryPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.StartSimulation(api.SimulationRequest{
		SessionID: "lab", Interface: "recovery0", ConfigData: runtimeStateConfig,
	}); err == nil {
		t.Fatal("start succeeded with an unwritable list of sessions")
	}
	lab.want(t, filepath.Join(lab.state, "keep"))
}

func TestReplacedSessionDropsAShippedExample(t *testing.T) {
	lab := newLeftoverLab(t)
	d := recoveryTestDaemon(t, lab.recoveryPath())
	shipped, err := d.examples.Content("hospital")
	if err != nil {
		t.Fatal(err)
	}
	d, _ = lab.failedSession(t, func(_ *Daemon, run sessionRun) {
		write(t, lab.inline(run), string(shipped))
	})
	now := startInline(t, d, "lab", "recovery0")
	lab.want(t, lab.inline(now), lab.snapshot(now))
}

func TestStartSettlesOrphanedRuns(t *testing.T) {
	lab := newLeftoverLab(t)
	first := lab.start(t)
	run := startInline(t, first, "lab", "recovery0")
	shutDown(t, first)
	if err := os.Remove(lab.recoveryPath()); err != nil {
		t.Fatal(err)
	}
	d, err := NewDaemon(Config{
		ListenAddr: "127.0.0.1:0", Token: "test-token-123", StoragePath: "disabled",
		DataDir: t.TempDir(), CertDir: t.TempDir(), RecoveryPath: lab.recoveryPath(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Shutdown(t.Context()) }()
	lab.want(t, lab.asideInline(run), lab.asideSnapshot(run))
}
