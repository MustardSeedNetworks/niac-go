package main

import (
	"cmp"
	"errors"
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
// skipping the check. --cacert names it outright; otherwise the usual places
// are searched. --insecure remains for a daemon whose certificate this host
// cannot see, and has to be asked for.
func newCLIClient(apiURL, caCert string, insecure bool) (*cliclient.Client, error) {
	var trustNote string
	if caCert == "" {
		found := findDaemonCert()
		caCert, trustNote = found.path, found.note
	}

	return cliclient.New(cliclient.Config{
		BaseURL:   apiURL,
		Token:     cliToken(apiURL),
		CertPath:  caCert,
		TrustNote: trustNote,
		Insecure:  insecure,
	})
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
// then this user's own. The current directory comes last, see daemonCertSearch.
func daemonCertRoots() []string {
	home, _ := os.UserHomeDir()
	return []string{packagedDataDir, macOSInstallDir, macOSPackagedDataDir, filepath.Join(home, ".niac")}
}

// macOSInstallDir is the macOS package's install root and its launchd job's
// working directory.
const macOSInstallDir = "/usr/local/niac"

// packagedDataDir is where the packaged service keeps its state, and therefore
// where it resolves its relative certs/ directory.
const packagedDataDir = "/var/lib/niac"

// daemonCert is the outcome of looking for the local daemon's certificate.
type daemonCert struct {
	// path is a certificate this user can read; empty when none was found.
	path string
	// note says what the search found when path is empty, for the error an
	// operator gets if the connection then fails verification.
	note string
}

// findDaemonCert looks where a local daemon keeps its certificate. The daemon
// resolves a relative `certs/` directory against its own working directory,
// which for a packaged service is its install or data directory - so a CLI run
// from elsewhere has to check those too.
//
// The daemon writes certs/ private to its own account, so on a packaged
// install an ordinary user can see that the certificate exists and still not
// read it. That is reported, not skipped: the caller is told which file was
// refused, so the failure that follows names it instead of reading like a
// missing certificate.
//
// No path falls back to the system trust store, which is right for a daemon
// behind a certificate a real authority issued, or one `niac install-ca`
// placed there.
func findDaemonCert() daemonCert {
	return daemonCertSearch(defaultCertDir(), daemonCertRoots())
}

func daemonCertSearch(certDir string, roots []string) daemonCert {
	certFile, _ := api.DefaultCertPaths(certDir)
	if filepath.IsAbs(certFile) {
		return probeDaemonCerts([]string{certFile})
	}

	// Order matters: an installed daemon's certificate beats one left in the
	// working directory by an earlier run. A stale certificate with the same
	// subject fails verification in a way that reads like a configuration
	// error, so the current directory is consulted last.
	candidates := make([]string, 0, len(roots)+1)
	for _, dir := range append(roots, ".") {
		candidates = append(candidates, filepath.Join(dir, certFile))
	}

	return probeDaemonCerts(candidates)
}

func probeDaemonCerts(candidates []string) daemonCert {
	var refused []string
	for _, path := range candidates {
		f, err := os.Open(path)
		if err == nil {
			_ = f.Close()

			return daemonCert{path: path}
		}
		if !errors.Is(err, fs.ErrNotExist) {
			refused = append(refused, path)
		}
	}
	if len(refused) > 0 {
		return daemonCert{note: "the daemon's certificate exists but this user cannot read " +
			strings.Join(refused, ", ")}
	}

	return daemonCert{note: "no daemon certificate was found in " + strings.Join(candidates, ", ")}
}
