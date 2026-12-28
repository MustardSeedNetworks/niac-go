// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// fakeRelease is a release source, verifier and package manager that installs
// nothing. fail makes the installed release unhealthy.
type fakeRelease struct{ fail string }

func (fakeRelease) Latest(context.Context) (string, error) { return "v0.2.0", nil }

func (fakeRelease) Open(context.Context, string, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

func (fakeRelease) Verify(string, string, string) error { return nil }

func (fakeRelease) Fetch(_ context.Context, _ release.Source, tag, asset, dir string) (string, error) {
	path := filepath.Join(dir, asset)
	return path, os.WriteFile(path, []byte(tag), 0o600)
}

func (fakeRelease) Name() string                            { return "fake" }
func (fakeRelease) Asset(version, _ string) (string, error) { return "niac_" + version, nil }
func (fakeRelease) Apply(context.Context, string) error     { return nil }
func (fakeRelease) Reapply(context.Context, string) error   { return nil }
func (fakeRelease) Stop(context.Context) error              { return nil }
func (fakeRelease) Start(context.Context) error             { return nil }
func (fakeRelease) Down(context.Context) (bool, error)      { return false, nil }
func (fakeRelease) Restarts(context.Context) (int, error)   { return 0, nil }
func (f fakeRelease) health(_ context.Context, v string) error {
	if v == f.fail {
		return errors.New("not healthy")
	}
	return nil
}

type install struct {
	t       *testing.T
	dataDir string
	updater *update.Updater
	// finish is what the verb asks when the update has ended.
	finish func() error
}

func newInstall(t *testing.T, fake fakeRelease) install {
	t.Helper()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(parent, "niac")
	if err = os.Mkdir(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	trust, err := credstore.ProcessTrust()
	if err != nil {
		t.Fatal(err)
	}

	product := updatepolicy.Product()
	// An update on macOS writes out the installed files. A NIAC on this Mac is not the test's.
	product.DarwinBinary, product.LaunchdLabel = filepath.Join(t.TempDir(), "niac"), "niac.test"
	updater := &update.Updater{
		Product: product, Verifier: fake, Source: fake, Method: fake,
		DataDir: dataDir, LockDir: dataDir, DataDirTrust: trust, Running: "0.1.0", GOARCH: "amd64",
		Health: fake.health, HealthTimeout: 50 * time.Millisecond, Log: slog.New(slog.DiscardHandler),
	}
	// As the update verb does.
	finish := updatepolicy.Extend(t.Context(), updater)

	return install{t: t, dataDir: dataDir, updater: updater, finish: finish}
}

func (i install) write(name, content string) {
	i.t.Helper()
	path := filepath.Join(i.dataDir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		i.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		i.t.Fatal(err)
	}
}

func (i install) read(name string) string {
	i.t.Helper()
	content, err := os.ReadFile(filepath.Join(i.dataDir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		i.t.Fatal(err)
	}
	return string(content)
}

// record is what the daemon does at each start.
func (i install) record(name string) {
	i.t.Helper()
	if err := updatepolicy.RecordTokenFile(i.dataDir, filepath.Join(i.dataDir, name)); err != nil {
		i.t.Fatal(err)
	}
}

func (i install) update() {
	i.t.Helper()
	if _, err := i.updater.Run(i.t.Context()); err != nil {
		i.t.Fatalf("update: %v", err)
	}
	i.updater.Running = "0.2.0"
}

func (i install) rollBack() {
	i.t.Helper()
	if got, err := i.runRollback(); err != nil || got != "0.1.0" {
		i.t.Fatalf("rollback = %q, %v; want 0.1.0", got, err)
	}
}

func (i install) runRollback() (string, error) {
	i.t.Helper()
	request := update.Request{
		Action: update.ActionRollback, Version: "0.1.0",
		Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "admin",
	}
	if err := update.SaveRequest(i.dataDir, request); err != nil {
		i.t.Fatal(err)
	}
	return i.updater.Run(i.t.Context())
}

// staysUp is a release whose service must not be stopped.
type staysUp struct {
	fakeRelease

	t *testing.T
}

func (s staysUp) Stop(context.Context) error {
	s.t.Error("the service was stopped")
	return nil
}

// carries reports whether any file beside or in the data directory holds text.
func (i install) carries(text string) []string {
	i.t.Helper()
	var found []string
	err := filepath.WalkDir(filepath.Dir(i.dataDir), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, err := os.ReadFile(path)
		if strings.Contains(string(content), text) {
			found = append(found, path)
		}
		return err
	})
	if err != nil {
		i.t.Fatal(err)
	}
	return found
}

// secret is the token called name in these tests.
func secret(name string) string { return name + strings.Repeat("-0123456789", 3) }

// digestFile is a token file with the tokens called names.
func digestFile(t *testing.T, names ...string) string {
	t.Helper()
	var file tokenfile.File
	for _, name := range names {
		entry, err := tokenfile.NewEntry(name, secret(name), "admin")
		if err == nil {
			err = file.Add(entry)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return encode(t, file)
}

func encode(t *testing.T, file tokenfile.File) string {
	t.Helper()
	raw, err := file.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRollbackKeepsTheCurrentTokenFile(t *testing.T) {
	for _, name := range []string{"tokens.json", "Automation Tokens.JSON", filepath.Join("private", "api", "tokens.json")} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, fakeRelease{})
			before, current := digestFile(t, "kept", "removed"), digestFile(t, "kept", "added")
			i.write(name, before)
			i.write("niac.db", "before")
			i.record(name)
			i.update()
			i.write(name, current)
			i.write("niac.db", "after")

			i.rollBack()

			if got := i.read(name); got != current {
				t.Errorf("token file = %q, want the current one", got)
			}
			if got := i.read("niac.db"); got != "before" {
				t.Errorf("database = %q, want the restored one", got)
			}
			if found := i.carries(`"removed"`); len(found) > 0 {
				t.Errorf("a removed token is still in %v", found)
			}
			if err := i.finish(); err != nil {
				t.Errorf("the rollback reports %v", err)
			}
		})
	}
}

func TestRollbackFollowsATokenFileMadeOrDeletedSinceTheUpdate(t *testing.T) {
	name := filepath.Join("private", "tokens.json")

	made := newInstall(t, fakeRelease{})
	added := digestFile(t, "added")
	made.update()
	made.write(name, added)
	made.record(name)
	made.rollBack()
	if got := made.read(name); got != added {
		t.Errorf("a token file made since the update = %q after the rollback", got)
	}

	deleted := newInstall(t, fakeRelease{})
	deleted.write(name, digestFile(t, "removed"))
	deleted.record(name)
	deleted.update()
	if err := os.Remove(filepath.Join(deleted.dataDir, name)); err != nil {
		t.Fatal(err)
	}
	deleted.rollBack()
	deleted.wantNoTokens(name)
}

func TestRollbackLeavesTheLogAlone(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	log := filepath.Join("logs", "niac.log")
	i.write(log, "before\n")
	i.update()
	i.write(log, "before\nafter\n")

	i.rollBack()

	if got := i.read(log); got != "before\nafter\n" {
		t.Errorf("log = %q, want every line", got)
	}
}

// A failed update is undone within the minute, but the same rule holds.
func TestUndoneUpdateKeepsTheTokenFile(t *testing.T) {
	i := newInstall(t, fakeRelease{fail: "0.2.0"})
	current := digestFile(t, "current")
	i.write("tokens.json", current)
	i.record("tokens.json")
	if _, err := i.updater.Run(t.Context()); !errors.Is(err, update.ErrRolledBack) {
		t.Fatalf("update = %v, want ErrRolledBack", err)
	}
	if got := i.read("tokens.json"); got != current {
		t.Errorf("token file = %q", got)
	}
	if err := i.finish(); err != nil {
		t.Errorf("the update reports %v", err)
	}
}

// wantNoTokens checks the token file loads, as the daemon refuses to start on
// one that does not, and holds no token.
func (i install) wantNoTokens(name string) {
	i.t.Helper()
	raw := i.read(name)
	file, err := tokenfile.ParseFile([]byte(raw))
	if err != nil || len(file.Tokens) != 0 {
		i.t.Errorf("token file = %q, %v; want a valid one without tokens", raw, err)
	}
}

// The older token file must not stand in for one that could not be kept: a
// token in it may have been removed since. The way back still finishes.
func TestRollbackDropsTokensItCannotKeep(t *testing.T) {
	for name, current := range map[string]string{
		"too large": strings.Repeat(" ", 1<<20) + "x",
		"damaged":   "{",
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, fakeRelease{})
			i.write("tokens.json", digestFile(t, "revoked"))
			i.record("tokens.json")
			i.update()
			i.write("tokens.json", current)

			i.rollBack()

			i.wantNoTokens("tokens.json")
			err := i.finish()
			if !errors.Is(err, updatepolicy.ErrTokensDropped) || !strings.Contains(err.Error(), "tokens.json") {
				t.Errorf("the rollback reports %v, want the dropped tokens and their file", err)
			}
		})
	}
}

// A file nobody changed since the update began has nothing to carry over, and the
// older release ran on it, whether or not this one can read it.
func TestRollbackLeavesAnUnchangedTokenFile(t *testing.T) {
	for name, content := range map[string]string{
		"a format this release does not know": `{"format":1,"tokens":[{"value":"` + secret("a") + `","scope":"admin"}]}`,
		"a file this release cannot load":     `{"format":1,"tokens":"none"}`,
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, fakeRelease{})
			if got := i.runTwice(content, content, content); got != content {
				t.Errorf("token file = %s, want it unchanged", got)
			}
			if err := i.finish(); err != nil {
				t.Errorf("the rollback reports %v", err)
			}
			older := newInstall(t, fakeRelease{})
			for _, dir := range []install{older, i} {
				dir.write("tokens.json", content)
				dir.record("tokens.json")
			}
			if err := updatepolicy.ForwardTokens(t.Context(), older.dataDir, i.dataDir); err != nil {
				t.Errorf("ForwardTokens = %v", err)
			}
			if got := i.read("tokens.json"); got != content {
				t.Errorf("token file after a failed rollback = %s, want it unchanged", got)
			}
		})
	}
}

// The older release may refuse the whole file for one entry NIAC cannot use.
func TestRollbackLeavesOutAnUnusableEntry(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.write("tokens.json", digestFile(t, "good", "typo"))
	i.record("tokens.json")
	i.update()
	at := strings.LastIndex(digestFile(t, "good", "typo"), `"admin"`)
	i.write("tokens.json", digestFile(t, "good", "typo")[:at]+`"admni"}]}`)

	i.rollBack()

	if got, want := i.read("tokens.json"), digestFile(t, "good"); got != want {
		t.Errorf("token file = %s, want %s", got, want)
	}
	if err := i.finish(); !errors.Is(err, updatepolicy.ErrTokensDropped) ||
		!strings.Contains(err.Error(), `entry 2, "typo"`) {
		t.Errorf("the rollback reports %v, want the entry left out", err)
	}
}

func TestRollbackKeepsATokenFileOfExactlyTheLimit(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.write("tokens.json", digestFile(t, "older"))
	i.record("tokens.json")
	i.update()
	current := digestFile(t, "current")
	current += strings.Repeat(" ", 1<<20-len(current))
	i.write("tokens.json", current)

	i.rollBack()

	if got := i.read("tokens.json"); got != current {
		t.Errorf("token file has %d bytes, want all %d", len(got), len(current))
	}
	if err := i.finish(); err != nil {
		t.Errorf("the rollback reports %v", err)
	}
}

// An update that fails while the disk is full, say, is undone without a copy
// of the newer state.
func TestUndoneUpdateWithoutTheNewerStateDropsTheTokens(t *testing.T) {
	for name, tc := range map[string]struct {
		recorded bool
		want     string
	}{
		"the file is known":              {recorded: true, want: "add tokens to tokens.json again"},
		"the older release records none": {want: "check it for tokens you removed"},
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, fakeRelease{})
			i.write("tokens.json", digestFile(t, "revoked"))
			if tc.recorded {
				i.record("tokens.json")
			}
			if err := i.updater.AfterRestore(t.Context(), "", i.dataDir); err != nil {
				t.Fatalf("AfterRestore = %v; the way back must finish", err)
			}
			if tc.recorded {
				i.wantNoTokens("tokens.json")
			}
			err := i.finish()
			if !errors.Is(err, updatepolicy.ErrTokensDropped) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("the update reports %v, want %q", err, tc.want)
			}
		})
	}
}

// Without room for a copy of the newer state, the updater gives the live one. Tokens
// made since the update still work then, and a removed one does not, whether or not
// the undoing was cut short and begun again from a fresh copy of the older state.
func TestUndoneUpdateWithoutACopyKeepsTheLiveTokens(t *testing.T) {
	const live, room, mixed = "live", "copy", ""
	const none = `{"format":1,"tokens":[]}` + "\n"
	newer := digestFile(t, "kept", "made-since")
	for name, tc := range map[string]struct {
		attempts [][]string // what the updater gives the hook, one after the other
		live     string
		replaced bool // the cut came when the older data were live already
		want     string
		dropped  bool
	}{
		"once":                              {attempts: [][]string{{live}}, live: newer, want: newer},
		"cut short":                         {attempts: [][]string{{live}, {live}}, live: newer, want: newer},
		"cut short, with room for a copy":   {attempts: [][]string{{live}, {room, live}}, live: newer, want: newer},
		"cut short, without the copy again": {attempts: [][]string{{room, live}, {live}}, live: newer, want: newer},
		"a token removed after the copy": {
			attempts: [][]string{{live}, {room, live}}, live: digestFile(t, "kept"), want: digestFile(t, "kept"),
		},
		"cut short while the data were replaced": {
			attempts: [][]string{{live}, {mixed}}, live: newer, want: none, dropped: true,
		},
		"cut short after a copy went live": {
			attempts: [][]string{{room}, {room, live}}, live: newer, replaced: true, want: newer,
		},
		"cut short after the data went live without a copy": {
			attempts: [][]string{{live}, {live}}, live: newer, replaced: true, want: newer,
		},
		// Only the log of the first attempt says that the tokens were dropped.
		"cut short after an emptied file went live": {
			attempts: [][]string{{live}, {live}}, live: "{", replaced: true, want: none,
		},
		"a file this release cannot read": {
			attempts: [][]string{{live}, {live}}, live: "{", want: none, dropped: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, fakeRelease{})
			i.write("tokens.json", tc.live)
			i.record("tokens.json")
			taken := install{t: t, dataDir: t.TempDir()}
			taken.write("tokens.json", newer)
			taken.record("tokens.json")
			dirs := map[string]string{live: i.dataDir, room: taken.dataDir, mixed: ""}

			var got string
			var reported error
			for _, given := range tc.attempts {
				currents := make([]string, len(given))
				for n, name := range given {
					currents[n] = dirs[name]
				}
				got, reported = i.undo(digestFile(t, "kept", "removed"), currents)
				if tc.replaced {
					i.write("tokens.json", got)
				}
			}

			if got != tc.want {
				t.Errorf("token file = %s, want %s", got, tc.want)
			}
			if errors.Is(reported, updatepolicy.ErrTokensDropped) != tc.dropped {
				t.Errorf("the update reports %v, want dropped tokens: %v", reported, tc.dropped)
			}
		})
	}
}

// undo is one attempt to undo the update, in a new process as after a cut: it gives
// the hook currents, one after the other, and a fresh copy of the older token file.
// It returns the file the older release gets and what the update reports.
func (i install) undo(older string, currents []string) (string, error) {
	i.t.Helper()
	finish := updatepolicy.Extend(i.t.Context(), i.updater)
	prepared := install{t: i.t, dataDir: i.t.TempDir()}
	prepared.write("tokens.json", older)
	prepared.record("tokens.json")
	for _, current := range currents {
		if err := i.updater.AfterRestore(i.t.Context(), current, prepared.dataDir); err != nil {
			i.t.Fatal(err)
		}
	}
	return prepared.read("tokens.json"), finish()
}

// runTwice does what the updater does after a rollback that was cut short: it
// runs the step on one copy with the newer state, and then with the live one.
// An empty content is no token file. It returns the file the older release gets.
func (i install) runTwice(older, current, live string) string {
	i.t.Helper()
	at := func(name, content string) install {
		dir := install{t: i.t, dataDir: filepath.Join(filepath.Dir(i.dataDir), name)}
		if err := os.MkdirAll(dir.dataDir, 0o700); err != nil {
			i.t.Fatal(err)
		}
		if content != "" {
			dir.write("tokens.json", content)
			dir.record("tokens.json")
		}
		return dir
	}
	prepared := at("prepared", older)
	for _, newer := range []install{at("current", current), at(filepath.Base(i.dataDir), live)} {
		if err := i.updater.AfterRestore(i.t.Context(), newer.dataDir, prepared.dataDir); err != nil {
			i.t.Fatal(err)
		}
	}
	return prepared.read("tokens.json")
}

// A live file that still has a token, or a wider scope, that the first run took
// away brings neither back.
func TestSecondRunKeepsWhatTheFirstTookAway(t *testing.T) {
	readOnly := strings.ReplaceAll(digestFile(t, "kept"), `"admin"`, `"read-only"`)
	for name, tc := range map[string]struct {
		older, current, live, want string
		dropped                    string
	}{
		"a removed token": {
			older: digestFile(t, "kept", "removed"), current: digestFile(t, "kept"),
			live: digestFile(t, "kept", "removed"), want: digestFile(t, "kept"), dropped: ": removed",
		},
		"a token removed in between": {
			older: digestFile(t, "kept", "removed"), current: digestFile(t, "kept", "removed"),
			live: digestFile(t, "kept"), want: digestFile(t, "kept"),
		},
		"a narrowed scope": {
			older: digestFile(t, "kept"), current: readOnly, live: digestFile(t, "kept"), want: readOnly,
		},
		"a scope narrowed in between": {
			older: digestFile(t, "kept"), current: digestFile(t, "kept"), live: readOnly, want: readOnly,
		},
		"the first run could not read the token file": {
			older: digestFile(t, "removed"), current: strings.Repeat(" ", 1<<20) + "x",
			live: encode(t, tokenfile.File{}), want: encode(t, tokenfile.File{}), dropped: "add tokens to tokens.json again",
		},
		"a token file made in between": {
			live: digestFile(t, "added"), want: noTokens,
			dropped: "added. What was in it is now in tokens.json.unread-", // and the time
		},
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, fakeRelease{})
			if got := i.runTwice(tc.older, tc.current, tc.live); got != tc.want {
				t.Errorf("token file = %s; want %s", got, tc.want)
			}
			if got := i.read("tokens.json"); got != tc.live {
				t.Errorf("the live token file was changed to %s", got)
			}
			err := i.finish()
			if (err != nil) != (tc.dropped != "") || (err != nil && !strings.Contains(err.Error(), tc.dropped)) {
				t.Errorf("the rollback reports %v, want %q", err, tc.dropped)
			}
		})
	}
}

// The next update deletes the previous copy, and the tokens in it.
func TestOldCopiesOfTheTokenFileAreDeleted(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.write("tokens.json", "first")
	i.record("tokens.json")
	i.update()
	if len(i.carries("first")) == 0 {
		t.Fatal("no copy was taken, so there is nothing to test")
	}
	i.write("tokens.json", "second")

	// The fake source offers 0.2.0, so run the older version once more.
	i.updater.Running = "0.1.0"
	i.update()

	if found := i.carries("first"); len(found) > 0 {
		t.Errorf("the replaced token is still in %v", found)
	}
}

func TestRecordTokenFile(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	const record = "api-token-file.json"
	i.record("tokens.json")
	if got := i.read(record); got != "{\n  \"format\": 1,\n  \"path\": \"tokens.json\"\n}\n" {
		t.Errorf("record = %q", got)
	}
	for name, tokenFile := range map[string]string{
		"outside the data directory": filepath.Join(filepath.Dir(i.dataDir), "tokens.json"),
		"none":                       "",
	} {
		t.Run(name, func(t *testing.T) {
			i.record("tokens.json")
			if err := updatepolicy.RecordTokenFile(i.dataDir, tokenFile); err != nil {
				t.Fatal(err)
			}
			if got := i.read(record); got != "" {
				t.Errorf("record = %q, want none", got)
			}
		})
	}
}

// The service account owns the data directory and the verb runs as root, so a
// record must not lead the verb out of it.
func TestKeepTokenFileStaysInTheDataDirectory(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	outside := filepath.Join(filepath.Dir(i.dataDir), "outside")
	if err := os.WriteFile(outside, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	current := t.TempDir()
	record := filepath.Join(current, "api-token-file.json")
	for _, path := range []string{"../outside", "/" + strings.TrimPrefix(filepath.ToSlash(outside), "/")} {
		if err := os.WriteFile(record, []byte(`{"format":1,"path":"`+path+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := updatepolicy.KeepTokenFile(t.Context(), current, i.dataDir, false); err == nil {
			t.Errorf("a record that names %s was followed", path)
		}
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "untouched" {
		t.Errorf("the file outside = %q, %v", got, err)
	}
}

// linkedState is a data directory that records path as its token file and has a link
// to outside in place of link, path itself or a directory above it.
func linkedState(t *testing.T, path, link, outside string) install {
	t.Helper()
	state := install{t: t, dataDir: t.TempDir()}
	state.write("api-token-file.json", `{"format":1,"path":"`+path+`"}`)
	at := filepath.Join(state.dataDir, link)
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, link), at); err != nil {
		t.Skipf("no links here: %v", err)
	}
	return state
}

// Neither may a link that the service account can make, on the token file or on a
// directory that the update keeps as it is.
func TestTokenFileFollowsNoLinkOutOfTheDataDirectory(t *testing.T) {
	const path = "auth/tokens.json"
	for name, tc := range map[string]struct {
		link         string
		newer, older bool // which state has the link
		again        bool
	}{
		"a kept directory, newer":            {link: "auth", newer: true},
		"a kept directory, newer, again":     {link: "auth", newer: true, again: true},
		"a kept directory, older":            {link: "auth", older: true},
		"a kept directory, both, again":      {link: "auth", newer: true, older: true, again: true},
		"the token file, newer":              {link: path, newer: true},
		"the token file, newer, again":       {link: path, newer: true, again: true},
		"the token file, older":              {link: path, older: true},
		"the token file, both, and again":    {link: path, newer: true, older: true, again: true},
		"the token file, both, for one time": {link: path, newer: true, older: true},
	} {
		t.Run(name, func(t *testing.T) {
			outside := install{t: t, dataDir: t.TempDir()}
			outside.write(path, digestFile(t, "outside"))
			target := filepath.Join(outside.dataDir, path)
			state := func(linked bool) install {
				if linked {
					return linkedState(t, path, tc.link, outside.dataDir)
				}
				inside := install{t: t, dataDir: t.TempDir()}
				inside.write("api-token-file.json", `{"format":1,"path":"`+path+`"}`)
				inside.write(path, digestFile(t, "inside"))
				return inside
			}
			newer, older := state(tc.newer), state(tc.older)
			before, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			err = updatepolicy.KeepTokenFile(t.Context(), newer.dataDir, older.dataDir, tc.again)
			if !errors.Is(err, updatepolicy.ErrTokensDropped) ||
				!strings.Contains(err.Error(), filepath.FromSlash(path)) {
				t.Errorf("KeepTokenFile = %v; want the way back to finish and to name the file", err)
			}
			after, err := os.Stat(target)
			if err != nil || after.Mode() != before.Mode() || !after.ModTime().Equal(before.ModTime()) ||
				outside.read(path) != digestFile(t, "outside") {
				t.Errorf("the file outside was changed (%v)", err)
			}
			older.wantNoTokens(path)
			info, err := os.Lstat(filepath.Join(older.dataDir, tc.link))
			if err != nil || info.Mode()&fs.ModeSymlink != 0 {
				t.Errorf("the link is still there (%v)", err)
			}
		})
	}
}

// Going back and the undoing of a failed update both finish when the token file is a
// link out of the data directory, and the outcome says what became of it.
func TestGoingBackFinishesWithALinkedTokenFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no update begins there: TestUpdateWithALinkedTokenFileIsRefusedOnWindows")
	}
	for name, fails := range map[string]bool{"a rollback": false, "an update that fails": true} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, fakeRelease{})
			i.linkTokenFile()
			i.goBack(fails, func() {})
			i.wantNoTokens("tokens.json")
			err := i.finish()
			if !errors.Is(err, updatepolicy.ErrTokensDropped) ||
				!strings.Contains(err.Error(), "tokens.json was a link out of") {
				t.Errorf("the outcome says %v", err)
			}
		})
	}
}

// The Windows service does not start on data with a link in it, so an update there
// could not be undone: it changes nothing and names the link.
func TestUpdateWithALinkedTokenFileIsRefusedOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses it")
	}
	i := newInstall(t, fakeRelease{})
	i.linkTokenFile()
	i.updater.Method = staysUp{t: t}
	if _, err := i.updater.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "tokens.json") {
		t.Errorf("Run = %v; want a refusal that names the link", err)
	}
	if info, err := os.Lstat(filepath.Join(i.dataDir, "tokens.json")); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("tokens.json is no longer the link it was (%v)", err)
	}
}

// linkTokenFile makes the token file a link out of the data directory, to a file
// that has to be the same when the test ends.
func (i install) linkTokenFile() {
	i.t.Helper()
	outside, content := filepath.Join(i.t.TempDir(), "tokens.json"), digestFile(i.t, "outside")
	if err := os.WriteFile(outside, []byte(content), 0o600); err != nil {
		i.t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(i.dataDir, "tokens.json")); err != nil {
		i.t.Skipf("no links here: %v", err)
	}
	i.record("tokens.json")
	i.t.Cleanup(func() {
		if got, err := os.ReadFile(outside); err != nil || string(got) != content {
			i.t.Errorf("the file outside is %q (%v)", got, err)
		}
	})
}

// putRecord makes content the record of the token file, or removes it.
func (i install) putRecord(content string) {
	i.t.Helper()
	const record = "api-token-file.json"
	if content != "" {
		i.write(record, content)
		return
	}
	if err := os.Remove(filepath.Join(i.dataDir, record)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		i.t.Fatal(err)
	}
}

// goBack updates and goes back again, because the update fails or as a rollback.
// changed is what the newer release does to the data.
func (i install) goBack(fails bool, changed func()) {
	i.t.Helper()
	if !fails {
		i.update()
		changed()
		i.rollBack()
		return
	}
	i.updater.Health = func(_ context.Context, version string) error {
		if version != "0.2.0" {
			return nil
		}
		changed()
		return errors.New("not healthy")
	}
	if _, err := i.updater.Run(i.t.Context()); !errors.Is(err, update.ErrRolledBack) {
		i.t.Fatalf("Run = %v, want ErrRolledBack", err)
	}
}

// A record that names no file, in either state, does not stop the way back. Nobody
// but the operator can then say which file to check.
func TestGoingBackFinishesWithoutATokenFileRecord(t *testing.T) {
	const (
		outsideRecord = `{"format":1,"path":"../outside.json"}`
		checkFile     = "check it for tokens you removed during the update"
		nothing       = "<nil>"
	)
	for name, tc := range map[string]struct {
		older, newer, says string
	}{
		"both malformed":                    {older: "{", newer: "{", says: checkFile},
		"both outside the data directory":   {older: outsideRecord, newer: outsideRecord, says: checkFile},
		"the newer one without its folder":  {older: "{", newer: `{"format":1,"path":"gone/tokens.json"}`, says: nothing},
		"the newer one gone":                {older: "{", says: nothing},
		"the newer one malformed, no older": {newer: "{", says: checkFile},
	} {
		for _, fails := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, the update fails %v", name, fails), func(t *testing.T) {
				i := newInstall(t, fakeRelease{})
				outside := filepath.Join(filepath.Dir(i.dataDir), "outside.json")
				if err := os.WriteFile(outside, []byte("untouched"), 0o600); err != nil {
					t.Fatal(err)
				}
				i.putRecord(tc.older)
				i.goBack(fails, func() { i.putRecord(tc.newer) })
				if got := i.read("api-token-file.json"); got != tc.older {
					t.Errorf("the record is %q, want the older one %q", got, tc.older)
				}
				if got, err := os.ReadFile(outside); err != nil || string(got) != "untouched" {
					t.Errorf("the file outside is %q (%v)", got, err)
				}
				if got := fmt.Sprint(i.finish()); !strings.Contains(got, tc.says) {
					t.Errorf("the outcome says %s, want %q", got, tc.says)
				}
			})
		}
	}
}

// The update leaves a kept directory as it is, a link too, so its token file is the
// current one: nothing is dropped, and none is made beside it.
func TestTokenFileInAKeptDirectoryStays(t *testing.T) {
	const path = "auth/tokens.json"
	prepared := install{t: t, dataDir: t.TempDir()}
	prepared.write("api-token-file.json", `{"format":1,"path":"`+path+`"}`)
	outside := install{t: t, dataDir: t.TempDir()}
	outside.write(path, digestFile(t, "outside"))
	for _, live := range []install{outside, linkedState(t, path, "auth", outside.dataDir)} {
		live.write("api-token-file.json", `{"format":1,"path":"`+path+`"}`)
		for _, current := range []string{live.dataDir, ""} {
			if err := updatepolicy.KeepTokenFile(t.Context(), current, prepared.dataDir, true); err != nil {
				t.Errorf("KeepTokenFile = %v", err)
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(prepared.dataDir, "auth")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the older state got a directory that the update keeps (%v)", err)
	}
}

// The older release comes up, an administrator changes the tokens on it, and it
// is then found unhealthy.
func TestFailedRollbackKeepsWhatChangedMeanwhile(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.write("tokens.json", digestFile(t, "kept", "revoked"))
	i.record("tokens.json")
	i.update()
	i.write("tokens.json", digestFile(t, "kept", "revoked", "since"))
	i.updater.Health = func(_ context.Context, version string) error {
		if version != "0.1.0" {
			return nil
		}
		i.write("tokens.json", digestFile(t, "kept", "made"))
		return errors.New("not healthy")
	}
	request := update.Request{
		Action: update.ActionRollback, Version: "0.1.0",
		Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "admin",
	}
	if err := update.SaveRequest(i.dataDir, request); err != nil {
		t.Fatal(err)
	}
	if _, err := i.updater.Run(t.Context()); err == nil {
		t.Fatal("the rollback did not fail")
	}
	if got := i.read("tokens.json"); got != digestFile(t, "kept") {
		t.Errorf("token file = %s, want only the token nobody removed", got)
	}
	if err := i.finish(); !errors.Is(err, updatepolicy.ErrTokensDropped) || !strings.HasSuffix(err.Error(), ": made") {
		t.Errorf("the rollback reports %v, want the token that stopped working", err)
	}
}

// A rollback failed after the older release was up. What an administrator took
// away there stays away on the newer release.
func TestForwardTokens(t *testing.T) {
	const name = "tokens.json"
	readOnly := func(names ...string) string {
		return strings.ReplaceAll(digestFile(t, names...), `"admin"`, `"read-only"`)
	}
	for test, tc := range map[string]struct {
		older, newer, want string
		dropped            string // in the report, "" for none
	}{
		"nothing changed":          {older: digestFile(t, "a", "b"), newer: digestFile(t, "a", "b"), want: digestFile(t, "a", "b")},
		"one removed":              {older: digestFile(t, "a"), newer: digestFile(t, "a", "b"), want: digestFile(t, "a")},
		"every one removed":        {older: digestFile(t), newer: digestFile(t, "a"), want: digestFile(t)},
		"a lower scope":            {older: readOnly("a"), newer: digestFile(t, "a"), want: readOnly("a")},
		"a higher scope":           {older: digestFile(t, "a"), newer: readOnly("a"), want: readOnly("a")},
		"the file is gone":         {newer: digestFile(t, "a"), want: `{"format":1,"tokens":[]}` + "\n", dropped: "None works until"},
		"the file is damaged":      {older: "{", newer: digestFile(t, "a"), want: `{"format":1,"tokens":[]}` + "\n", dropped: "None works until"},
		"the newer one is damaged": {older: digestFile(t, "a"), newer: "{", want: `{"format":1,"tokens":[]}` + "\n", dropped: "None works until"},
		"one made on the older release": {
			older: digestFile(t, "a", "made"), newer: digestFile(t, "a", "b"), want: digestFile(t, "a"), dropped: ": made",
		},
		"no token file at all": {},
	} {
		t.Run(test, func(t *testing.T) {
			older, newer := newInstall(t, fakeRelease{}), newInstall(t, fakeRelease{})
			if tc.older != "" {
				older.write(name, tc.older)
			}
			if tc.newer != "" {
				newer.write(name, tc.newer)
				newer.record(name)
			}
			err := updatepolicy.ForwardTokens(t.Context(), older.dataDir, newer.dataDir)
			if tc.dropped == "" && err != nil {
				t.Errorf("ForwardTokens = %v", err)
			}
			if tc.dropped != "" &&
				(!errors.Is(err, updatepolicy.ErrTokensDropped) || !strings.Contains(err.Error(), tc.dropped)) {
				t.Errorf("ForwardTokens = %v, want %q reported", err, tc.dropped)
			}
			if got := newer.read(name); got != tc.want {
				t.Errorf("token file = %s, want %s", got, tc.want)
			}
		})
	}
}
