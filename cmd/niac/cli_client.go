package main

import (
	"cmp"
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
	if caCert == "" {
		caCert = findDaemonCert()
	}

	return cliclient.New(cliclient.Config{
		BaseURL:  apiURL,
		Token:    cliToken(apiURL),
		CertPath: caCert,
		Insecure: insecure,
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

// findDaemonCert looks where a local daemon keeps its certificate. The daemon
// resolves the same relative `certs/` directory against its own working
// directory, which for the packaged service is its data directory - so a CLI
// run from elsewhere has to check the data directory too.
//
// An empty result falls back to the system trust store, which is right for a
// daemon behind a certificate a real authority issued.
func findDaemonCert() string {
	certFile, _ := api.DefaultCertPaths(defaultCertDir())
	if filepath.IsAbs(certFile) {
		return existingFile(certFile)
	}

	// Order matters: an installed daemon's certificate beats one left in the
	// working directory by an earlier run. A stale certificate with the same
	// subject fails verification in a way that reads like a configuration
	// error, so the current directory is consulted last.
	home, _ := os.UserHomeDir()
	for _, dir := range []string{packagedDataDir, filepath.Join(home, ".niac"), "."} {
		if found := existingFile(filepath.Join(dir, certFile)); found != "" {
			return found
		}
	}

	return ""
}

// packagedDataDir is where the packaged service keeps its state, and therefore
// where it resolves its relative certs/ directory.
const packagedDataDir = "/var/lib/niac"

func existingFile(path string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}

	return path
}
