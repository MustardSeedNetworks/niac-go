// SPDX-License-Identifier: BUSL-1.1

package api

// Trust this certificate: the browser downloads the certificate NIAC
// generated for this host and the browser's own operating system installs it,
// with the person approving there. The daemon needs no privilege and the
// browser may be on another machine. The route is public, like /__version:
// the certificate is what every TLS handshake already sends, and the warning
// it clears is shown before anyone signs in.

import (
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/httpserver"
	"github.com/MustardSeedNetworks/foundation/pkg/truststore"
)

// certificateProduct names the macOS profile and its identifiers.
const certificateProduct = "NIAC"

// handleCertificateDownload serves the active certificate as a macOS
// configuration profile (?format=macos) or a .crt (?format=crt). It refuses
// a certificate NIAC did not generate: an operator's CA-issued certificate is
// trusted through its CA, and making its leaf a root would trust the wrong
// thing.
func (s *Server) handleCertificateDownload(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "macos" && format != "crt" {
		writeAPIError(w, r, apierr.New(apierr.InvalidInput, "Choose which download you want.",
			"Ask for format=macos (a profile for macOS) or format=crt (a certificate for Windows and Linux).").
			WithField("format"))
		return
	}
	path := s.activeCertPath()
	cert, err := truststore.ValidateCertFile(path)
	if err != nil {
		writeAPIError(w, r, internalFault(err, "NIAC could not read the certificate it serves."))
		return
	}
	if err = httpserver.CheckTrustAnchor(cert, ServerCertOptions()); err != nil {
		writeAPIError(w, r, apierr.Wrap(
			err,
			apierr.Precondition,
			"This NIAC serves a certificate it did not generate, so there is nothing for this download to trust.",
			"Trust the authority that issued that certificate instead; your browser already does if it is a public one.",
		))
		return
	}
	body, contentType, name := truststore.PEM(cert), truststore.CertificateContentType, "niac.crt"
	if format == "macos" {
		body, contentType, name = truststore.MobileConfig(cert, certificateProduct),
			truststore.MobileConfigContentType, "niac.mobileconfig"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
