// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

type powerCut struct{}

// poweredHost is an install that loses power: it knows which release is installed, and
// cutAfter counts the updater's steps until the power goes.
type poweredHost struct {
	install

	installed string
	cutAfter  int
	lost      string
}

// packages is the package manager of a poweredHost.
type packages struct {
	fakeRelease

	host *poweredHost
}

func (p packages) Apply(_ context.Context, path string) error {
	_, p.host.installed, _ = strings.Cut(filepath.Base(path), "_")
	p.host.step()

	return nil
}

func (p packages) Reapply(ctx context.Context, path string) error { return p.Apply(ctx, path) }

func (p packages) Start(context.Context) error {
	p.host.step()

	return nil
}

func (h *poweredHost) step() {
	if h.cutAfter--; h.cutAfter == 0 {
		panic(powerCut{})
	}
}

func newHost(t *testing.T) *poweredHost {
	t.Helper()
	h := &poweredHost{install: newInstall(t, fakeRelease{}), installed: "0.1.0"}
	h.updater.Method = packages{host: h}
	h.updater.AfterStep = h.step
	h.setPassword(oldPassword)
	h.lost = h.addPasskey("lost")
	h.setAuthenticator(oldAuthenticator)
	h.write("tokens.json", digestFile(t, "kept", "revoked"))
	h.record("tokens.json")

	return h
}

// run runs the update verb, as the release that is installed, and reports
// whether the power went.
func (h *poweredHost) run() (bool, error) {
	h.t.Helper()
	h.updater.Running = h.installed
	var (
		cut bool
		err error
	)
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, cut = r.(powerCut); !cut {
					panic(r)
				}
			}
		}()
		_, err = h.updater.Run(h.t.Context())
	}()

	return cut, err
}

// changeAccess is an administrator taking access away.
func (h *poweredHost) changeAccess() {
	h.t.Helper()
	h.setPassword(newPassword)
	h.replaceFactors(h.lost)
	h.write("tokens.json", digestFile(h.t, "kept"))
}

// wantAccessChanged checks that nothing changeAccess took away is back, and that
// the data is of one version.
func (h *poweredHost) wantAccessChanged() {
	h.t.Helper()
	h.wantNewPassword()
	h.wantNewFactors()
	if got := h.read("tokens.json"); got != digestFile(h.t, "kept") {
		h.t.Errorf("token file = %s, want only the token nobody removed", got)
	}
	if err := update.CheckState(h.updater.Product, h.dataDir); err != nil {
		h.t.Error(err)
	}
}

// The power goes while the new release is up and access was changed on it. The
// release does not come up again, so the next run takes the update back.
func TestCutShortUpdateKeepsTheChangedAccess(t *testing.T) {
	h := newHost(t)
	up := true
	h.updater.Health = func(_ context.Context, version string) error {
		switch {
		case version == "0.1.0":
			return nil
		case up:
			up = false
			h.changeAccess()
			panic(powerCut{})
		default:
			return errors.New("not healthy")
		}
	}
	if cut, err := h.run(); !cut || h.installed != "0.2.0" {
		t.Fatalf("the power stayed on: %v, %s is installed", err, h.installed)
	}
	if _, err := h.run(); !errors.Is(err, update.ErrRolledBack) || h.installed != "0.1.0" {
		t.Fatalf("the next run = %v, %s is installed; want the update taken back", err, h.installed)
	}
	h.wantAccessChanged()
}

func askToRollBack(t *testing.T, dataDir string) {
	t.Helper()
	request := update.Request{
		Action: update.ActionRollback, Version: "0.1.0",
		Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "admin",
	}
	if err := update.SaveRequest(dataDir, request); err != nil {
		t.Fatal(err)
	}
}

// An update is cut short after every step, finished by the next run, and rolled
// back once access was changed.
func TestRollbackAfterACutShortUpdateKeepsTheChangedAccess(t *testing.T) {
	rolledBack := 0
	for steps := 1; ; steps++ {
		h := newHost(t)
		h.cutAfter = steps
		cut, err := h.run()
		if !cut && err != nil {
			t.Fatal(err)
		}
		h.cutAfter = 0
		if cut {
			_, _ = h.run() // it settles the update either way
		}
		if _, found, loadErr := update.LoadRollbackPoint(h.dataDir, h.installed); loadErr != nil {
			t.Fatal(loadErr)
		} else if found && h.installed == "0.2.0" {
			h.changeAccess()
			askToRollBack(t, h.dataDir)
			if _, err = h.run(); err != nil || h.installed != "0.1.0" {
				t.Fatalf("cut after step %d: rollback = %v, %s is installed", steps, err, h.installed)
			}
			h.wantAccessChanged()
			rolledBack++
		}
		if !cut {
			break
		}
	}
	if rolledBack < 2 {
		t.Errorf("%d rollbacks were tried; the test proves nothing", rolledBack)
	}
}

// The rollback itself is cut short after every step and finished by the next run.
func TestCutShortRollbackKeepsTheChangedAccess(t *testing.T) {
	for steps := 1; ; steps++ {
		h := newHost(t)
		if _, err := h.run(); err != nil {
			t.Fatal(err)
		}
		h.changeAccess()
		askToRollBack(t, h.dataDir)
		h.cutAfter = steps
		cut, err := h.run()
		if !cut && err != nil {
			t.Fatal(err)
		}
		h.cutAfter = 0
		if cut {
			if _, err = h.run(); err != nil && !errors.Is(err, update.ErrNotNewer) && !errors.Is(err, update.ErrHeld) {
				t.Errorf("cut after step %d: the next run = %v", steps, err)
			}
		}
		h.wantAccessChanged()
		if t.Failed() {
			t.Fatalf("cut after step %d", steps)
		}
		if !cut {
			break
		}
	}
}

// roots passes no directory when it could not copy the newer state, and a record
// may be damaged. The way back still finishes, and never with the older tokens.
func TestTokensAreDroppedWhenNothingSaysWhichToKeep(t *testing.T) {
	for name, record := range map[string]string{
		"no newer state":        "",
		"a record without path": `{"path":""}`,
		"a damaged record":      "{",
	} {
		t.Run(name, func(t *testing.T) {
			older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
			older.write("tokens.json", digestFile(t, "revoked"))
			older.record("tokens.json")
			current := ""
			if record != "" {
				newer.write("api-token-file.json", record)
				current = newer.dataDir
			}
			err := updatepolicy.KeepTokenFile(t.Context(), current, older.dataDir, false)
			if !errors.Is(err, updatepolicy.ErrTokensDropped) {
				t.Errorf("KeepTokenFile = %v, want the tokens dropped", err)
			}
			older.wantNoTokens("tokens.json")
		})
	}

	newer := newInstall(t, fakeRelease{})
	newer.write("tokens.json", digestFile(t, "revoked"))
	newer.record("tokens.json")
	err := updatepolicy.ForwardTokens(t.Context(), "", newer.dataDir)
	if !errors.Is(err, updatepolicy.ErrTokensDropped) {
		t.Errorf("ForwardTokens without an older state = %v, want the tokens dropped", err)
	}
	newer.wantNoTokens("tokens.json")
}

// The rollback failed and the newer state's record is damaged. The older state
// names the same file; without either, the operator has to look.
func TestForwardTokensWithADamagedRecord(t *testing.T) {
	const record = "api-token-file.json"
	for name, tc := range map[string]struct {
		older, olderRecord, want, report string
	}{
		"the older record names the file": {older: digestFile(t, "kept"), want: digestFile(t, "kept")},
		"and the older file is gone":      {want: digestFile(t), report: "None works until"},
		"both records are damaged": {
			older: digestFile(t, "kept"), olderRecord: "{",
			want: digestFile(t, "kept", "revoked"), report: "check it for tokens",
		},
	} {
		t.Run(name, func(t *testing.T) {
			older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
			older.record("tokens.json")
			if tc.older != "" {
				older.write("tokens.json", tc.older)
			}
			if tc.olderRecord != "" {
				older.write(record, tc.olderRecord)
			}
			newer.write("tokens.json", digestFile(t, "kept", "revoked"))
			newer.write(record, "{")

			err := updatepolicy.ForwardTokens(t.Context(), older.dataDir, newer.dataDir)
			if tc.report == "" && err != nil {
				t.Errorf("ForwardTokens = %v", err)
			}
			if tc.report != "" &&
				(!errors.Is(err, updatepolicy.ErrTokensDropped) || !strings.Contains(err.Error(), tc.report)) {
				t.Errorf("ForwardTokens = %v, want %q reported", err, tc.report)
			}
			got, err := tokenfile.ParseFile([]byte(newer.read("tokens.json")))
			if err != nil || encode(t, got) != tc.want {
				t.Errorf("token file = %s, %v; want %s", newer.read("tokens.json"), err, tc.want)
			}
		})
	}
}

// A token file that can be neither narrowed nor emptied goes: an error would put
// the newer state back with every token in it.
func TestTokenFileThatCannotBeWrittenIsRemoved(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a file whatever its mode is")
	}
	older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
	older.write("tokens.json", digestFile(t, "kept"))
	newer.write("tokens.json", digestFile(t, "kept", "revoked"))
	newer.record("tokens.json")
	path := filepath.Join(newer.dataDir, "tokens.json")
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}

	err := updatepolicy.ForwardTokens(t.Context(), older.dataDir, newer.dataDir)
	if !errors.Is(err, updatepolicy.ErrTokensDropped) || !strings.Contains(err.Error(), "was removed") {
		t.Errorf("ForwardTokens = %v, want the removed file reported", err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the token file is still there: %v", err)
	}
}
