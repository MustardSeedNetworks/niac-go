package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/content"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// LibraryInstallRequest is the body for POST /api/v1/library/install: a
// gzip-tar content bundle (same format as `niac content install --bundle`
// and the embedded/deb starter bundles), base64-encoded so it travels as a
// normal JSON body — mirrors PcapUploadRequest's shape for consistency
// across the API's binary-upload surfaces.
type LibraryInstallRequest struct {
	Filename string `json:"filename"`
	Data     string `json:"data"` // Base64 encoded gzip-tar bundle
	// Force and DryRun carry `niac content install --force` / `--dry-run`
	// through to the daemon, which is where the install happens once a
	// daemon owns the library. Both are absent from the UI's request, and
	// their zero values are what it has always got.
	Force  bool `json:"force,omitempty"`
	DryRun bool `json:"dryRun,omitempty"`
}

// PackInstallFunc writes a content bundle into a library root.
//
// The API server does not extract bundles itself: library content has one
// writer, internal/daemon.InstallPack, and the daemon supplies it here when
// it builds the server (internal/daemon.Daemon.InstallPack). Nil means no
// daemon is backing this server, and POST /api/v1/library/install reports
// itself unavailable rather than writing behind whoever owns the tree.
type PackInstallFunc func(bundle io.Reader, root string, opts content.ExtractOptions) (content.Manifest, error)

// LibraryInstallResponse reports what the bundle installed, projected from
// content.Manifest. PerKind keys are library.Kind values ("networks",
// "walks", "pcaps").
type LibraryInstallResponse struct {
	Success     bool                 `json:"success"`
	Files       int                  `json:"files"`
	Directories int                  `json:"directories"`
	Bytes       int64                `json:"bytes"`
	PerKind     map[library.Kind]int `json:"perKind"`
	// Preserved counts files the bundle ships that were left alone because
	// they had been written or edited locally. The CLI prints it; the UI
	// ignores it.
	Preserved int    `json:"preserved,omitempty"`
	Message   string `json:"message"`
}

// handleLibraryInstall handles POST /api/v1/library/install: the UI-upload
// counterpart to `niac content install --bundle` (internal/content/extract.go
// header). This replaces library content wholesale, so it is registered as
// admin-class (admin scope + CSRF + write rate limit) alongside
// /api/v1/config/import — the other whole-store replace endpoint.
func (s *Server) handleLibraryInstall(w http.ResponseWriter, r *http.Request) {
	// Method gating (POST-only) is enforced declaratively by the route registry.
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	if s.cfg.InstallPack == nil {
		// Nothing owns the library's writes, so nobody may write to it.
		writeAPIError(w, r, apierr.New(
			apierr.Precondition,
			"Content bundles can only be installed through the daemon, and no daemon is backing this server.",
			"Start NIAC with `niac daemon`, or install on the host, as administrator, with `niac content install --bundle <file>`.",
		))
		return
	}

	var req LibraryInstallRequest
	if !decodeRechecked(w, r, &req, MaxLibraryInstallBodySize) {
		return
	}
	if req.Data == "" {
		writeAPIError(
			w,
			r,
			apierr.Invalid("data", "The request carries no bundle.", "Choose a .tar.gz content bundle to upload."),
		)
		return
	}

	bundle, decodeErr := base64.StdEncoding.DecodeString(req.Data)
	if decodeErr != nil {
		writeAPIError(w, r, apierr.Wrap(
			decodeErr,
			apierr.InvalidInput,
			"The bundle data is not valid base64.",
			"Upload the file again; a client sending the API directly must base64-encode the .tar.gz.",
		).WithField("data"))
		return
	}

	manifest, extractErr := s.cfg.InstallPack(bytes.NewReader(bundle), s.library.Root(), content.ExtractOptions{
		Force:  req.Force,
		DryRun: req.DryRun,
	})
	if extractErr != nil {
		writeAPIError(w, r, installRefusal(fmt.Errorf("install %q: %w", req.Filename, extractErr)))
		return
	}

	resolver().WriteJSON(w, r, http.StatusOK, LibraryInstallResponse{
		Success:     true,
		Files:       manifest.Files,
		Directories: manifest.Directories,
		Bytes:       manifest.Bytes,
		PerKind:     manifest.PerKind,
		Preserved:   manifest.Preserved,
		Message:     "Content bundle installed",
	})
}

// installRefusal tells a bundle the operator can fix (not a gzip tarball, an
// entry outside the library layout, too large) from a library the daemon
// cannot write (full disk, permissions), which no other bundle would fix.
func installRefusal(err error) *apierr.Error {
	for _, bundleFault := range []error{
		content.ErrUnknownKind, content.ErrPathEscape, content.ErrUnsafeFileMode, content.ErrUnsupportedType,
		content.ErrEntryTooLarge, content.ErrBundleTooLarge,
		gzip.ErrHeader, gzip.ErrChecksum, tar.ErrHeader, io.ErrUnexpectedEOF,
	} {
		if errors.Is(err, bundleFault) {
			return apierr.Wrap(err, apierr.InvalidInput, "The content bundle was refused; nothing was installed.",
				"Use a bundle NIAC published: a .tar.gz whose top-level directories are networks, walks or pcaps.").
				WithField("data").WithDetails(apierr.Detail{Reason: bundleFinding(err)})
		}
	}
	return hostFailure(err, "The content bundle could not be written into the library.")
}

// bundleFinding is what is wrong with a refused bundle, in the operator's terms
// when the archive layer's own words would not be.
func bundleFinding(err error) string {
	switch {
	case errors.Is(err, gzip.ErrHeader), errors.Is(err, gzip.ErrChecksum):
		return "the file is not a gzip-compressed tar archive"
	case errors.Is(err, tar.ErrHeader), errors.Is(err, io.ErrUnexpectedEOF):
		return "the archive is damaged or truncated"
	}
	return errors.Unwrap(err).Error()
}
