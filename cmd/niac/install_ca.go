package main

// install_ca.go wires the `niac install-ca` cobra subcommand. The trust-store
// mutation is roots' pkg/truststore; niac keeps the part roots
// does not yet provide: finding the certificate under niac's own trust rules
// (findDaemonCert) and handing the store exactly the bytes those rules read.
//
// Usage:
//
//	sudo niac install-ca                  # install the local daemon's certificate
//	sudo niac install-ca --uninstall      # remove it
//	     niac install-ca --print-fingerprint
//
// Without --cert the certificate is the one findDaemonCert locates, the same
// one the CLI client pins and the daemon serves, whatever directory the
// command runs from.

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/truststore"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/pathconfine"
)

const (
	// installCACommandName is the cobra subcommand name. Used for both
	// command registration and operator-facing hint messages so they stay
	// in sync.
	installCACommandName = "install-ca"

	// installCATimeoutSeconds is the timeout for individual platform
	// utility invocations (`security`, `update-ca-certificates`, etc.).
	installCATimeoutSeconds = 30

	// trustStoreName names niac's anchor in the Linux trust store.
	trustStoreName = "niac"
)

// trustStoreOps is the part of install-ca that changes the host. Tests pass
// their own: the real one modifies the machine's root store.
type trustStoreOps struct {
	install   func(ctx context.Context, name, certPath string) (truststore.Result, error)
	uninstall func(ctx context.Context, name, certPath string) (truststore.Result, error)
	// removeUnrecorded untrusts every niac certificate an install-ca from
	// before records existed may have trusted, except keep.
	removeUnrecorded func(ctx context.Context, w io.Writer, product, commonName string, keep *x509.Certificate) (int, error)
	// recordDir is where install-ca records what it trusted.
	recordDir string
}

func hostTrustStore() trustStoreOps {
	return trustStoreOps{
		install: truststore.Install, uninstall: truststore.Uninstall,
		removeUnrecorded: truststore.RemoveUnrecorded,
		recordDir:        truststore.RecordDir(api.ServiceDirNames()),
	}
}

// installCACert is the certificate install-ca acts on, read once. Without
// --cert it is the local daemon's, found by the same search the CLI client
// pins (findDaemonCert); nothing found, or a certificate refused where it was
// found, is an error. It never falls back to a path relative to the current
// directory: under sudo that would install whatever certificate sits where the
// command was run.
func installCACert(certFlag string) (daemonCert, error) {
	if certFlag == "" {
		cert, err := findDaemonCert()
		if err != nil {
			return daemonCert{}, locateFailure(err)
		}
		cert.private = true

		return cert, nil
	}
	abs, err := resolveCertPath(certFlag)
	if err != nil {
		return daemonCert{}, err
	}
	file, err := pathconfine.Open(abs)
	if err != nil {
		return daemonCert{}, fmt.Errorf("open %s: %w", abs, err)
	}
	defer file.Close()
	pem, err := io.ReadAll(io.LimitReader(file, maxCertBytes+1))
	if err != nil {
		return daemonCert{}, fmt.Errorf("read %s: %w", abs, err)
	}
	if len(pem) > maxCertBytes {
		return daemonCert{}, fmt.Errorf("%s is larger than a certificate", abs)
	}

	return daemonCert{path: abs, pem: pem}, nil
}

// locateFailure turns a failed search into what happened, why and the next
// step.
func locateFailure(err error) error {
	if errors.Is(err, errNoDaemonCert) {
		return &truststore.Error{
			What: err.Error(),
			Why:  "the niac service has not generated a certificate there (the working directory is never searched)",
			Next: "start the niac service once so it generates its certificate, or pass --cert with the path to " +
				"its server.crt (sudo drops environment variables, so a NIAC_CERT_DIR exported in your shell is not seen)",
			Err: err,
		}
	}
	return &truststore.Error{
		What: err.Error(),
		Why: "install-ca makes this file a trusted root, so it must sit where only root or the niac service " +
			"could have written it",
		Next: "run as root (sudo niac install-ca), fix the ownership or permissions named above, " +
			"or inspect the file yourself and pass it with --cert",
		Err: err,
	}
}

// stageCert writes the certificate's bytes to a file in a new private
// directory. The platform trust-store tools take a path, and handing them this
// copy means they install the bytes that were checked, not whatever the
// original path holds by the time they read it. The returned function removes
// the copy.
func stageCert(pem []byte) (string, func(), error) {
	dir, err := os.MkdirTemp("", "niac-install-ca-")
	if err != nil {
		return "", nil, fmt.Errorf("stage certificate: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "server.crt")
	if err = os.WriteFile(path, pem, 0o600); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("stage certificate: %w", err)
	}

	return path, cleanup, nil
}

// installCAFlags holds the parsed command-line flags for install-ca.
type installCAFlags struct {
	certPath         string
	uninstall        bool
	printFingerprint bool
	wait             time.Duration
}

func addInstallCACommand(root *cobra.Command) {
	root.AddCommand(newInstallCACommand(hostTrustStore()))
}

func newInstallCACommand(store trustStoreOps) *cobra.Command {
	installCACmd := &cobra.Command{
		Use:   installCACommandName,
		Short: "Install NIAC's self-signed root certificate into the OS trust store",
		Long: `Install NIAC's self-signed root certificate into the operating
system's trust store so browsers stop showing the "not secure" warning when
visiting the NIAC UI over HTTPS.

For a browser, the web UI is simpler: Settings > Daemon > Trust this
certificate (or the link under the sign-in form) downloads the certificate for
the computer you browse from, with no sudo, and works for a remote browser.
install-ca is for this host's own system store, which curl, Prometheus and
other command-line clients on it read.

The certificate NIAC generates on first launch (certs/server.crt in the
service's directory) is a self-signed root: it is both the leaf served on the
TLS handshake and its own issuer. Its name constraints limit it to its own
host names and the loopback addresses, so trusting it cannot vouch for any
other site; install-ca refuses a CA certificate without them.

Without --cert, install-ca uses the certificate the local service uses, found
the same way the daemon finds it: NIAC_CERT_DIR, else the installed service's
directory (/var/lib/niac/certs on Linux, /usr/local/niac/certs on macOS,
%ProgramData%\NiAC\certs on Windows). It accepts it only from a directory that
root, this user or the packaged service account owns and nobody else can
write. It never looks in the current directory; name any other certificate
with --cert. If nothing is found, start the niac service once so it generates
its certificate.

It prints what it trusted: the path, subject, SANs, SHA-256 fingerprint and
the trust store.

Supported platforms:
  macOS    System Keychain (requires sudo)
  Linux    System CA bundle via update-ca-certificates / update-ca-trust
  Windows  LocalMachine\Root (requires elevated shell)

Verification:
  niac install-ca --print-fingerprint
  curl -sk https://localhost:8445/__version | jq -r .tlsFingerprint
The two values must match.`,
		Example: `  # Install NIAC's self-signed root into the OS trust store
  sudo niac install-ca

  # Print the cert's SHA-256 fingerprint (no trust-store change)
  niac install-ca --print-fingerprint

  # Remove the previously installed root from the OS trust store
  sudo niac install-ca --uninstall

  # Install a non-default certificate file
  sudo niac install-ca --cert /var/lib/niac/certs/server.crt`,
		RunE: func(cmd *cobra.Command, _ []string) error { return runInstallCA(cmd, store) },
	}
	installCACmd.Flags().String("cert", "",
		"Path to the PEM-encoded certificate to install (default: the local daemon's certificate)")
	installCACmd.Flags().Bool("uninstall", false,
		"Remove NIAC's certificate from the OS trust store")
	installCACmd.Flags().Bool("print-fingerprint", false,
		"Print the SHA-256 fingerprint of the certificate and exit without modifying the trust store")
	installCACmd.Flags().Duration("wait", 0,
		"How long to wait for the service to generate its certificate (for an installer that has just started it)")
	return installCACmd
}

// parseInstallCAFlags extracts the install-ca command flags.
func parseInstallCAFlags(cmd *cobra.Command) (installCAFlags, error) {
	var flags installCAFlags
	var err error
	flags.certPath, err = cmd.Flags().GetString("cert")
	if err != nil {
		return flags, fmt.Errorf("getting cert flag: %w", err)
	}
	flags.uninstall, err = cmd.Flags().GetBool("uninstall")
	if err != nil {
		return flags, fmt.Errorf("getting uninstall flag: %w", err)
	}
	flags.printFingerprint, err = cmd.Flags().GetBool("print-fingerprint")
	if err != nil {
		return flags, fmt.Errorf("getting print-fingerprint flag: %w", err)
	}
	flags.wait, err = cmd.Flags().GetDuration("wait")
	if err != nil {
		return flags, fmt.Errorf("getting wait flag: %w", err)
	}
	return flags, nil
}

// certPollInterval is how often --wait looks for the certificate.
const certPollInterval = 500 * time.Millisecond

// waitForDaemonCert returns once the service has generated its certificate or
// wait has passed; installCACert then reports whatever is still wrong.
func waitForDaemonCert(
	ctx context.Context,
	wait time.Duration,
	find func() (daemonCert, error),
	sleep func(context.Context, time.Duration) error,
) error {
	for remaining := wait; remaining > 0; remaining -= certPollInterval {
		if _, err := find(); !errors.Is(err, errNoDaemonCert) {
			return nil
		}
		if err := sleep(ctx, certPollInterval); err != nil {
			return err
		}
	}
	return nil
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// resolveCertPath returns the absolute path to the cert file, or an error
// with operator-friendly hints if the file does not exist.
func resolveCertPath(p string) (string, error) {
	if p == "" {
		return "", errors.New("--cert must not be empty")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("resolve cert path: %w", err)
	}
	_, statErr := pathconfine.Stat(abs)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return "", fmt.Errorf(
				"certificate not found at %s\n"+
					"Start `niac daemon` once to generate its self-signed certificate, "+
					"then re-run install-ca", abs)
		}
		return "", fmt.Errorf("stat %s: %w", abs, statErr)
	}
	return abs, nil
}

// checkTrustable refuses a certificate that trusting would not help or that
// would trust too much: install-ca makes a root of nothing but exactly the
// certificate the daemon generates for this host (roots'
// CheckTrustAnchor: its name, this host's names, loopback, and the
// name-constrained CA shape), so its key cannot vouch for any other site.
func checkTrustable(path string, cert *x509.Certificate, now time.Time) error {
	if cert.NotAfter.Before(now) {
		return &truststore.Error{
			What: fmt.Sprintf("the certificate at %s expired on %s", path, cert.NotAfter.UTC().Format(time.DateOnly)),
			Why:  "an expired root is refused by every browser, so trusting it would change nothing",
			Next: fmt.Sprintf("delete %s and its key, restart the niac service so it generates a new pair, "+
				"then run install-ca again", path),
		}
	}
	if err := httpserver.CheckTrustAnchor(cert, api.ServerCertOptions()); err != nil {
		return &truststore.Error{
			What: "refusing to trust " + path,
			Why:  err.Error() + "; install-ca trusts only the certificate the niac service generates for this host",
			Next: "restart the niac service so it generates (or replaces) its certificate, then run install-ca again",
			Err:  err,
		}
	}
	return nil
}

// runInstallCA is the cobra RunE callback for install-ca.
func runInstallCA(cmd *cobra.Command, store trustStoreOps) error {
	flags, err := parseInstallCAFlags(cmd)
	if err != nil {
		return err
	}

	if flags.certPath == "" && !flags.uninstall {
		if err = waitForDaemonCert(cmd.Context(), flags.wait, findDaemonCert, sleepContext); err != nil {
			return err
		}
	}
	cert, err := installCACert(flags.certPath)
	if err != nil {
		return err
	}
	staged, cleanup, err := stageCert(cert.pem)
	if err != nil {
		return err
	}
	defer cleanup()
	parsed, err := truststore.ValidateCertFile(staged)
	if err != nil {
		return &truststore.Error{
			What: fmt.Sprintf("cannot use %s as a certificate", cert.path),
			Why:  err.Error(),
			Next: "pass --cert with a file that holds exactly one PEM-encoded certificate (the server.crt niac generated)",
			Err:  err,
		}
	}

	out := cmd.OutOrStdout()
	if flags.printFingerprint {
		_, err = fmt.Fprintln(out, truststore.Fingerprint(parsed))
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), installCATimeoutSeconds*time.Second)
	defer cancel()
	trusted := trustedRecord(store.recordDir, cert)
	if flags.uninstall {
		return uninstallCA(ctx, out, store, cert, staged, parsed, trusted)
	}

	if err = checkTrustable(cert.path, parsed, time.Now()); err != nil {
		return err
	}
	// A root trusted before the daemon replaced its pair is still in the
	// store; remove it first, or it stays trusted after the new one goes in.
	// Failing to is reported, never fatal: the old root must not stand in the
	// way of trusting the certificate the service serves now.
	if err = trusted.untrustPrevious(ctx, out, store, parsed); err != nil {
		writeOutf(out, "Warning: %v\nThe current certificate is trusted anyway. %s\n\n",
			err, removeOldRootByHand())
	}
	// Recorded before it is trusted, so no root is ever trusted without a
	// record that lets uninstall find it.
	if err = trusted.record.Write(cert.pem); err != nil {
		return storeFailure("recording the certificate to trust failed", err)
	}
	res, err := store.install(ctx, trustStoreName, staged)
	if err != nil {
		return storeFailure("trusting the certificate failed", err)
	}
	writeOutf(out, "Trusted %s\n", cert.path)
	describeCert(out, parsed, res)
	writeOutf(out, "\nVerify the running service serves this certificate (the fingerprints must match):\n")
	writeOutf(out, "  curl -sk https://localhost:%d/__version | jq -r .tlsFingerprint\n", daemonTLSPort)
	return nil
}

// trustRecord is install-ca's record of the certificate it trusted, kept by
// roots in a directory only root can write (never beside the
// service-writable certificate). Uninstall removes what was trusted, not only
// what is served now: the daemon replaces its pair on expiry, or to replace a
// CA from before name constraints, and the old root would otherwise stay
// trusted. Only the service's own certificate is recorded; one named with
// --cert has no record.
type trustRecord struct{ record truststore.Record }

func trustedRecord(dir string, cert daemonCert) trustRecord {
	if !cert.private {
		return trustRecord{}
	}
	return trustRecord{record: truststore.Record{Dir: dir}}
}

// reportRefused says so when the record is not niac's certificate (shape and
// subject of the one niac generates). Nothing is ever removed on a record's
// say-so: the sweep removes niac roots by what the trust store holds.
func (r trustRecord) reportRefused(out io.Writer) {
	_, _, _, err := r.record.Read(func(cert *x509.Certificate) error {
		// The shape, not this host's names: a certificate generated under an
		// earlier hostname is still niac's own.
		return httpserver.CheckSelfSignedShape(cert, api.ServerCertOptions().CommonName)
	})
	if err != nil {
		writeOutf(out, "Ignoring the trust record in %s: %v\n", r.record.Dir, err)
	}
}

// untrustPrevious removes every niac root the trust store holds except keep:
// the recorded one, and any an install-ca from before records trusted (one
// from before name constraints, too). The store is listed rather than the
// record trusted, so a root already gone is not an error and an unrecorded
// one is not missed. Only the service's own certificate has this history; one
// named with --cert has none.
func (r trustRecord) untrustPrevious(
	ctx context.Context,
	out io.Writer,
	store trustStoreOps,
	keep *x509.Certificate,
) error {
	if r.record.Dir == "" {
		return nil
	}
	r.reportRefused(out)
	if _, err := store.removeUnrecorded(
		ctx,
		out,
		trustStoreName,
		api.ServerCertOptions().CommonName,
		keep,
	); err != nil {
		return fmt.Errorf("a previously trusted niac certificate could not be removed: %w", err)
	}
	return nil
}

// removeOldRootByHand is the one next step for an old niac root the sweep
// could not remove: where to delete it by hand. Never by common name from the
// command line, which would take the current certificate with it.
func removeOldRootByHand() string {
	switch runtime.GOOS {
	case "darwin":
		return "To remove the old one, open Keychain Access, choose the System keychain, and delete the older " +
			"\"" + api.ServerCertOptions().CommonName + "\" certificate (compare the expiry dates)."
	case "windows":
		return "To remove the old one, open certlm.msc, go to Trusted Root Certification Authorities > " +
			"Certificates, and delete the older \"" + api.ServerCertOptions().CommonName + "\" certificate."
	default:
		return "To remove the old one, delete its file from your distribution's trust anchors directory " +
			"(the older niac certificate) and rebuild the bundle (update-ca-certificates or update-ca-trust)."
	}
}

// uninstallCA removes what install-ca trusted. For the service's own
// certificate that is every niac root the trust store holds (the recorded
// one and any an older install-ca trusted without a record); the record is
// deleted only once they are all gone. The certificate served now is not
// removed by name: it may never have been trusted, and the platform tools
// fail on a certificate they do not hold. A certificate named with --cert is
// removed as given.
func uninstallCA(
	ctx context.Context, out io.Writer, store trustStoreOps,
	cert daemonCert, staged string, parsed *x509.Certificate, trusted trustRecord,
) error {
	if trusted.record.Dir == "" {
		res, err := store.uninstall(ctx, trustStoreName, staged)
		if err != nil {
			return storeFailure("removing the certificate from the trust store failed", err)
		}
		writeOutf(out, "Removed %s from the trust store\n", cert.path)
		describeCert(out, parsed, res)
		return nil
	}
	trusted.reportRefused(out)
	removed, err := store.removeUnrecorded(ctx, out, trustStoreName, api.ServerCertOptions().CommonName, nil)
	if err != nil {
		return storeFailure("removing trusted niac certificates failed", err)
	}
	if removed == 0 {
		writeOutf(out, "No niac certificate was trusted; nothing to remove\n")
	}
	if err = trusted.record.Remove(); err != nil {
		return storeFailure("removing the trust record failed", err)
	}
	return nil
}

// installCACommand is install-ca as this platform runs it with privilege.
func installCACommand() string {
	if runtime.GOOS == "windows" {
		return "niac install-ca"
	}
	return "sudo niac install-ca"
}

// storeFailure explains a failed trust-store change and the next step.
func storeFailure(what string, err error) error {
	e := &truststore.Error{What: what, Why: err.Error(), Err: err}
	// The trust store's own error already says why and what to do; repeating
	// it under a second, vaguer Next: line is what the owner saw twice.
	var inner *truststore.Error
	if errors.As(err, &inner) && inner.Next != "" {
		e.Why, e.Next = inner.What+": "+inner.Why, inner.Next
		return e
	}
	switch {
	case errors.Is(err, truststore.ErrUnsupportedPlatform):
		e.Why = "niac has no trust-store support for " + runtime.GOOS
		e.Next = "import the certificate into your system's trust store by hand"
	case runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) ||
		strings.Contains(strings.ToLower(err.Error()), "denied")):
		e.Next = "run `niac install-ca` again from an elevated prompt (Run as administrator)"
	case runtime.GOOS != "windows" && os.Geteuid() > 0:
		e.Next = "run it with sudo: `sudo niac install-ca`"
	default:
		e.Next = "correct what the message above names (the trust store tool's own words), then run " +
			"`" + installCACommand() + "` again"
	}
	return e
}

// describeCert prints what was trusted or removed: subject, SANs,
// fingerprint and the stores touched.
func describeCert(w io.Writer, cert *x509.Certificate, res truststore.Result) {
	subject := cert.Subject.CommonName
	if subject == "" {
		subject = cert.Subject.String()
	}
	writeOutf(w, "  Subject:     %s\n", subject)
	sans := append([]string(nil), cert.DNSNames...)
	for _, ip := range cert.IPAddresses {
		sans = append(sans, ip.String())
	}
	if len(sans) > 0 {
		writeOutf(w, "  SANs:        %s\n", strings.Join(sans, ", "))
	}
	writeOutf(w, "  SHA-256:     %s\n", truststore.Fingerprint(cert))
	for _, s := range res.Stores {
		writeOutf(w, "  Trust store: %s\n", s)
	}
	for _, s := range res.Skipped {
		writeOutf(w, "  Skipped:     %s\n", s)
	}
}

// writeOut sends summary text to the operator's terminal. A failed write there
// leaves nothing useful to do, so it is deliberately not an error.
func writeOutf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
