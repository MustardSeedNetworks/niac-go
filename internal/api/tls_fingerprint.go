package api

import (
	"path/filepath"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
)

// CertDirEnv names the environment variable that sets the certificate
// directory when --cert-dir is not given.
const CertDirEnv = "NIAC_CERT_DIR"

// ServerCertOptions is how the daemon generates its self-signed certificate.
// install-ca trusts only exactly that certificate.
func ServerCertOptions() httpserver.CertOptions {
	return httpserver.CertOptions{CommonName: "NIAC Self-Signed", DNSNames: []string{"localhost", "niac.local"}}
}

// ServiceDirNames are the installed service's directory names per OS, for
// the certificate directory and install-ca's trust record.
func ServiceDirNames() httpserver.ServiceDirNames {
	return httpserver.ServiceDirNames{Darwin: "niac", Linux: "niac", Windows: "NiAC"}
}

// ServiceAccount is the account the Linux package creates and runs the daemon
// as (deploy/nfpm/preinstall.sh, deploy/systemd/niac.service).
const ServiceAccount = "niac"

// CertLocator is the one rule for where niac's certificate lives. The daemon
// resolves its certificate directory with it and the CLI finds the
// certificate to pin or trust with it, so they cannot name different files.
// dir is --cert-dir; empty defers to NIAC_CERT_DIR, then the installed
// service's directory. The Windows service starts in System32, so on Windows
// a first run generates its pair in the service directory rather than the
// working directory. The packaged Linux service owns its directory as its own
// account, which Find accepts there beside root and this user.
func CertLocator(dir string) httpserver.Locator {
	installed := httpserver.ServiceCertDirs(ServiceDirNames())
	locator := httpserver.Locator{Dir: dir, EnvVar: CertDirEnv, Candidates: installed, ServiceAccount: ServiceAccount}
	if runtime.GOOS == "windows" && len(installed) > 0 {
		locator.FirstRun = installed[0]
	}
	return locator
}

// DefaultCertPaths returns the self-signed cert+key paths httpserver.Listen
// uses inside certDir.
func DefaultCertPaths(certDir string) (string, string) {
	return filepath.Join(certDir, httpserver.DefaultCertFileName),
		filepath.Join(certDir, httpserver.DefaultKeyFileName)
}

// activeCertPath returns the certificate file the listener serves. It mirrors
// httpserver.Listen's own choice — the operator's pair only when both halves
// are set — so /__version fingerprints the certificate that is actually served.
func (s *Server) activeCertPath() string {
	if s.cfg.CertFile != "" && s.cfg.KeyFile != "" {
		return s.cfg.CertFile
	}
	cert, _ := DefaultCertPaths(s.cfg.CertDir)
	return cert
}

// servedFingerprint is the fingerprint of the certificate being served. The
// listener's is authoritative, because it reloads a replaced pair without a
// restart; before it binds, it is the file the listener would serve.
func (s *Server) servedFingerprint() (string, error) {
	if ln := s.listener.Load(); ln != nil {
		return ln.Fingerprint(), nil
	}
	return httpserver.FingerprintFile(s.activeCertPath())
}

// tlsFingerprintForResponse is the served certificate's fingerprint, or empty
// when it is missing or unreadable, so /__version keeps one shape and an empty
// value tells the operator to investigate.
func (s *Server) tlsFingerprintForResponse() string {
	fp, err := s.servedFingerprint()
	if err != nil {
		return ""
	}
	return fp
}
