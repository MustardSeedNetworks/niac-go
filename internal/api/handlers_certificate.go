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

	"github.com/MustardSeedNetworks/roots/pkg/truststore"
)

// certificateProduct names the macOS profile and its identifiers.
const certificateProduct = "NIAC"

// handleCertificateDownload serves the active certificate as a macOS
// configuration profile (?format=macos) or a .crt (?format=crt). It refuses
// a certificate NIAC did not generate: an operator's CA-issued certificate is
// trusted through its CA, and making its leaf a root would trust the wrong
// thing.
func (s *Server) handleCertificateDownload(w http.ResponseWriter, r *http.Request) {
	truststore.DownloadHandler(truststore.DownloadRoute{
		Product:    certificateProduct,
		CertPath:   s.activeCertPath,
		Options:    ServerCertOptions(),
		WriteError: writeAPIError,
		LogHint: "Retry once. If it fails again, report the request ID shown with this error; " +
			"the daemon log (niac.error.log) records the cause under it.",
	}).ServeHTTP(w, r)
}
