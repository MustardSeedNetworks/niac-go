package main

// install_ca.go wires the `niac install-ca` cobra subcommand. The actual
// trust-store mutation lives in internal/truststore (lifted from seed at
// the time of writing — keep in sync there).
//
// Usage:
//
//	sudo niac install-ca                  # install the local daemon's certificate
//	sudo niac install-ca --uninstall      # remove it
//	     niac install-ca --print-fingerprint
//
// Without --cert the certificate is the one findDaemonCert locates, the same
// one the CLI client pins, so a freshly started packaged or per-user daemon
// needs no explicit --cert flag.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/pathconfine"
	"github.com/MustardSeedNetworks/niac-go/internal/truststore"
)

const (
	// installCACommandName is the cobra subcommand name. Used for both
	// command registration and operator-facing hint messages so they stay
	// in sync.
	installCACommandName = "install-ca"

	// installCATimeoutSeconds is the timeout for individual platform
	// utility invocations (`security`, `update-ca-certificates`, etc.).
	installCATimeoutSeconds = 30
)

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
			return daemonCert{}, fmt.Errorf("%w; pass --cert <path to the daemon's certs/server.crt>, "+
				"or run as root or the daemon's account so its certificate can be read", err)
		}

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
}

func addInstallCACommand(root *cobra.Command) {
	installCACmd := &cobra.Command{
		Use:   installCACommandName,
		Short: "Install NIAC's self-signed root certificate into the OS trust store",
		Long: `Install NIAC's self-signed root certificate into the operating
system's trust store so browsers stop showing the "not secure" warning when
visiting the NIAC UI over HTTPS.

The cert NIAC generates on first launch (certs/server.crt) is a single-
tier self-signed root: it is both the leaf served on the TLS handshake and
its own issuer. Installing it as a trusted root tells the OS to accept it
for SSL.

Without --cert, install-ca uses the local daemon's certificate from where a
packaged or per-user daemon keeps it, and only from a directory that root,
this user or the packaged service account owns and nobody else can write.
It never looks in the current directory; name any other certificate with
--cert. Run niac daemon at least once before install-ca so the certificate
file exists.

Supported platforms:
  macOS    System Keychain (requires sudo)
  Linux    System CA bundle via update-ca-certificates / update-ca-trust
  Windows  LocalMachine\Root (requires elevated shell)

Verification:
  niac install-ca --print-fingerprint
  curl -k https://localhost:8445/__version | jq -r .tlsFingerprint
The two values must match.`,
		Example: `  # Install NIAC's self-signed root into the OS trust store
  sudo niac install-ca

  # Print the cert's SHA-256 fingerprint (no trust-store change)
  niac install-ca --print-fingerprint

  # Remove the previously installed root from the OS trust store
  sudo niac install-ca --uninstall

  # Install a non-default certificate file
  sudo niac install-ca --cert /etc/niac/certs/server.crt`,
		RunE: runInstallCA,
	}
	installCACmd.Flags().String("cert", "",
		"Path to the PEM-encoded certificate to install (default: the local daemon's certificate)")
	installCACmd.Flags().Bool("uninstall", false,
		"Remove NIAC's certificate from the OS trust store")
	installCACmd.Flags().Bool("print-fingerprint", false,
		"Print the SHA-256 fingerprint of the certificate and exit without modifying the trust store")
	root.AddCommand(installCACmd)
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
	return flags, nil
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

// certFingerprint reads the cert at path and returns its SHA-256 fingerprint
// formatted as 32 uppercase hex pairs separated by colons.
func certFingerprint(path string) (string, error) {
	cert, err := truststore.ValidateCertFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(cert.Raw)
	return formatColonHex(sum[:]), nil
}

// formatColonHex converts a byte slice into the standard browser-style
// fingerprint format (uppercase hex pairs separated by colons).
func formatColonHex(b []byte) string {
	const hex = "0123456789ABCDEF"
	out := make([]byte, 0, len(b)*3-1)
	for i, x := range b {
		if i > 0 {
			out = append(out, ':')
		}
		out = append(out, hex[x>>4], hex[x&0x0f])
	}
	return string(out)
}

// runInstallCA is the cobra RunE callback for install-ca.
func runInstallCA(cmd *cobra.Command, _ []string) error {
	flags, err := parseInstallCAFlags(cmd)
	if err != nil {
		return err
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

	fp, err := certFingerprint(staged)
	if err != nil {
		return fmt.Errorf("%s: %w", cert.path, err)
	}

	if flags.printFingerprint {
		fmt.Fprintln(os.Stdout, fp)
		return nil
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), installCATimeoutSeconds*time.Second)
	defer cancel()

	if flags.uninstall {
		return runUninstallCA(ctx, cert.path, staged, fp)
	}
	return runInstallCAInstall(ctx, cert.path, staged, fp)
}

// runInstallCAInstall installs the staged copy of the certificate read from
// source.
func runInstallCAInstall(ctx context.Context, source, staged, fingerprint string) error {
	fmt.Fprintf(os.Stdout, "Installing %s into the OS trust store...\n", source)
	res, err := truststore.Install(ctx, staged)
	if err != nil {
		printInstallHints(err)
		return err
	}
	fmt.Fprintf(os.Stdout, "[ok] Installed.\n")
	printInstallCAResult(res)
	fmt.Fprintf(os.Stdout, "Certificate SHA-256 fingerprint:\n  %s\n", fingerprint)
	fmt.Fprintf(os.Stdout, "Compare this against the value reported by:\n")
	fmt.Fprintf(os.Stdout, "  curl -k https://localhost:8445/__version | jq -r .tlsFingerprint\n")
	return nil
}

func runUninstallCA(ctx context.Context, source, staged, fingerprint string) error {
	fmt.Fprintf(os.Stdout, "Removing %s from the OS trust store...\n", source)
	res, err := truststore.Uninstall(ctx, staged)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "[ok] Removed.\n")
	printInstallCAResult(res)
	fmt.Fprintf(os.Stdout, "Certificate SHA-256 fingerprint:\n  %s\n", fingerprint)
	return nil
}

func printInstallCAResult(res truststore.Result) {
	for _, s := range res.Stores {
		fmt.Fprintf(os.Stdout, "  modified: %s\n", s)
	}
	for _, s := range res.Skipped {
		fmt.Fprintf(os.Stdout, "  skipped:  %s\n", s)
	}
}

// printInstallHints adds operator-friendly guidance for common failure
// modes (missing sudo, unsupported platform).
func printInstallHints(err error) {
	if errors.Is(err, truststore.ErrUnsupportedPlatform) {
		fmt.Fprintln(os.Stderr,
			"Hint: install-ca supports macOS, Linux, and Windows. "+
				"On other systems you must manually import the certificate "+
				"into your trust store.")
		return
	}
	uid := os.Getuid()
	if uid != 0 && uid != -1 {
		fmt.Fprintln(os.Stderr,
			"Hint: modifying the system trust store usually requires root. "+
				"Try: sudo niac install-ca")
	}
}
