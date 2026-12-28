// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

const labNetwork = "devices:\n  - name: lab-switch\n    type: switch\n    mac: \"00:11:22:33:44:55\"\n" +
	"    ips: [\"10.0.0.1\"]\n    snmp_agent:\n      community: hunter2community\n"

// maintenanceHarness is a signed-in administrator over a library holding one
// network, with the daemon's restore behind the route.
func maintenanceHarness(t *testing.T) (*stepUpHarness, string) {
	t.Helper()
	h := newStepUpHarness(t)
	root := t.TempDir()
	lib, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	network := filepath.Join(lib.SubDir(library.KindNetworks), "lab.yaml")
	if err = os.WriteFile(network, []byte(labNetwork), 0o600); err != nil {
		t.Fatal(err)
	}
	h.server.library = lib
	h.server.fileLimiter = ratelimit.New(FileRateLimit, FileBurst)
	h.server.cfg.RestoreLibrary = support.Restore
	h.server.cfg.BackupLibrary = support.Backup
	h.server.cfg.SupportBundle = func(root string, out io.Writer) error {
		log := []byte("level=INFO msg=\"daemon started\"\n")
		return support.WriteLibraryBundle(support.BundleOptions{Log: log}, root, out)
	}
	// The routes take their limiters when they are built.
	h.mux = h.server.apiHandler()
	return h, network
}

func (h *stepUpHarness) post(path, body string, stepUp bool) *httptest.ResponseRecorder {
	h.t.Helper()
	header := map[string]string{"X-Csrf-Token": h.csrf}
	if stepUp {
		_, grant, _ := h.stepUp(accountTestPassword)
		header[StepUpHeader] = grant.Token
	}
	return h.do(http.MethodPost, path, body, h.cookies, header)
}

func TestLibraryBackupRestoresWhatItSaved(t *testing.T) {
	h, network := maintenanceHarness(t)

	backup := h.post("/api/v1/library/backup", "", false)
	if backup.Code != http.StatusOK {
		t.Fatalf("backup = %d %s", backup.Code, backup.Body)
	}
	if name := backup.Header().Get("Content-Disposition"); !strings.Contains(name, `filename="niac-library-`) {
		t.Fatalf("Content-Disposition = %q", name)
	}
	if left, _ := filepath.Glob(filepath.Join(h.server.cfg.DataDir, "library-backup-*")); len(left) != 0 {
		t.Fatalf("the backup left %v behind", left)
	}
	if err := os.WriteFile(network, []byte("devices: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	refused := h.post("/api/v1/library/restore", backup.Body.String(), false)
	if failed := decodeAPIError(t, refused); refused.Code != http.StatusForbidden || failed.Field != StepUpHeader {
		t.Fatalf("restore without a step-up = %d %+v", refused.Code, failed)
	}
	restored := h.post("/api/v1/library/restore", backup.Body.String(), true)
	if restored.Code != http.StatusOK {
		t.Fatalf("restore = %d %s", restored.Code, restored.Body)
	}
	if got, err := os.ReadFile(network); err != nil || string(got) != labNetwork {
		t.Fatalf("network after the restore = %q, %v", got, err)
	}
	if logs := h.logs.String(); !containsAll(logs, "event=library.backed_up", "event=library.restored", "user=admin") {
		t.Fatalf("backup and restore must be audited:\n%s", logs)
	}
}

// deadlineRecorder records the read deadline a handler asks its connection for.
type deadlineRecorder struct {
	*httptest.ResponseRecorder

	read time.Time
}

func (d *deadlineRecorder) SetReadDeadline(at time.Time) error {
	d.read = at
	return nil
}

func (d *deadlineRecorder) SetWriteDeadline(time.Time) error { return nil }

// TestLibraryRestoreExtendsItsReadTime: a large archive gets more time than the
// server gives an ordinary request, through everything that wraps the route.
func TestLibraryRestoreExtendsItsReadTime(t *testing.T) {
	h, _ := maintenanceHarness(t)
	_, grant, _ := h.stepUp(accountTestPassword)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/library/restore", strings.NewReader("not an archive"))
	for _, c := range h.cookies {
		req.AddCookie(c)
	}
	req.Header.Set("X-Csrf-Token", h.csrf)
	req.Header.Set(StepUpHeader, grant.Token)
	rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}

	h.mux.ServeHTTP(rec, req)

	if left := time.Until(rec.read); left < archiveTransferTimeout-time.Minute {
		t.Fatalf("read time left = %s, want about %s (status %d %s)", left, archiveTransferTimeout, rec.Code, rec.Body)
	}
}

// TestLibraryBesideNIACsOwnData: NIAC_LIBRARY_ROOT can name the directory that
// also holds the account. Neither the backup nor the restore is about that.
func TestLibraryBesideNIACsOwnData(t *testing.T) {
	h, _ := maintenanceHarness(t)
	data := h.server.cfg.DataDir
	lib, err := library.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	h.server.library = lib
	network := filepath.Join(lib.SubDir(library.KindNetworks), "lab.yaml")
	if err = os.WriteFile(network, []byte(labNetwork), 0o600); err != nil {
		t.Fatal(err)
	}
	own := func() []string {
		var files []string
		for _, dir := range []string{"auth", "auth-setup"} {
			found, globErr := filepath.Glob(filepath.Join(data, dir, "*"))
			if globErr != nil {
				t.Fatal(globErr)
			}
			files = append(files, found...)
		}
		return files
	}
	before := own()
	if len(before) == 0 {
		t.Fatal("the account's files are not in the data directory, so this proves nothing")
	}

	backup := h.post("/api/v1/library/backup", "", false)
	if backup.Code != http.StatusOK {
		t.Fatalf("backup = %d %s", backup.Code, backup.Body)
	}
	archive := backup.Body.String()
	for name := range untar(t, bytes.NewBufferString(archive)) {
		if top, _, _ := strings.Cut(name, "/"); name != "backup.json" && !slices.Contains(libraryroot.Contents(), top) {
			t.Errorf("the backup holds %s", name)
		}
	}
	restored := h.post("/api/v1/library/restore", archive, true)
	if restored.Code != http.StatusOK || strings.Contains(restored.Body.String(), "skipped") {
		t.Fatalf("restore = %d %s", restored.Code, restored.Body)
	}
	if after := own(); !slices.Equal(after, before) {
		t.Errorf("the restore changed NIAC's own files from %q to %q", before, after)
	}
	if !containsAll(h.logs.String(), "event=library.not_backed_up", "auth") {
		t.Errorf("the log does not name what was left out:\n%s", h.logs)
	}
}

func TestAnEmptyLibraryHasNothingToBackUp(t *testing.T) {
	h, _ := maintenanceHarness(t)
	h.server.cfg.BackupLibrary = func(string, io.Writer) ([]string, error) { return nil, ErrNothingToBackUp }
	rec := h.post("/api/v1/library/backup", "", false)
	if failed := decodeAPIError(t, rec); rec.Code/100 != 4 || failed.Message != "There is nothing to back up yet." {
		t.Errorf("backup = %d %+v", rec.Code, failed)
	}
}

func TestLibraryRestoreNamesWhatItSkipped(t *testing.T) {
	h, _ := maintenanceHarness(t)
	h.server.cfg.RestoreLibrary = func(archive io.Reader, _ string) ([]string, error) {
		_, err := io.Copy(io.Discard, archive)
		return strings.Split("a b c d e f g h i j k l", " "), err
	}
	rec := h.post("/api/v1/library/restore", "x", true)
	var got LibraryRestoreResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("restore = %d %s: %v", rec.Code, rec.Body, err)
	}
	if len(got.Skipped) != maxNamedEntries || got.Skipped[0] != "a" || got.SkippedMore != 2 {
		t.Errorf("restore = %+v, want ten names and 2 more", got)
	}
}

func TestLibraryRestoreRefusals(t *testing.T) {
	for name, tt := range map[string]struct {
		running bool
		restore func(io.Reader, string) ([]string, error)
		want    int
		field   string
	}{
		"not a backup": {restore: support.Restore, want: http.StatusBadRequest, field: "file"},
		"a later version's backup": {
			restore: func(io.Reader, string) ([]string, error) { return nil, ErrLaterBackup },
			want:    http.StatusBadRequest, field: "file",
		},
		"a running simulation": {running: true, restore: support.Restore, want: http.StatusConflict},
		"an unwritable library": {
			restore: func(io.Reader, string) ([]string, error) { return nil, errors.New("disk full") },
			want:    http.StatusInternalServerError,
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, network := maintenanceHarness(t)
			h.daemon.status.Sessions = []SimulationStatus{{Running: tt.running}}
			h.server.cfg.RestoreLibrary = tt.restore

			rec := h.post("/api/v1/library/restore", "not an archive", true)
			if failed := decodeAPIError(t, rec); rec.Code != tt.want || failed.Field != tt.field {
				t.Fatalf("restore = %d %s, want %d on field %q", rec.Code, rec.Body, tt.want, tt.field)
			}
			if got, err := os.ReadFile(network); err != nil || string(got) != labNetwork {
				t.Fatalf("a refused restore changed the library: %q, %v", got, err)
			}
		})
	}
}

func TestSupportBundleIsRedactedAndCarriesTheLog(t *testing.T) {
	h, network := maintenanceHarness(t)
	broken := filepath.Join(filepath.Dir(network), "broken.yaml")
	if err := os.WriteFile(broken, []byte("devices: [unclosed"), 0o600); err != nil {
		t.Fatal(err)
	}

	rec := h.do(http.MethodGet, "/api/v1/support-bundle", "", h.cookies, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("support bundle = %d %s", rec.Code, rec.Body)
	}
	files := untar(t, rec.Body)
	if !strings.Contains(files["logs/niac.log"], "daemon started") {
		t.Errorf("logs/niac.log = %q, want the daemon's log", files["logs/niac.log"])
	}
	if !strings.Contains(files["configs/lab.yaml"], "lab-switch") {
		t.Errorf("configs/lab.yaml = %q, want the scenario", files["configs/lab.yaml"])
	}
	if !strings.Contains(files["manifest.json"], "broken.yaml") {
		t.Errorf("manifest = %s, want the unreadable scenario named", files["manifest.json"])
	}
	for name, content := range files {
		if strings.Contains(content, "hunter2community") {
			t.Errorf("%s carries the SNMP community", name)
		}
	}
}

// The bundle carries the daemon's log, so a token that only reads or edits is
// refused.
func TestSupportBundleIsForAdministrators(t *testing.T) {
	for scope, want := range map[tokenstore.TokenScope]int{
		tokenstore.ScopeReadOnly:  http.StatusForbidden,
		tokenstore.ScopeReadWrite: http.StatusForbidden,
		tokenstore.ScopeAdmin:     http.StatusOK,
	} {
		t.Run(scope.String(), func(t *testing.T) {
			h, _ := maintenanceHarness(t)
			token := generateTestToken()
			h.server.SetTokens([]tokenstore.ScopedToken{{Value: token, Scope: scope}})

			rec := h.do(http.MethodGet, "/api/v1/support-bundle", "", nil,
				map[string]string{"Authorization": "Bearer " + token})
			if rec.Code != want {
				t.Fatalf("support bundle = %d %s, want %d", rec.Code, rec.Body, want)
			}
			if want == http.StatusForbidden {
				if got := rec.Header().Get("Content-Disposition"); got != "" {
					t.Errorf("a refused request got a download: %q", got)
				}
				return
			}
			if log := untar(t, rec.Body)["logs/niac.log"]; !strings.Contains(log, "daemon started") {
				t.Errorf("logs/niac.log = %q, want the daemon's log", log)
			}
		})
	}
}

func TestMaintenanceRoutePolicies(t *testing.T) {
	manifest := fetchRouteManifest(t)
	for _, path := range []string{"/api/v1/library/backup", "/api/v1/library/restore"} {
		if policy := manifest[path]; !policy.Auth || !policy.CSRF || !policy.RateLimited || policy.Scope != scopeAdmin {
			t.Errorf("%s policy = %+v, want auth + csrf + rate limit + admin scope", path, policy)
		}
	}
	if policy := manifest["/api/v1/support-bundle"]; !policy.Auth || !policy.RateLimited {
		t.Errorf("support bundle policy = %+v, want auth + rate limit", policy)
	}
}

func untar(t *testing.T, archive *bytes.Buffer) map[string]string {
	t.Helper()
	gz, err := gzip.NewReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for reader := tar.NewReader(gz); ; {
		header, nextErr := reader.Next()
		if errors.Is(nextErr, io.EOF) {
			return files
		}
		if nextErr != nil {
			t.Fatal(nextErr)
		}
		content, readErr := io.ReadAll(reader)
		if readErr != nil {
			t.Fatal(readErr)
		}
		files[header.Name] = string(content)
	}
}
