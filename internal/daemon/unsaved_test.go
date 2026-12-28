// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
)

func wantUnsaved(t *testing.T, err error, sessionID string) {
	t.Helper()
	if unsaved, ok := errors.AsType[*api.UnsavedScenarioError](err); !ok || unsaved.SessionID != sessionID {
		t.Fatalf("error = %v, want the refusal for the unsaved scenario of %q", err, sessionID)
	}
}

func wantScenario(t *testing.T, d *Daemon, sessionID string, want api.SessionScenario) {
	t.Helper()
	got, err := d.SessionScenario(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("scenario = %+v, want %+v", got, want)
	}
}

func TestStopKeepsAnUnsavedScenarioRunning(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	run := startInline(t, d, "lab", "recovery0")
	saved := filepath.Join(lab.configs, "saved.yaml")

	wantScenario(t, d, "lab", api.SessionScenario{Content: runtimeStateConfig, Unsaved: true})
	wantScenario(t, d, "", api.SessionScenario{Content: runtimeStateConfig, Unsaved: true})
	wantUnsaved(t, d.StopSavedSimulation("lab"), "lab")
	wantUnsaved(t, d.StopSavedSimulation(""), "lab")
	lab.want(t, lab.inline(run), lab.snapshot(run))
	if d.sessions.get("lab") == nil {
		t.Fatal("the refused stop ended the session")
	}

	// Saved, and then changed again before the stop.
	write(t, saved, runtimeStateConfig)
	wantScenario(t, d, "lab", api.SessionScenario{Content: runtimeStateConfig})
	write(t, lab.inline(run), changedScenario)
	wantUnsaved(t, d.StopSavedSimulation("lab"), "lab")

	write(t, saved, changedScenario)
	if err := d.StopSavedSimulation("lab"); err != nil {
		t.Fatal(err)
	}
	lab.want(t, saved)
}

func TestStopGivesUpAnUnsavedScenarioWhenTold(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	startInline(t, d, "lab", "recovery0")
	if err := d.StopSimulation("lab"); err != nil {
		t.Fatal(err)
	}
	lab.want(t)
}

func TestStopOfWhatIsKeptIsNotRefused(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	authored := filepath.Join(lab.configs, "authored.yaml")
	write(t, authored, runtimeStateConfig)
	for _, request := range []api.SimulationRequest{
		{SessionID: "lab", Interface: "recovery0", ConfigPath: authored},
		{SessionID: "lab", Interface: "recovery0", ScenarioName: "hospital"},
	} {
		if err := d.StartSimulation(request); err != nil {
			t.Fatal(err)
		}
		if err := d.StopSavedSimulation("lab"); err != nil {
			t.Fatalf("stop of %+v: %v", request, err)
		}
	}
	lab.want(t, authored)
}

// A file under the name of a running copy that NIAC did not write stays where it is.
func TestStopLeavesAHandPlacedFile(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	placed := lab.inline(sessionRun{"other", "00000000000000000000000000000001"})
	if err := os.MkdirAll(filepath.Dir(placed), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, placed, runtimeStateConfig)
	if err := d.StartSimulation(api.SimulationRequest{
		SessionID: "lab", Interface: "recovery0", ConfigPath: placed,
	}); err != nil {
		t.Fatal(err)
	}
	wantScenario(t, d, "lab", api.SessionScenario{Content: runtimeStateConfig})
	if err := d.StopSavedSimulation("lab"); err != nil {
		t.Fatal(err)
	}
	lab.want(t, placed)
}

func TestStopIsRefusedForAScenarioThatCannotBeRead(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	inline := lab.inline(startInline(t, d, "lab", "recovery0"))
	if err := os.Remove(inline); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(inline, 0o700); err != nil {
		t.Fatal(err)
	}
	wantUnsaved(t, d.StopSavedSimulation("lab"), "lab")
	if _, err := d.SessionScenario("lab"); err == nil {
		t.Fatal("a scenario that cannot be read was handed out")
	}
}

// Only the last session that runs from a file takes it along.
func TestStopIsRefusedForTheLastSessionOfAFile(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	first := startInline(t, d, "hospital", "recovery-hospital")
	if err := d.StartSimulation(api.SimulationRequest{
		SessionID: "warehouse", Interface: "recovery-warehouse", ConfigPath: lab.inline(first),
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.StopSavedSimulation("hospital"); err != nil {
		t.Fatal(err)
	}
	wantUnsaved(t, d.StopSavedSimulation("warehouse"), "warehouse")
	// A list that cannot be read says nothing about others, and the stop would replace it.
	write(t, lab.recoveryPath(), "{")
	wantUnsaved(t, d.StopSavedSimulation("warehouse"), "warehouse")
}

func TestForgetKeepsAnUnsavedScenario(t *testing.T) {
	lab := newLeftoverLab(t)
	d, run := lab.failedSession(t, nil)
	wantScenario(t, d, "lab", api.SessionScenario{Content: runtimeStateConfig, Unsaved: true})
	wantUnsaved(t, d.ForgetSavedScenario("lab"), "lab")
	lab.want(t, lab.inline(run), lab.snapshot(run))
	if got := failedIDs(d.GetStatus()); len(got) != 1 {
		t.Fatalf("failed = %v, want the session still listed", got)
	}
	saved := filepath.Join(lab.configs, "saved.yaml")
	write(t, saved, runtimeStateConfig)
	if err := d.ForgetSavedScenario("lab"); err != nil {
		t.Fatal(err)
	}
	lab.want(t, saved)
}

// A session that failed because its scenario is refused can still have the only copy.
func TestScenarioOfASessionThatIsRefusedToday(t *testing.T) {
	const refused = "devices:  # a comment stays\n  - name: r1\n    no_such_key: 7\n"
	lab := newLeftoverLab(t)
	d := lab.start(t)
	inline := lab.inline(startInline(t, d, "lab", "recovery0"))
	shutDown(t, d)
	write(t, inline, refused)
	d = lab.start(t)
	if got := failedIDs(d.GetStatus()); len(got) != 1 {
		t.Fatalf("failed = %v, want the session whose scenario is refused", got)
	}
	wantScenario(t, d, "lab", api.SessionScenario{Content: refused, Unsaved: true})
	wantUnsaved(t, d.ForgetSavedScenario("lab"), "lab")
	write(t, filepath.Join(lab.configs, "kept.yaml"), refused)
	if err := d.ForgetSavedScenario("lab"); err != nil {
		t.Fatal(err)
	}
	lab.want(t, filepath.Join(lab.configs, "kept.yaml"))
}

func TestForgetGivesUpAnUnsavedScenarioWhenTold(t *testing.T) {
	lab := newLeftoverLab(t)
	d, _ := lab.failedSession(t, nil)
	if err := d.ForgetSavedSession("lab"); err != nil {
		t.Fatal(err)
	}
	lab.want(t)
}

func TestScenarioOfNoSession(t *testing.T) {
	d := newLeftoverLab(t).start(t)
	for _, id := range []string{"", "nope"} {
		if _, err := d.SessionScenario(id); !errors.Is(err, api.ErrSimulationSessionNotFound) {
			t.Errorf("SessionScenario(%q) = %v", id, err)
		}
	}
}

// A shutdown is not a stop: it asks nothing and the scenario comes back.
func TestShutdownKeepsAnUnsavedScenario(t *testing.T) {
	lab := newLeftoverLab(t)
	d := lab.start(t)
	run := startInline(t, d, "lab", "recovery0")
	shutDown(t, d)
	if _, err := os.Stat(lab.inline(run)); err != nil {
		t.Fatal(err)
	}
	wantScenario(t, lab.start(t), "lab", api.SessionScenario{Content: runtimeStateConfig, Unsaved: true})
}
