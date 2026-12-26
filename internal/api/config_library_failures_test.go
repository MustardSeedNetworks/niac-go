package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// TestConfigImportAndMergeRefusals: each refused import or merge names the
// input at fault, the finding (with its line) and the next step.
func TestConfigImportAndMergeRefusals(t *testing.T) {
	server, _ := newTestServer(t)
	tests := []struct {
		name        string
		handler     http.HandlerFunc
		body        any
		wantCode    apierr.Code
		wantField   string
		wantMessage string
		wantDetail  string
	}{
		{
			name: "empty import", handler: server.handleConfigImport,
			body:     ConfigImportRequest{Format: "yaml", Content: "  "},
			wantCode: apierr.InvalidInput, wantField: "content", wantMessage: "empty",
		},
		{
			name: "unknown format", handler: server.handleConfigImport,
			body:     ConfigImportRequest{Format: "xml", Content: "<x/>"},
			wantCode: apierr.InvalidInput, wantField: "format", wantMessage: "not one NIAC reads",
		},
		{
			name: "YAML that does not parse", handler: server.handleConfigImport,
			body:     ConfigImportRequest{Format: "yaml", Content: "devices:\n  - name: a\n   bad: indent\n"},
			wantCode: apierr.ConfigInvalid, wantMessage: "does not load", wantDetail: "content (line ",
		},
		{
			name: "merge without a base", handler: server.handleConfigMerge,
			body:     MergeConfigsRequest{Overlay: "devices: []"},
			wantCode: apierr.InvalidInput, wantField: "base", wantMessage: "base configuration is empty",
		},
		{
			name: "merge overlay that does not parse", handler: server.handleConfigMerge,
			body:     MergeConfigsRequest{Base: baseYAML, Overlay: "::not yaml::"},
			wantCode: apierr.ConfigInvalid, wantMessage: "overlay configuration does not load", wantDetail: "overlay",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			payload, err := json.Marshal(tt.body)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			tt.handler(
				rec,
				httptest.NewRequest(http.MethodPost, "/api/v1/config/import", strings.NewReader(string(payload))),
			)

			body := assertRefusal(t, rec, http.StatusBadRequest, tt.wantCode, tt.wantMessage, "")
			if body.Hint == "" || body.Field != tt.wantField {
				t.Errorf("body = %+v, want a hint and field %q", body, tt.wantField)
			}
			if tt.wantDetail != "" &&
				(len(body.Details) != 1 || !strings.Contains(body.Details[0].Field, tt.wantDetail)) {
				t.Errorf("details = %+v, want one naming %q", body.Details, tt.wantDetail)
			}
			assertContainsAll(t, "log", logs.String(), "request_id="+body.RequestID, "code="+string(tt.wantCode))
		})
	}
}

// TestImportStagingFailureIsTheHosts: a legacy import the daemon cannot stage
// on disk is the host's fault, classified, never "your file is invalid".
func TestImportStagingFailureIsTheHosts(t *testing.T) {
	full := fmt.Errorf("%w: write temp file: %w", errImportStaging,
		&fs.PathError{Op: "write", Path: "/tmp/niac-import-1.cfg", Err: errDiskFull})
	if got := importRefusal(full); got.Code != apierr.Precondition || !strings.Contains(got.Message, "disk is full") {
		t.Fatalf("importRefusal(disk full) = %+v, want a precondition naming the full disk", got)
	}
	odd := fmt.Errorf("%w: close temp file: %w", errImportStaging, errors.New("close: bad descriptor"))
	if got := importRefusal(odd); got.Code != apierr.Internal || strings.Contains(got.Message, "descriptor") {
		t.Fatalf("importRefusal(unclassified) = %+v, want an internal fault that does not quote the cause", got)
	}
}

// TestLibraryNetworkRefusals covers the library network family: read, save,
// delete and copy, each answered with what happened and what to do, and a
// storage fault that keeps its cause (and the library's paths) in the log.
func TestLibraryNetworkRefusals(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    apierr.Code
		wantMessage string
		wantHint    string
	}{
		{
			"bad name",
			library.ErrInvalidName,
			http.StatusBadRequest,
			apierr.InvalidInput,
			"not a name",
			"letters, digits",
		},
		{"missing", library.ErrNotFound, http.StatusNotFound, apierr.NotFound, "no network named", "Reload"},
		{"example", library.ErrReadOnlyExample, http.StatusConflict, apierr.Conflict, "read-only", "Duplicate"},
		{"exists", library.ErrAlreadyExists, http.StatusConflict, apierr.Conflict, "already has", "another name"},
		{"empty", library.ErrEmptyContent, http.StatusBadRequest, apierr.InvalidInput, "is empty", "content"},
		{
			"read-only library",
			&fs.PathError{Op: "open", Path: "/var/lib/niac/library/networks/clinic.yaml", Err: fs.ErrPermission},
			http.StatusForbidden, apierr.PermissionDenied, "permission denied", "",
		},
		{
			"disk full",
			&fs.PathError{Op: "write", Path: "/var/lib/niac/library/networks/.tmp", Err: errDiskFull},
			http.StatusUnprocessableEntity, apierr.Precondition, "disk is full", "Free space",
		},
		{
			"permission with no path is not a raw-socket problem",
			fmt.Errorf("library: %w", os.ErrPermission),
			http.StatusInternalServerError, apierr.Internal, "could not be saved", "request ID",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			rec := httptest.NewRecorder()
			writeAPIError(rec, httptest.NewRequest(http.MethodPost, "/api/v1/library/networks", nil),
				libraryRefusal(fmt.Errorf("write network clinic: %w", tt.err), i18n.RefusedNetworkMissing, "clinic",
					i18n.RefusedNetworkNotSaved))

			body := assertRefusal(t, rec, tt.wantStatus, tt.wantCode, tt.wantMessage, tt.wantHint)
			if strings.Contains(body.Hint, "setcap") {
				t.Errorf("a storage failure got the raw-socket hint: %q", body.Hint)
			}
			assertContainsAll(t, "log", logs.String(), "request_id="+body.RequestID, "write network clinic")
		})
	}
}

// TestLibraryNetworkSaveIntoAReadOnlyLibrary drives the real handler against
// a library directory the daemon cannot write.
func TestLibraryNetworkSaveIntoAReadOnlyLibrary(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not bind here")
	}
	server, root := newLibraryTestServer(t)
	networks := filepath.Join(root, "networks")
	if err := os.MkdirAll(networks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(networks, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(networks, 0o755) })
	logs := captureLogs(t)
	payload, err := json.Marshal(libraryNetworkUploadRequest{
		Name: "clinic", Content: "devices:\n  - name: r1\n    type: router\n    mac: \"02:00:00:00:00:01\"\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	admitted(server.handleLibraryNetworkUpload)(rec, httptest.NewRequest(http.MethodPost, "/api/v1/library/networks",
		strings.NewReader(string(payload))))

	body := assertRefusal(t, rec, http.StatusForbidden, apierr.PermissionDenied, "permission denied", "")
	if strings.Contains(body.Hint, "setcap") {
		t.Errorf("a storage failure got the raw-socket hint: %q", body.Hint)
	}
	assertContainsAll(t, "log", logs.String(), "request_id="+body.RequestID)
}
