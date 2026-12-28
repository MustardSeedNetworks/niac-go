package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

const laterSessions = `{"schemaVersion":4,"runs":[]}`

// filesUnder maps every file below dir to what is in it.
func filesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// dataOfALaterVersion is a data directory with more runs than the daemon below keeps.
func dataOfALaterVersion(t *testing.T, sessions, history string) Config {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{
		DataDir:      dir,
		RecoveryPath: RecoveryPathIn(dir),
		StoragePath:  filepath.Join(dir, "niac.db"),
		StorageKeep:  1,
	}
	store, err := storage.Open(cfg.StoragePath, storage.RetainAll)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err = store.AddRun(storage.RunRecord{}); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	if history != "" {
		numberHistory(t, cfg.StoragePath, history)
	}
	if sessions != "" {
		if err = writeStateFile(
			filepath.Dir(cfg.RecoveryPath),
			filepath.Base(cfg.RecoveryPath),
			[]byte(sessions),
		); err != nil {
			t.Fatal(err)
		}
	}
	return cfg
}

func TestDataOfALaterVersionStopsTheStartAndStaysAsItIs(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ sessions, history, names string }{
		"the saved sessions": {sessions: laterSessions, names: activeSimulationFileName},
		"the run history":    {history: `{"format":2}`, names: "niac.db"},
		"both":               {sessions: laterSessions, history: `{"format":2}`, names: activeSimulationFileName},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := dataOfALaterVersion(t, tc.sessions, tc.history)
			before := filesUnder(t, cfg.DataDir)
			_, err := NewDaemon(cfg)
			if !errors.Is(err, ErrStateRefused) || !errors.Is(err, fileformat.ErrNewer) {
				t.Fatalf("NewDaemon = %v", err)
			}
			for _, want := range []string{tc.names, "Install that version again", "move the file"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%q does not say %q", err, want)
				}
			}
			if after := filesUnder(t, cfg.DataDir); !maps.Equal(after, before) {
				t.Errorf("files were changed: %d before, %d after", len(before), len(after))
			}
		})
	}
}

// Written during the run by hand, say: no start or stop of a session replaces it.
func TestSavingASessionDoesNotReplaceSessionsOfALaterVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), activeSimulationFileName)
	daemon := recoveryTestDaemon(t, path)
	if err := os.WriteFile(path, []byte(laterSessions), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := daemon.persistSessionsExcluding("none"); !errors.Is(err, fileformat.ErrNewer) {
		t.Errorf("persistSessionsExcluding = %v", err)
	}
	daemon.recoverActiveSimulation()
	if got := filesUnder(t, filepath.Dir(path)); len(got) != 1 || got[path] != laterSessions {
		t.Errorf("files = %q", got)
	}
}

// Both files had a number before the others, and stay as they were.
func TestTheNumberedStateFilesKeepTheirForm(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 26, 1, 2, 3, 0, time.UTC)
	entries := []activeSimulationEntry{{Request: api.SimulationRequest{SessionID: "a<b"}, Generation: "1"}}
	want, err := json.MarshalIndent(struct {
		SchemaVersion int                     `json:"schemaVersion"`
		Sessions      []activeSimulationEntry `json:"sessions"`
		SavedAt       time.Time               `json:"savedAt"`
	}{3, entries, at}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got, err := activeSimulationFormat().Encode(activeSimulationState{Sessions: entries, SavedAt: at})
	if err != nil || !bytes.Equal(got, append(want, '\n')) {
		t.Errorf("saved sessions = %s, %v; want %s", got, err, want)
	}
}

func TestRuntimeStateThatIsRefusedStaysAndIsNamed(t *testing.T) {
	t.Parallel()
	const generation = "00000000000000000000000000000001"
	valid, err := json.Marshal(runtimeStateRecord{
		SchemaVersion: runtimeStateSchemaVersion, SessionID: defaultSessionID, Generation: generation,
		Devices: map[string]devicestate.State{"router": {}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		content string
		want    error
	}{
		"valid":            {string(valid), nil},
		"a later version":  {strings.Replace(string(valid), `"schemaVersion":2`, `"schemaVersion":3`, 1), fileformat.ErrNewer},
		"an unknown field": {strings.Replace(string(valid), `{`, `{"more":1,`, 1), fileformat.ErrUnreadable},
		"half":             {string(valid[:len(valid)/2]), fileformat.ErrUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), activeSimulationFileName)
			file := runtimeStateName(defaultSessionID, generation)
			if writeErr := writeStateFile(filepath.Dir(path), file, []byte(tc.content)); writeErr != nil {
				t.Fatal(writeErr)
			}
			d := &Daemon{cfg: Config{RecoveryPath: path}}
			_, loadErr := d.loadRuntimeState(defaultSessionID, generation)
			if !errors.Is(loadErr, tc.want) || tc.want != nil && !strings.Contains(loadErr.Error(), file) {
				t.Errorf("loadRuntimeState = %v, want %v and the file's name", loadErr, tc.want)
			}
			if got := filesUnder(
				t,
				filepath.Dir(path),
			); len(got) != 1 ||
				got[filepath.Join(filepath.Dir(path), file)] != tc.content {
				t.Errorf("files = %q", got)
			}
		})
	}
}

// setAside returns the only file NIAC set aside beside path.
func setAside(t *testing.T, path string) string {
	t.Helper()
	asides, err := filepath.Glob(path + fileformat.UnreadMark + "*")
	if err != nil || len(asides) != 1 {
		t.Fatalf("set aside = %v, %v; want one file", asides, err)
	}
	return asides[0]
}

func TestTheRadioLedgerKeepsWhatItCannotRead(t *testing.T) {
	t.Parallel()
	link := hostradio.Link{Name: "wlan0"}
	for name, tc := range map[string]struct {
		content string
		want    error // of an edit
	}{
		"a later version": {`{"format":2,"links":{}}`, fileformat.ErrNewer},
		"no number":       {`{"boot":"b","links":[]}`, nil},
		"damaged":         {`{"format":1,`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, radioLedgerName)
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			err := radioLedger{directory: dir}.Lowered(link)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Lowered = %v, want %v", err, tc.want)
			}
			kept := path
			if tc.want == nil {
				kept = setAside(t, path)
				if links, linksErr := (radioLedger{directory: dir}).links(); linksErr != nil || len(links) != 1 {
					t.Errorf("links = %v, %v; want the one just taken down", links, linksErr)
				}
			}
			if got := filesUnder(t, dir)[kept]; got != tc.content {
				t.Errorf("%s = %q, want %q", kept, got, tc.content)
			}
		})
	}
}

// A path without a folder means the current one.
func TestSessionsAreSetAsideInTheCurrentFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	const name = "active-simulation.json"
	if err := os.WriteFile(name, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{cfg: Config{RecoveryPath: name}}
	aside, err := d.setSessionsAside()
	if err != nil {
		t.Fatal(err)
	}
	if data, readErr := os.ReadFile(aside); readErr != nil || string(data) != "{" {
		t.Errorf("%s = %q, %v", aside, data, readErr)
	}
}
