package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.etcd.io/bbolt"

	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// The service manager must not start NIAC again and again on such data, and `niac
// status` says which file it is.
func TestDataThatIsRefusedNeedsTheOperator(t *testing.T) {
	for name, tc := range map[string]struct {
		file string
		put  func(t *testing.T, path string)
	}{
		"sessions of a later version": {
			file: filepath.Join("state", "active-simulation.json"),
			put:  func(t *testing.T, path string) { putFile(t, path, `{"schemaVersion":4}`) },
		},
		"a run history of a later version": {file: "niac.db", put: laterHistory},
		"a run history below the data":     {file: filepath.Join(".niac", "niac.db"), put: laterHistory},
	} {
		t.Run(name, func(t *testing.T) {
			isolateDataDir(t)
			t.Setenv("XPC_SERVICE_NAME", "")
			dataDir := daemon.DefaultDataDir()
			path := filepath.Join(dataDir, tc.file)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			tc.put(t, path)
			options := &daemonOptions{listen: "127.0.0.1:0", storagePath: "disabled", certDir: t.TempDir()}
			if filepath.Base(path) == "niac.db" {
				options.storagePath = path
			}
			err := runDaemon(options, versionInfo{})
			if got := exitCodeForError(err); got != exitNeedsOperator || !strings.Contains(err.Error(), path) {
				t.Errorf(
					"runDaemon = %v, exit status %d; want %d and the name of the file",
					err,
					got,
					exitNeedsOperator,
				)
			}

			reason := errors.New("no NIAC daemon is answering")
			if got := orRefusedData(reason, dataDir); errors.Is(got, reason) || !strings.Contains(got.Error(), path) {
				t.Errorf("status says %v", got)
			}
		})
	}
}

// A daemon that runs says which stored files it does not use, whether or not a
// simulation runs.
func TestStatusNamesTheFilesThatAreNotUsed(t *testing.T) {
	const aside, problem = "/data/niac.db.unread-1", "/data/tokens.json: cannot be read"
	for _, running := range []bool{false, true} {
		daemonAnswers := map[string]any{
			"/api/v1/runtime":    map[string]any{"running": running},
			"/api/v1/simulation": map[string]any{"historyAside": []string{aside}},
			"/api/v1/api-tokens": map[string]any{"problem": problem},
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(daemonAnswers[r.URL.Path])
		}))
		t.Cleanup(server.Close)
		result := checkStatus(t.Context(), &statusOptions{api: server.URL})
		text := captureStdout(t, func() { outputResult(result, false) })
		if !strings.Contains(text, aside) || !strings.Contains(text, problem) {
			t.Errorf("running %v: the text is %q", running, text)
		}
		var answer struct{ Notices []string }
		out := captureStdout(t, func() { outputResult(result, true) })
		if err := json.Unmarshal([]byte(out), &answer); err != nil {
			t.Fatalf("running %v: %v in %q", running, err, out)
		}
		if len(answer.Notices) != 2 || !strings.Contains(answer.Notices[0], aside) ||
			!strings.Contains(answer.Notices[1], problem) {
			t.Errorf("running %v: notices = %q", running, answer.Notices)
		}
	}
}

func putFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func laterHistory(t *testing.T, path string) {
	t.Helper()
	store, err := storage.Open(path, storage.RetainAll)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := bbolt.Open(path, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = errors.Join(db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket([]byte("about")).Put([]byte("format"), []byte(`{"format":2}`))
	}), db.Close())
	if err != nil {
		t.Fatal(err)
	}
}
