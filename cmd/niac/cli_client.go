package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/instance"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
)

// newCLIClient builds the API client the read-only commands share.
//
// The local credential is sent only to the daemon that published it: the
// connection is pinned to the certificate fingerprint published beside it,
// whatever --cacert says, so it holds for the self-signed pair and an
// operator's certificate alike. Any other token is verified the usual way:
// --cacert names the certificate outright; otherwise, for a daemon on this host
// only, the places a local daemon keeps it are searched. Verification is never
// skipped.
func newCLIClient(apiURL, caCert string) (*cliclient.Client, error) {
	apiURL = daemonURL(apiURL)
	auth := resolveCLIAuth(apiURL)
	cfg := cliclient.Config{BaseURL: apiURL, Token: auth.token}
	if auth.dir != "" {
		cfg.Reload = func() string { return reloadLocalCredential(auth.dir) }
	}
	switch {
	case auth.pin != "":
		cfg.Pin = auth.pin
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
// --api value, else what daemonURL finds), or why there is none. A
// certificate found on this host vouches only for a daemon on this host:
// pinning it for a remote address would trust whatever this host happens to
// hold. Without a pin the system trust store decides, and the note is quoted
// if it then refuses the daemon.
func localTrustAnchor(apiURL string) (daemonCert, string) {
	if !isLocalURL(daemonURL(apiURL)) {
		return daemonCert{}, "the daemon is not on this host, so no local certificate was pinned " +
			"and the system trust store was used"
	}
	cert, err := findDaemonCert()
	if err != nil {
		return daemonCert{}, err.Error() + ", so the system trust store was used"
	}

	return cert, ""
}

// cliAuth is the bearer the CLI sends. For the local credential it also
// carries the pin published with it and the directory both came from.
type cliAuth struct {
	token, pin, dir string
}

// resolveCLIAuth is NIAC_API_TOKEN, or else the local credential when the
// daemon address is on this host. Only the local credential is re-read when
// refused.
func resolveCLIAuth(apiURL string) cliAuth {
	if token := os.Getenv("NIAC_API_TOKEN"); token != "" {
		return cliAuth{token: token}
	}
	if !isLocalURL(daemonURL(apiURL)) {
		return cliAuth{}
	}
	cred, dir, found := findLocalCredential()
	if !found {
		return cliAuth{}
	}
	return cliAuth{token: cred.Token, pin: cred.TLSFingerprint, dir: dir}
}

// daemonURL is the address of the daemon to talk to: the --api value, else
// NIAC_API_URL, else where the daemon on this host published that it listens,
// which may be one address only, else the default.
func daemonURL(apiURL string) string {
	if set := cmp.Or(apiURL, os.Getenv("NIAC_API_URL")); set != "" {
		return set
	}
	if _, holder, found := localDaemon(); found {
		return urlOf(holder)
	}
	return cliclient.DefaultBaseURL
}

func urlOf(holder instance.Info) string {
	return (&url.URL{Scheme: "https", Host: holder.Dial()}).String()
}

// localDaemon is the running daemon on this host that this user can see, with
// its data directory.
func localDaemon() (string, instance.Info, bool) {
	for _, dir := range localCredentialDirs() {
		if checkNoPipe(dir) != nil {
			continue
		}
		if holder, running, err := instance.Probe(dir); err == nil && running && holder.Port != 0 {
			return dir, holder, true
		}
	}
	return "", instance.Info{}, false
}

// isLocalURL reports whether a daemon address is on this host: loopback, or
// where the running daemon published that it listens. The local credential is an
// admin bearer for the daemon that published it; it is never sent to an address
// off this machine.
func isLocalURL(raw string) bool {
	if isLoopbackURL(raw) {
		return true
	}
	u, err := url.Parse(raw)
	_, holder, found := localDaemon()
	return err == nil && found && u.Host == holder.Dial()
}

// isLoopbackURL reports whether a daemon address is this host's loopback.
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
// its command line (api.CLITokenPath), with the directory it came from, from
// the places a daemon keeps its data:
// this user's data directory, the packaged Linux service's (which is
// /var/lib/niac/.niac unless /var/lib/niac/library exists, see
// libraryroot.Default), the macOS package's and the Windows service's. A file
// this user cannot read is skipped: the request then fails with a hint to run
// as the daemon's account or set NIAC_API_TOKEN.
func findLocalCredential() (api.CLICredential, string, bool) {
	dirs := localCredentialDirs()
	if running, _, ok := localDaemon(); ok {
		// A stopped daemon may have left a credential in an earlier place.
		dirs = append([]string{running}, dirs...)
	}
	for _, dir := range dirs {
		if cred, err := api.ReadCLICredential(dir); err == nil {
			return cred, dir, true
		}
	}
	return api.CLICredential{}, "", false
}

// reloadLocalCredential re-reads the credential from the directory the pin
// came from, so a refreshed bearer is never paired with another daemon's pin.
func reloadLocalCredential(dir string) string {
	cred, err := api.ReadCLICredential(dir)
	if err != nil {
		return ""
	}
	return cred.Token
}

func localCredentialDirs() []string {
	dirs := []string{
		adminDataDir(),
		daemon.DefaultDataDir(),
		packagedDataDir,
		packagedDataDir + "/.niac",
		macOSPackagedDataDir,
	}
	if dir := libraryroot.WindowsServiceDir(); dir != "" {
		dirs = append(dirs, dir)
	}
	return dirs
}

// macOSInstallDir is where the macOS package installs niac; its launchd
// service runs there with HOME set to it, so its data is macOSPackagedDataDir.
const (
	macOSInstallDir      = "/usr/local/niac"
	macOSPackagedDataDir = macOSInstallDir + "/.niac"
)

// packagedDataDir is where the packaged Linux service keeps its state.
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

// daemonCert is the local daemon's certificate, read once from path. Callers
// use pem, never path again: the bytes are what was vetted, and the file at
// path could be different by the time it was reopened.
type daemonCert struct {
	path string
	pem  []byte
}

// findDaemonCert is the one place the local daemon's certificate is looked
// for: the CLI client pins what it returns and install-ca installs it. The
// location comes from api.CertLocator, the rule the daemon resolves its own
// certificate directory with, so the two cannot name different files, and it
// never includes the working directory.
func findDaemonCert() (daemonCert, error) {
	return daemonCertSearch(api.CertLocator(""))
}

// daemonCertSearch returns the certificate locator finds, as the bytes it
// judged.
//
// The search fails closed. A location that exists but is refused ends it with
// an error naming that location, rather than falling through to a less
// authoritative one, which is exactly where a planted certificate would sit.
// The Locator moves past a candidate it cannot stat, so a candidate tried
// before the one it chose must be absent outright.
func daemonCertSearch(locator httpserver.Locator) (daemonCert, error) {
	loc, err := locator.Find()
	if notFound, ok := errors.AsType[*httpserver.NotFoundError](err); ok {
		return daemonCert{}, daemonCertNotFoundError{notFound}
	}
	for _, earlier := range loc.Tried {
		if earlier == loc.CertPath {
			break
		}
		if _, statErr := os.Lstat(earlier); !errors.Is(statErr, fs.ErrNotExist) {
			return daemonCert{}, refusedAt(earlier,
				cmp.Or(statErr, errors.New("it exists but is not a certificate file")))
		}
	}
	if untrusted, ok := errors.AsType[*httpserver.UntrustedError](err); ok {
		err = untrusted.Err
	}
	if err != nil {
		return daemonCert{}, refusedAt(loc.CertPath, err)
	}

	return daemonCert{path: loc.CertPath, pem: loc.Cert}, nil
}

// daemonCertNotFoundError is errNoDaemonCert naming where the search looked. It
// is also the Locator's *httpserver.NotFoundError, which install-ca reports as
// "not generated yet" and its --wait polls for.
type daemonCertNotFoundError struct{ *httpserver.NotFoundError }

func (e daemonCertNotFoundError) Error() string {
	return fmt.Sprintf("%v in %s", errNoDaemonCert, strings.Join(slices.Compact(slices.Clone(e.Tried)), ", "))
}

func (e daemonCertNotFoundError) Unwrap() []error { return []error{errNoDaemonCert, e.NotFoundError} }

func refusedAt(path string, err error) error {
	return fmt.Errorf("%w %s: %w; the search stopped there rather than "+
		"trust a certificate from a less authoritative location", errDaemonCertRefused, path, err)
}
