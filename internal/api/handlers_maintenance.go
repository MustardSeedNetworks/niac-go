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
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// archiveTransferTimeout replaces the server's ordinary read and write
// timeouts for a library archive, which can hold gigabytes of captures.
const archiveTransferTimeout = 30 * time.Minute

// downloadStamp dates a downloaded file's name.
const downloadStamp = "20060102-150405"

// LibraryRestoreResponse answers a finished library restore.
type LibraryRestoreResponse struct {
	Status string `json:"status"`
}

// handleSupportBundle downloads the diagnostics `niac support-bundle` collects,
// from inside the daemon and with the end of its own log. Everything in it is
// redacted, and nothing is sent anywhere.
func (s *Server) handleSupportBundle(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	options := support.BundleOptions{
		SkipUnreadable: true,
		CertDir:        s.cfg.CertDir,
		Token:          s.cfg.Token,
		Interfaces:     support.InterfaceInventory(),
	}
	if s.cfg.RecentLog != nil {
		options.Log = s.cfg.RecentLog()
	}
	if s.library != nil {
		scenarios, err := support.LibraryScenarios(s.library.Root())
		if err != nil {
			writeAPIError(w, r, internalFault(err, "The support bundle could not be collected."))
			return
		}
		options.Configs = scenarios
	}
	// Collected before the first byte is sent, so a failure is still an error
	// response and not a damaged download.
	var bundle bytes.Buffer
	if err := support.WriteBundle(options, &bundle); err != nil {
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
	if err = support.Backup(s.library.Root(), spool); err == nil {
		_, err = spool.Seek(0, io.SeekStart)
	}
	if err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.Internal, "The library could not be backed up.",
			"The daemon log names the file that stopped it. A link or other special file must be removed first."))
		return
	}
	s.logger.InfoContext(r.Context(), "Content library backed up",
		"event", "library.backed_up", "user", auth.UserFromContext(r.Context()))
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
	if err := s.cfg.RestoreLibrary(r.Body, s.library.Root()); err != nil {
		writeAPIError(w, r, restoreRefusal(err))
		return
	}
	s.logger.InfoContext(r.Context(), "Content library restored",
		"event", "library.restored", "user", auth.UserFromContext(r.Context()))
	resolver().WriteJSON(w, r, http.StatusOK, LibraryRestoreResponse{Status: "restored"})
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
