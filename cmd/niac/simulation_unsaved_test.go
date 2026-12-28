// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// runSimulationAgainst runs `niac simulation <args>` against a daemon that knows one unsaved
// scenario, and returns the changes it was asked for.
func runSimulationAgainst(t *testing.T, saveStatus int, args ...string) ([]string, error) {
	t.Helper()
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/csrf-token" {
			_, _ = w.Write([]byte(`{"token":"csrf"}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		got = append(got, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+strings.Trim(string(body), "{}")))
		w.Header().Set("Content-Type", "application/json")
		status := http.StatusOK
		switch {
		case r.Method == http.MethodPost:
			status = saveStatus
		case r.URL.Query().Get("discardUnsaved") != "true" && !slices.ContainsFunc(got, func(line string) bool {
			return strings.HasPrefix(line, http.MethodPost)
		}):
			status = http.StatusConflict
		}
		w.WriteHeader(status)
		if status >= http.StatusBadRequest {
			_, _ = w.Write([]byte(`{"error":{"code":"conflict","message":"refused","hint":"the way out"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"problems":[{"field":"line 2","reason":"no such key"}]}`))
	}))
	defer server.Close()

	root := &cobra.Command{Use: "niac", SilenceErrors: true, SilenceUsage: true}
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	addSimulationCommand(root, new(serviceOptions))
	root.SetArgs(append([]string{"simulation", "--api", server.URL}, args...))
	err := root.ExecuteContext(t.Context())
	return got, err
}

func TestEndingAnUnsavedScenario(t *testing.T) {
	t.Setenv("NIAC_API_TOKEN", "test")
	const save = `POST /api/v1/library/networks "name":"kept","fromSession":"lab"`
	for command, path := range map[string]string{
		"stop":   "DELETE /api/v1/sessions/lab?",
		"forget": "DELETE /api/v1/simulation/recovery?sessionId=lab&",
	} {
		plain := path[:len(path)-1]
		for _, tt := range []struct {
			name       string
			flags      []string
			saveStatus int
			want       []string
			fails      bool
		}{
			{"no flag", nil, 0, []string{plain}, true},
			{"discard", []string{"--discard-unsaved"}, 0, []string{path + "discardUnsaved=true"}, false},
			{"save", []string{"--save-as", "kept"}, http.StatusCreated, []string{save, plain}, false},
			{"not saved", []string{"--save-as", "kept"}, http.StatusConflict, []string{save}, true},
			{"both", []string{"--save-as", "kept", "--discard-unsaved"}, 0, nil, true},
		} {
			t.Run(command+"/"+tt.name, func(t *testing.T) {
				got, err := runSimulationAgainst(t, tt.saveStatus, append([]string{command, "lab"}, tt.flags...)...)
				if (err != nil) != tt.fails {
					t.Errorf("error = %v, want one: %v", err, tt.fails)
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("requests = %q, want %q", got, tt.want)
				}
			})
		}
	}
}

// A scenario that is refused today is saved all the same, and the command says what to fix.
func TestSaveAsNamesTheProblems(t *testing.T) {
	t.Setenv("NIAC_API_TOKEN", "test")
	output := captureStdout(t, func() {
		got, err := runSimulationAgainst(t, http.StatusCreated, "forget", "lab", "--save-as", "kept")
		if err != nil || len(got) != 2 {
			t.Errorf("requests = %q, error = %v; want the save and then the forget", got, err)
		}
	})
	if !strings.Contains(output, "problems to fix") || !strings.Contains(output, "line 2: no such key") {
		t.Errorf("output = %q", output)
	}
}
