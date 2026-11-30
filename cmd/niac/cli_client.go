package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
)

// newCLIClient builds the API client the read-only commands share.
//
// The daemon self-signs its certificate on first start, so a CLI on the same
// host verifies the connection by trusting that certificate rather than
// skipping the check. --cacert names it outright; otherwise, for a daemon on
// this host only, the places a local daemon keeps it are searched. --insecure
// remains for a daemon whose certificate this host cannot see, and has to be
// asked for.
func newCLIClient(apiURL, caCert string, insecure bool) (*cliclient.Client, error) {
	cfg := cliclient.Config{BaseURL: apiURL, Token: cliToken(apiURL), Insecure: insecure}
	switch {
	case insecure:
	case caCert != "":
		pem, err := os.ReadFile(caCert) // #nosec G304 -- the operator's own --cacert path
		if err != nil {
			return nil, fmt.Errorf("read daemon certificate %s: %w "+
				"(check the path and that this user can read it, or run as the daemon's account)", caCert, err)
		}
		cfg.CertPEM, cfg.CertSource = pem, caCert
	default:
		var cert daemonCert
		cert, cfg.TrustNote = localTrustAnchor(apiURL)
		cfg.CertPEM, cfg.CertSource = cert.pem, cert.path
	}

	return cliclient.New(cfg)
}

// localTrustAnchor is the certificate to pin for the daemon at apiURL (the
// --api value, else NIAC_API_URL, else the default), or why there is none. A
// certificate found on this host vouches only for a daemon on this host:
// pinning it for a remote address would trust whatever this host happens to
// hold. Without a pin the system trust store decides, and the note is quoted
// if it then refuses the daemon.
func localTrustAnchor(apiURL string) (daemonCert, string) {
	if !isLoopbackURL(cmp.Or(apiURL, os.Getenv("NIAC_API_URL"), cliclient.DefaultBaseURL)) {
		return daemonCert{}, "the daemon is not on this host, so no local certificate was pinned " +
			"and the system trust store was used"
	}
	cert, err := findDaemonCert()
	if err != nil {
		return daemonCert{}, err.Error() + ", so the system trust store was used"
	}

	return cert, ""
}

// cliToken is NIAC_API_TOKEN, or else the local credential when the daemon
// address is on this host.
func cliToken(apiURL string) string {
	if token := os.Getenv("NIAC_API_TOKEN"); token != "" {
		return token
	}
	if isLoopbackURL(cmp.Or(apiURL, os.Getenv("NIAC_API_URL"), cliclient.DefaultBaseURL)) {
		return findLocalCredential()
	}
	return ""
}

// isLoopbackURL reports whether a daemon address is on this host. The local
// credential is an admin bearer for the daemon that published it; it is never
// sent to an address off this machine.
func isLoopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// findLocalCredential reads the credential a daemon on this host publishes for
// its command line (api.CLITokenPath) from the places a daemon keeps its data:
// this user's data directory, the packaged Linux service's (which is
// /var/lib/niac/.niac unless /var/lib/niac/library exists, see
// library.DefaultRoot), the macOS package's and the Windows service's. A file
// this user cannot read is skipped: the request then fails with a hint to run
// as the daemon's account or set NIAC_API_TOKEN.
func findLocalCredential() string {
	for _, dir := range localCredentialDirs() {
		b, err := os.ReadFile(api.CLITokenPath(dir))
		if err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

func localCredentialDirs() []string {
	dirs := []string{daemon.DefaultDataDir(), packagedDataDir, packagedDataDir + "/.niac", macOSPackagedDataDir}
	if runtime.GOOS == "windows" {
		dirs = append(dirs, windowsDataDir())
	}
	return dirs
}

// macOSPackagedDataDir is the data directory of the macOS package's launchd
// service, which runs with HOME=/usr/local/niac.
const macOSPackagedDataDir = "/usr/local/niac/.niac"

// daemonCertRoots are the directories a local daemon's relative certs/
// directory can resolve against, most authoritative first: the packaged Linux
// service's state directory, the macOS package's install root (the launchd
// job's WorkingDirectory, so its certs/ lands there) and its data directory,
// then this user's own. The current directory is never one of them: anyone
// who can write where the command happens to run could plant a certificate
// there. A daemon started by hand in some directory is trusted with --cacert.
func daemonCertRoots() []string {
	roots := []string{packagedDataDir, macOSInstallDir, macOSPackagedDataDir}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		roots = append(roots, filepath.Join(home, ".niac"))
	}

	return roots
}

// macOSInstallDir is the macOS package's install root and its launchd job's
// working directory.
const macOSInstallDir = "/usr/local/niac"

// packagedDataDir is where the packaged service keeps its state, and therefore
// where it resolves its relative certs/ directory.
const packagedDataDir = "/var/lib/niac"

var (
	// errNoDaemonCert reports that no candidate location holds a certificate.
	errNoDaemonCert = errors.New("no daemon certificate was found")
	// errDaemonCertRefused reports a certificate that exists where a daemon
	// keeps it but cannot be trusted as one: this user cannot read it, or its
	// owner or permissions mean someone other than the daemon could have put
	// it there.
	errDaemonCertRefused = errors.New("refused the daemon certificate")
)

// maxCertBytes bounds what is read as a certificate; a daemon's self-signed
// PEM is well under 4 KiB.
const maxCertBytes = 1 << 20

// daemonCert is the local daemon's certificate, read once from path. Callers
// use pem, never path again: the bytes are what was vetted, and the file at
// path could be different by the time it was reopened.
type daemonCert struct {
	path string
	pem  []byte
}

// findDaemonCert is the one place the local daemon's certificate is looked
// for: the CLI client pins what it returns and install-ca installs it.
//
// Candidates are tried most authoritative first, and the first one that exists
// decides. One that exists but is refused ends the search with an error naming
// it rather than falling through to a less authoritative location, which is
// exactly where a planted certificate would sit. The daemon writes certs/
// private to its own account, so on a packaged install an ordinary user can
// see the certificate exists and still not read it; that is a refusal too.
//
// A certificate is accepted only from a location its trusted owners control,
// see certTrust, and is read through the same open that was judged.
func findDaemonCert() (daemonCert, error) {
	return daemonCertSearch(defaultCertDir(), daemonCertRoots(), localCertTrust())
}

func daemonCertSearch(certDir string, roots []string, trust certTrust) (daemonCert, error) {
	certFile, _ := api.DefaultCertPaths(certDir)
	candidates := []string{certFile}
	if !filepath.IsAbs(certFile) {
		candidates = candidates[:0]
		for _, dir := range roots {
			candidates = append(candidates, filepath.Join(dir, certFile))
		}
	}

	for _, path := range candidates {
		pem, err := trust.read(path)
		if err == nil {
			return daemonCert{path: path, pem: pem}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return daemonCert{}, fmt.Errorf("%w %s: %w; the search stopped there rather than "+
				"trust a certificate from a less authoritative location", errDaemonCertRefused, path, err)
		}
	}

	return daemonCert{}, fmt.Errorf("%w in %s", errNoDaemonCert, strings.Join(candidates, ", "))
}
