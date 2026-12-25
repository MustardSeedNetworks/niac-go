// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
)

// archiveTransferTimeout replaces the server's ordinary read and write
// timeouts for a library archive, which can hold gigabytes of captures.
const archiveTransferTimeout = 30 * time.Minute

// maxLibraryArchiveBytes bounds an uploaded backup: the 16 GiB of content a
// restore accepts, with room for the archive's own headers.
const maxLibraryArchiveBytes = 17 << 30

// ErrNothingToBackUp is what ServerConfig.BackupLibrary returns for a library
// without files.
var ErrNothingToBackUp = errors.New("nothing to back up")

// downloadStamp dates a downloaded file's name.
const downloadStamp = "20060102-150405"

// LibraryRestoreResponse answers a finished library restore.
type LibraryRestoreResponse struct {
	Status string `json:"status"`
	// Skipped names what the archive holds besides a library, which was not
	// restored: the first maxNamedEntries, and SkippedMore the number of others.
	Skipped     []string `json:"skipped,omitempty"`
	SkippedMore int      `json:"skippedMore,omitempty"`
}

// maxNamedEntries bounds the names an answer or a log line carries, because an
// archive can hold a hundred thousand.
const maxNamedEntries = 10

func firstNames(names []string) ([]string, int) {
	first := names[:min(len(names), maxNamedEntries)]
	return first, len(names) - len(first)
}

// handleSupportBundle downloads the diagnostics `niac support-bundle` collects,
// from inside the daemon and with the end of its own log. Everything in it is
// redacted, and nothing is sent anywhere.
func (s *Server) handleSupportBundle(w http.ResponseWriter, r *http.Request) {
	if s.cfg.SupportBundle == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	allowSlowResponse(w)
	var root string
	if s.library != nil {
		root = s.library.Root()
	}
	// Collected before the first byte is sent, so a failure is still an error
	// response and not a damaged download.
	var bundle bytes.Buffer
	if err := s.cfg.SupportBundle(root, &bundle); err != nil {
		writeAPIError(w, r, internalFault(err, "The support bundle could not be collected."))
		return
	}
	s.logger.InfoContext(r.Context(), "Support bundle downloaded",
		"event", "support.bundle_downloaded", "user", auth.UserFromContext(r.Context()))
	setDownload(w, "niac-support")
	if _, err := w.Write(bundle.Bytes()); err != nil {
		s.logger.WarnContext(r.Context(), "Support bundle download ended early", "error", err)
	}
}

// handleLibraryBackup downloads the content library as the archive `niac
// backup` writes. Scenarios carry the SNMP and FTP credentials they simulate,
// so the route is a POST: the admin gate exempts safe methods.
func (s *Server) handleLibraryBackup(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	if s.cfg.BackupLibrary == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	extendTransfer(w)
	// Written to disk first, so a library that cannot be archived is an error
	// response and not a damaged download. The data directory, not the system
	// temporary one, which is often memory.
	spool, err := os.CreateTemp(s.cfg.DataDir, "library-backup-*")
	if err != nil {
		writeAPIError(w, r, internalFault(err, "The library backup could not be written."))
		return
	}
	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()
	others, err := s.cfg.BackupLibrary(s.library.Root(), spool)
	if err == nil {
		_, err = spool.Seek(0, io.SeekStart)
	}
	if errors.Is(err, ErrNothingToBackUp) {
		writeAPIError(w, r, apierr.Wrap(
			err,
			apierr.Precondition,
			"There is nothing to back up yet.",
			"Add a scenario, a walk or a capture first. If you have some, NIAC's library path points to another directory.",
		))
		return
	}
	if err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.Internal, "The library could not be backed up.",
			"The daemon log names the file that stopped it. A link or other special file must be removed first."))
		return
	}
	s.logger.InfoContext(r.Context(), "Content library backed up",
		"event", "library.backed_up", "user", auth.UserFromContext(r.Context()))
	if names, more := firstNames(others); len(names) > 0 {
		s.logger.WarnContext(r.Context(), "Not backed up, because it is not part of the library",
			"event", "library.not_backed_up", "names", names, "more", more)
	}
	setDownload(w, "niac-library")
	if _, err = io.Copy(w, spool); err != nil {
		s.logger.WarnContext(r.Context(), "Library backup download ended early", "error", err)
	}
}

// handleLibraryRestore replaces the content library with an uploaded backup.
// The whole archive is checked before anything changes, so a refused one leaves
// the library as it was. It is refused while a simulation runs, because the
// restore replaces the walks and captures the simulation answers from.
func (s *Server) handleLibraryRestore(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	if s.daemon == nil || s.cfg.RestoreLibrary == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	if status := s.daemon.GetStatus(); status.Running ||
		slices.ContainsFunc(status.Sessions, func(session SimulationStatus) bool { return session.Running }) {
		writeAPIError(w, r, apierr.New(apierr.Conflict, "A simulation is running.",
			"Stop every simulation, then restore the library."))
		return
	}
	extendTransfer(w)
	// A restore changes nothing until supportbundle.Read has returned, and that
	// reads the body to its end or fails, whatever follows the archive.
	archive := &recheckedBody{Reader: r.Body, admitted: func() bool {
		_, admitted := route.Recheck(w, r)
		return admitted
	}}
	skipped, err := s.cfg.RestoreLibrary(archive, s.library.Root())
	if err != nil {
		if archive.refused {
			return
		}
		writeAPIError(w, r, restoreRefusal(err))
		return
	}
	s.logger.InfoContext(r.Context(), "Content library restored",
		"event", "library.restored", "user", auth.UserFromContext(r.Context()))
	names, more := firstNames(skipped)
	if len(names) > 0 {
		s.logger.WarnContext(r.Context(), "The backup also holds files that are not part of a library; not restored",
			"event", "library.not_restored", "names", names, "more", more)
	}
	resolver().WriteJSON(w, r, http.StatusOK,
		LibraryRestoreResponse{Status: "restored", Skipped: names, SkippedMore: more})
}

// restoreRefusal tells an archive another file would fix from a library the
// daemon could not write.
func restoreRefusal(err error) *apierr.Error {
	if errors.Is(err, supportbundle.ErrArchive) || errors.Is(err, io.ErrUnexpectedEOF) {
		return apierr.Wrap(err, apierr.InvalidInput, "That file is not a NIAC library backup; nothing was changed.",
			"Choose a .tar.gz file downloaded with Back up library, or written by `niac backup`.").WithField("file")
	}
	return internalFault(err, "The library could not be restored; it is as it was.")
}

// extendTransfer gives this request archiveTransferTimeout. The errors are
// ignored on purpose, as in allowSlowResponse.
func extendTransfer(w http.ResponseWriter) {
	deadline := time.Now().Add(archiveTransferTimeout)
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
}

func setDownload(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+name+"-"+time.Now().UTC().Format(downloadStamp)+`.tar.gz"`)
	w.Header().Set("Cache-Control", "no-store")
}

// errCallerRefused ends an upload whose caller is no longer admitted.
var errCallerRefused = errors.New("the caller is no longer admitted")

// recheckedBody checks the caller again where the body ends, so a reader that
// needs the end before it changes anything changes nothing once they are
// refused. admitted writes the refusal.
type recheckedBody struct {
	io.Reader

	admitted func() bool
	refused  bool
}

func (b *recheckedBody) Read(p []byte) (int, error) {
	if b.refused {
		return 0, errCallerRefused
	}
	n, err := b.Reader.Read(p)
	if errors.Is(err, io.EOF) && !b.admitted() {
		b.refused = true
		return n, errCallerRefused
	}
	return n, err
}
