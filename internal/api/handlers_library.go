package api

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/content"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/sanitize"
	"github.com/MustardSeedNetworks/niac-go/internal/walkmeta"
)

// libraryReady returns true if the on-disk library opened cleanly; the
// handlers below short-circuit with 503 when it didn't, leaving the
// rest of the API serviceable.
func (s *Server) libraryReady() bool { return s.library != nil }

func (s *Server) writeLibraryUnavailable(w http.ResponseWriter, r *http.Request) {
	writeAPIError(w, r, apierr.New(
		apierr.Unavailable,
		"The content library failed to open when the daemon started, so it cannot be read or changed.",
		"The "+daemonLog()+" says why at startup; fix that (usually the library directory's "+
			"permissions or a full disk), then restart the daemon.",
	))
}

// libraryRefusal answers a library operation on name that failed: a name the
// library refuses, an entry that does not exist, a shipped example that is
// read-only, an entry that already exists, or a storage fault.
func libraryRefusal(err error, what, name, failed string) *apierr.Error {
	switch {
	case errors.Is(err, library.ErrInvalidName):
		return apierr.Wrap(err, apierr.InvalidInput, fmt.Sprintf("%q is not a name the library accepts.", name),
			"Use only letters, digits, dot, underscore and hyphen.").WithField("name")
	case errors.Is(err, library.ErrNotFound):
		return apierr.Wrap(err, apierr.NotFound, fmt.Sprintf("There is no %s named %q in the library.", what, name),
			"Reload the library page to see what it holds.")
	case errors.Is(err, library.ErrReadOnlyExample):
		return apierr.Wrap(err, apierr.Conflict, fmt.Sprintf("%q is a shipped example, which is read-only.", name),
			"Duplicate the example, then edit or save under the copy's name.")
	case errors.Is(err, library.ErrAlreadyExists):
		return apierr.Wrap(err, apierr.Conflict, fmt.Sprintf("The library already has a %s named %q.", what, name),
			"Pick another name, or delete the existing one first.").WithField("name")
	case errors.Is(err, library.ErrEmptyContent):
		return apierr.Wrap(err, apierr.InvalidInput, fmt.Sprintf("The %s is empty.", what),
			"Paste or choose the content to save.").WithField("content")
	}
	return hostFailure(err, failed)
}

// handleLibraryNetworks handles GET (list) and POST (upload) on
// /api/v1/library/networks.
func (s *Server) handleLibraryNetworks(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleLibraryNetworksList(w, r)
	case http.MethodPost:
		s.handleLibraryNetworkUpload(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		methodNotAllowed(w, r)
	}
}

// handleLibraryNetworkByName handles GET (read) and DELETE on
// /api/v1/library/networks/{name}.
func (s *Server) handleLibraryNetworkByName(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/library/networks/")
	if name == "" {
		writeAPIError(w, r, apierr.Invalid("name", "The request names no network.",
			"Append the network's name to the path: /api/v1/library/networks/<name>."))
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleLibraryNetworkRead(w, r, name)
	case http.MethodDelete:
		s.handleLibraryNetworkDelete(w, r, name)
	default:
		w.Header().Set("Allow", "GET, DELETE")
		methodNotAllowed(w, r)
	}
}

func (s *Server) handleLibraryNetworksList(w http.ResponseWriter, r *http.Request) {
	entries, err := s.library.ListNetworks()
	if err != nil {
		writeAPIError(w, r, hostFailure(err, "The library's networks could not be listed."))
		return
	}
	if hidesCredentials(r) {
		for i := range entries {
			// The size of the file counts the credentials that are not shown.
			entries[i].SizeBytes = 0
			if entries[i].Error != "" {
				// A parse error quotes the text it stopped at.
				entries[i].Error = "This scenario does not load."
			}
		}
	}
	resolver().WriteJSON(w, r, http.StatusOK, entries)
}

func (s *Server) handleLibraryNetworkRead(w http.ResponseWriter, r *http.Request, name string) {
	doc, err := s.library.ReadNetwork(name)
	if err != nil {
		writeAPIError(w, r, libraryRefusal(err, "network", name, fmt.Sprintf("Network %q could not be read.", name)))
		return
	}
	doc.Content = s.readableScenario(r, "network "+doc.Name, doc.Content)
	resolver().WriteJSON(w, r, http.StatusOK, doc)
}

type libraryNetworkUploadRequest struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	// CopyFrom names a shipped example to save into the library instead of
	// uploading Content. The copy is made here because a pack's document is
	// megabytes: sending it through the browser and back would only risk the
	// body cap. Name is optional with CopyFrom and defaults to "<example>-copy".
	CopyFrom string `json:"copyFrom,omitempty"`
}

func (s *Server) handleLibraryNetworkUpload(w http.ResponseWriter, r *http.Request) {
	var req libraryNetworkUploadRequest
	if !decodeJSONStrict(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}
	if req.CopyFrom != "" {
		s.handleLibraryExampleDuplicate(w, r, req)
		return
	}
	// The body cap covers worst-case JSON escaping; the YAML itself is bounded
	// separately at the size a scenario may actually be, the same pair of
	// limits a draft carries.
	if len(req.Content) > MaxScenarioConfigSize {
		writeAPIError(w, r, apierr.Invalid(
			"content",
			fmt.Sprintf(
				"The network is larger than the %s a scenario may be.",
				content.HumanBytes(MaxScenarioConfigSize),
			),
			"Split the scenario into smaller networks, or move large walks into the walk library.",
		))
		return
	}
	// The library used to accept anything that was non-empty, so a scenario
	// `niac validate` rejects could sit in the library until a start failed
	// on it. Refuse it at the door, with the codes every other surface uses.
	if details := s.validateScenarioYAML([]byte(req.Content)); len(details) > 0 {
		writeAPIError(w, r, apierr.New(apierr.ConfigInvalid,
			fmt.Sprintf("Network %q was not saved: the configuration is invalid.", req.Name),
			"Fix the problems listed (`niac validate` reports the same list), then save again.").
			WithDetails(details...))
		return
	}
	if err := s.library.WriteNetwork(req.Name, req.Content); err != nil {
		writeAPIError(w, r, libraryRefusal(err, "network", req.Name,
			fmt.Sprintf("Network %q could not be saved to the library.", req.Name)))
		return
	}
	resolver().WriteJSON(w, r, http.StatusCreated, map[string]any{
		"success": true,
		"name":    req.Name,
	})
}

// handleLibraryExampleDuplicate saves a shipped example into the library as an
// editable network. It runs behind the networks POST route, so it carries that
// route's CSRF, write limit and authenticated-session policy.
func (s *Server) handleLibraryExampleDuplicate(
	w http.ResponseWriter, r *http.Request, req libraryNetworkUploadRequest,
) {
	if req.Content != "" {
		writeAPIError(w, r, apierr.Invalid("content", "A copy of an example carries no content of its own.",
			"Send either copyFrom or content, not both."))
		return
	}
	name, err := s.library.DuplicateExample(req.CopyFrom, req.Name)
	switch {
	case err == nil:
		resolver().WriteJSON(w, r, http.StatusCreated, map[string]any{"success": true, "name": name})
	case errors.Is(err, library.ErrNotFound):
		writeAPIError(w, r, libraryRefusal(err, "example", req.CopyFrom, ""))
	case errors.Is(err, library.ErrReadOnlyExample):
		// The copy's name is taken by a shipped example.
		writeAPIError(w, r, libraryRefusal(library.ErrAlreadyExists, "network", req.Name, ""))
	default:
		writeAPIError(w, r, libraryRefusal(err, "network", req.Name,
			fmt.Sprintf("Example %q could not be copied into the library.", req.CopyFrom)))
	}
}

func (s *Server) handleLibraryNetworkDelete(w http.ResponseWriter, r *http.Request, name string) {
	if err := s.library.DeleteNetwork(name); err != nil {
		writeAPIError(w, r, libraryRefusal(err, "network", name, fmt.Sprintf("Network %q could not be deleted.", name)))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleLibraryFiles serves GET on /api/v1/library/{walks,pcaps},
// returning a flat list of file entries with name, size, and mtime.
// PR 3 ships the browser pages on top of this; uploads + deletes for
// walks/pcaps are deferred to a follow-up so this PR stays focused
// on the read path (which is what the picker integrations also need).
func (s *Server) handleLibraryFiles(w http.ResponseWriter, r *http.Request, kind library.Kind) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	// Method gating (GET-only) is enforced declaratively by the route registry
	// on /api/v1/library/{walks,pcaps}.
	entries, err := s.library.ListFiles(kind)
	if err != nil {
		writeAPIError(w, r, hostFailure(err, fmt.Sprintf("The library's %s could not be listed.", kind)))
		return
	}

	// Fall through to candidate directories when the library subdir
	// is empty. Without this, freshly-installed daemons return [] for
	// /api/v1/library/pcaps even with example pcaps right there in
	// the repo — and the Traffic page picker stays empty. Once an
	// operator drops files into ~/.niac/library/{walks,pcaps}/ the
	// fallback stops firing (library content wins).
	//
	// Candidates (in priority order):
	//   1. Sim-config-relative dir (legacy collectFiles path, only
	//      meaningful when a sim is running)
	//   2. examples/captures/ relative to cwd (bundled in the repo)
	//   3. examples/pcaps/ relative to cwd (older example layout)
	if len(entries) == 0 {
		if legacy, legacyErr := s.collectFiles(string(kind)); legacyErr == nil && len(legacy) > 0 {
			resolver().WriteJSON(w, r, http.StatusOK, libraryEntriesFromLegacy(legacy))
			return
		}
		for _, candidate := range fallbackDirsForKind(kind) {
			// Walks live in vendor-keyed subdirectories
			// (examples/device_walks/{cisco,juniper,...}/walk.txt),
			// so a flat scan finds nothing. Pcaps are flat —
			// the per-kind switch in scanFnForKind picks the
			// right walker.
			scanner := scanFnForKind(kind)
			if extras := scanner(candidate, extensionsForKind(kind)); len(extras) > 0 {
				resolver().WriteJSON(w, r, http.StatusOK, extras)
				return
			}
		}
	}
	resolver().WriteJSON(w, r, http.StatusOK, entries)
}

// fallbackDirsForKind returns the ordered list of directories to scan
// when the library subdir for `kind` is empty. Order matters — first
// non-empty hit wins.
func fallbackDirsForKind(kind library.Kind) []string {
	switch kind {
	case library.KindPcaps:
		return []string{"examples/captures", "examples/pcaps"}
	case library.KindWalks:
		return []string{"examples/walks", "examples/device_walks_sanitized", "examples/device_walks"}
	case library.KindNetworks:
		// networks list their shipped examples from the binary (see
		// library.ListNetworks) and the live editor / picker flow doesn't
		// need a cold-start fallback. Return nil so the
		// caller treats it as "no candidates" rather than panicking.
		return nil
	default:
		return nil
	}
}

// extensionsForKind is the per-kind file extension allow-list used by
// the candidate-dir scanner.
func extensionsForKind(kind library.Kind) []string {
	switch kind {
	case library.KindPcaps:
		return []string{".pcap", ".pcapng", ".cap"}
	case library.KindWalks:
		return []string{".walk", ".snmpwalk", ".txt"}
	case library.KindNetworks:
		// see fallbackDirsForKind — networks don't use this codepath.
		return nil
	default:
		return nil
	}
}

// scanFnForKind returns the directory scanner appropriate for `kind`.
// Walks need a recursive walker because the bundled
// examples/device_walks tree groups files by vendor subdirectory;
// a flat scan would return zero. Pcaps live in flat directories so
// the cheaper flat scan still applies.
func scanFnForKind(kind library.Kind) func(string, []string) []library.FileEntry {
	if kind == library.KindWalks {
		return scanDirRecursiveForExtensions
	}
	return scanDirForExtensions
}

// scanDirRecursiveForExtensions walks `dir` (any depth), returning
// entries whose extension matches one of `exts`. Vendor / model
// subdirectories are flattened — the returned Name is the basename
// only, matching the flat-scan contract callers already consume.
// Errors are swallowed (best-effort fallback content).
func scanDirRecursiveForExtensions(dir string, exts []string) []library.FileEntry {
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	allowed := make(map[string]bool, len(exts))
	for _, e := range exts {
		allowed[e] = true
	}
	var out []library.FileEntry
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil //nolint:nilerr // best-effort scan; skip unreadable subtrees
		}
		if !allowed[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil //nolint:nilerr // skip files we can't stat, keep walking
		}
		out = append(out, library.FileEntry{
			Name:       d.Name(),
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC(),
			Source:     library.SourceUser,
		})
		return nil
	})
	return out
}

// scanDirForExtensions walks dir non-recursively, returning entries
// whose extension matches one of `exts`. Errors (missing dir, perm
// issues) are swallowed — the caller treats this as best-effort
// fallback content.
func scanDirForExtensions(dir string, exts []string) []library.FileEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	allowed := make(map[string]bool, len(exts))
	for _, e := range exts {
		allowed[e] = true
	}
	var out []library.FileEntry
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if !allowed[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		info, statErr := e.Info()
		if statErr != nil {
			continue
		}
		out = append(out, library.FileEntry{
			Name:       e.Name(),
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC(),
			Source:     library.SourceUser,
		})
	}
	return out
}

// libraryEntriesFromLegacy converts the legacy collectFiles result
// shape (FileEntry with path / name / sizeBytes / modifiedAt) into
// the library.FileEntry shape (name / sizeBytes / modifiedAt /
// source). The legacy entries get source="user" since they originated
// from the operator's filesystem layout, not the library bootstrap.
func libraryEntriesFromLegacy(in []FileEntry) []library.FileEntry {
	out := make([]library.FileEntry, len(in))
	for i, e := range in {
		out[i] = library.FileEntry{
			Name:       e.Name,
			SizeBytes:  e.SizeBytes,
			ModifiedAt: e.Modified,
			Source:     library.SourceUser,
		}
	}
	return out
}

// handleLibraryWalks is the registered route handler for /api/v1/library/walks.
func (s *Server) handleLibraryWalks(w http.ResponseWriter, r *http.Request) {
	s.handleLibraryFiles(w, r, library.KindWalks)
}

// handleLibraryPcaps is the registered route handler for /api/v1/library/pcaps.
func (s *Server) handleLibraryPcaps(w http.ResponseWriter, r *http.Request) {
	s.handleLibraryFiles(w, r, library.KindPcaps)
}

// libraryWalkRevertRequest is the body for POST /api/v1/library/walks/revert.
type libraryWalkRevertRequest struct {
	Name string `json:"name"`
}

// handleLibraryWalkRevert handles POST /api/v1/library/walks/revert.
// It restores a walk from its preserved pristine ".orig" copy (see
// library.PreserveOriginal) and removes the sidecar, returning the
// walk to a clean "no edits" state. Responds with the refreshed
// FileEntry (edited=false) on success.
func (s *Server) handleLibraryWalkRevert(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	// Method gating (POST-only) is enforced declaratively by the route registry.
	var req libraryWalkRevertRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeAPIError(w, r, errWalkNameRequired)
		return
	}

	if err := s.library.RevertToOriginal(library.KindWalks, name); err != nil {
		if errors.Is(err, library.ErrNoOriginal) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.NotFound,
				fmt.Sprintf("Walk %q has no preserved original, so there is nothing to revert to.", name),
				"Only a walk that was edited or sanitized in NIAC keeps its original."))
			return
		}
		writeAPIError(w, r, libraryRefusal(err, "walk", name, fmt.Sprintf("Walk %q could not be reverted.", name)))
		return
	}

	entry, err := s.library.FileEntryByName(library.KindWalks, name)
	if err != nil {
		writeAPIError(w, r, hostFailure(err,
			fmt.Sprintf("Walk %q was reverted, but its library entry could not be read back.", name)))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, entry)
}

// maxSanitizeBatch caps a single sanitize-batch request, the same bulk-request
// cap devices batch-delete uses.
const maxSanitizeBatch = maxBatchItems

// sanitizeWalkResult reports the outcome of sanitizing a single walk as
// part of a single or batch sanitize request.
type sanitizeWalkResult struct {
	Name                 string `json:"name"`
	Success              bool   `json:"success"`
	Error                string `json:"error,omitempty"`
	IPsTransformed       int    `json:"ipsTransformed,omitempty"`
	HostnamesTransformed int    `json:"hostnamesTransformed,omitempty"`
}

// sanitizeWalk preserves name's pristine original (idempotent — a no-op if
// already preserved), reads the current content, runs it through
// internal/sanitize with the CLI's default options, and overwrites the
// entry with the sanitized bytes. The original stays recoverable via
// RevertToOriginal for as long as the .orig sidecar exists.
func (s *Server) sanitizeWalk(name string) (library.FileEntry, sanitize.Stats, error) {
	if err := s.library.PreserveOriginal(library.KindWalks, name); err != nil {
		return library.FileEntry{}, sanitize.Stats{}, err
	}

	content, err := s.library.ReadFile(library.KindWalks, name)
	if err != nil {
		return library.FileEntry{}, sanitize.Stats{}, err
	}

	sanitized, stats, err := sanitize.Content(content, nil, sanitize.DefaultOptions())
	if err != nil {
		return library.FileEntry{}, sanitize.Stats{}, err
	}

	sanitized = walkmeta.Ensure(sanitized, walkmeta.Captured)
	if writeErr := s.library.WriteFile(library.KindWalks, name, sanitized); writeErr != nil {
		return library.FileEntry{}, sanitize.Stats{}, writeErr
	}

	entry, err := s.library.FileEntryByName(library.KindWalks, name)
	if err != nil {
		return library.FileEntry{}, sanitize.Stats{}, err
	}
	return entry, stats, nil
}

// libraryWalkSanitizeRequest is the body for POST /api/v1/library/walks/sanitize.
type libraryWalkSanitizeRequest struct {
	Name string `json:"name"`
}

// handleLibraryWalkSanitize handles POST /api/v1/library/walks/sanitize. It
// preserves the walk's pristine original (if not already preserved) and
// overwrites the entry with a sanitized copy, responding with the refreshed
// FileEntry (edited=true) on success — mirroring handleLibraryWalkRevert's
// response shape.
func (s *Server) handleLibraryWalkSanitize(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	// Method gating (POST-only) is enforced declaratively by the route registry.
	var req libraryWalkSanitizeRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeAPIError(w, r, errWalkNameRequired)
		return
	}

	entry, _, err := s.sanitizeWalk(name)
	if err != nil {
		writeAPIError(w, r, libraryRefusal(err, "walk", name, fmt.Sprintf("Walk %q could not be sanitized.", name)))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, entry)
}

// libraryWalkSanitizeBatchRequest is the body for
// POST /api/v1/library/walks/sanitize-batch.
type libraryWalkSanitizeBatchRequest struct {
	Names []string `json:"names"`
}

// libraryWalkSanitizeBatchResponse reports per-walk outcomes rather than
// failing the whole request when some walks don't exist, mirroring
// handleDeviceBatchDelete's shape.
type libraryWalkSanitizeBatchResponse struct {
	Results   []sanitizeWalkResult `json:"results"`
	Sanitized int                  `json:"sanitized"`
	Failed    int                  `json:"failed"`
}

// handleLibraryWalkSanitizeBatch handles POST /api/v1/library/walks/sanitize-batch.
func (s *Server) handleLibraryWalkSanitizeBatch(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	// Method gating (POST-only) is enforced declaratively by the route registry.
	var req libraryWalkSanitizeBatchRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	if len(req.Names) == 0 {
		writeAPIError(
			w,
			r,
			apierr.Invalid("names", "The request names no walks to sanitize.", "Select at least one walk."),
		)
		return
	}
	if len(req.Names) > maxSanitizeBatch {
		writeAPIError(w, r, apierr.Invalid("names",
			fmt.Sprintf("A batch may sanitize at most %d walks; this one names %d.", maxSanitizeBatch, len(req.Names)),
			"Split the selection into smaller batches."))
		return
	}

	results := make([]sanitizeWalkResult, 0, len(req.Names))
	sanitized, failed := 0, 0

	for _, rawName := range req.Names {
		name := strings.TrimSpace(rawName)
		entry, stats, err := s.sanitizeWalk(name)
		if err != nil {
			failed++
			// Resolve logs the cause; the result says only what the operator can act on.
			refusal, _ := resolver().Resolve(r.Context(),
				libraryRefusal(err, "walk", name, fmt.Sprintf("Walk %q could not be sanitized.", name)))
			results = append(results, sanitizeWalkResult{Name: name, Success: false, Error: refusal.Message})
			continue
		}
		sanitized++
		results = append(results, sanitizeWalkResult{
			Name:                 entry.Name,
			Success:              true,
			IPsTransformed:       stats.IPsTransformed,
			HostnamesTransformed: stats.HostnamesTransformed,
		})
	}

	resolver().WriteJSON(w, r, http.StatusOK, libraryWalkSanitizeBatchResponse{
		Results:   results,
		Sanitized: sanitized,
		Failed:    failed,
	})
}

var errWalkNameRequired = apierr.Invalid("name", "The request names no walk.", "Send the walk's library name.")
