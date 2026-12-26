package main

// install_ca.go wires the `niac install-ca` cobra subcommand onto roots'
// truststore.CLI, which owns the flags, the trust-store change and what is
// printed. niac keeps its policy, and the search the CLI client shares with it
// (findDaemonCert).
//
// Usage:
//
//	sudo niac install-ca                  # install the local daemon's certificate
//	sudo niac install-ca --uninstall      # remove it
//	     niac install-ca --print-fingerprint

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/truststore"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

// installCACommandName is the cobra subcommand name, shared with the hints
// other commands print.
const installCACommandName = "install-ca"

// installCAOptions is what install-ca acts on. Without --cert the certificate
// is the one findDaemonCert returns, the same one the CLI client pins and the
// daemon serves, and install-ca keeps a record of it. A certificate named with
// --cert is the operator's choice: it is read as given and has no record.
func installCAOptions(certFile string) (truststore.CAOptions, error) {
	opts := truststore.CAOptions{
		Product:   "niac",
		StartHint: "the niac service",
		Port:      daemonTLSPort,
		Cert:      api.ServerCertOptions(),
	}
	if certFile == "" {
		opts.Source = serviceCert
		opts.Record = truststore.Record{Dir: truststore.RecordDir(api.ServiceDirNames())}
		return opts, nil
	}
	abs, err := filepath.Abs(certFile)
	if err != nil {
		return opts, fmt.Errorf("resolve --cert: %w", err)
	}
	opts.Locator = httpserver.Locator{CertFile: abs}
	return opts, nil
}

// serviceCert is findDaemonCert for install-ca. A certificate refused where it
// was found gets niac's own next step; one not generated yet is roots' to
// report, and to wait for.
func serviceCert() (string, []byte, error) {
	cert, err := findDaemonCert()
	if errors.Is(err, errDaemonCertRefused) {
		return "", nil, &truststore.Error{
			What: err.Error(),
			Why: "install-ca makes this file a trusted root, so it must sit where only root or the niac service " +
				"could have written it",
			Next: "run " + cliclient.AdminCommand(
				runtime.GOOS,
				"install-ca",
			) + ", fix the ownership or permissions named above, " +
				"or inspect the file yourself and pass it with --cert",
			Err: err,
		}
	}
	return cert.path, cert.pem, err
}

func addInstallCACommand(root *cobra.Command) {
	root.AddCommand(newInstallCACommand(truststore.CLI{Program: "niac", Options: installCAOptions}))
}

func newInstallCACommand(cli truststore.CLI) *cobra.Command {
	var flags truststore.Flags
	installCACmd := &cobra.Command{
		Use:   installCACommandName,
		Short: "Trust NIAC's certificate in the OS trust store",
		Long: `Install the certificate that vouches for NIAC into the operating
system's trust store so browsers stop showing the "not secure" warning when
visiting the NIAC UI over HTTPS.

For a browser, the web UI is simpler: Settings > Daemon > Trust this
certificate (or the link under the sign-in form) downloads the certificate for
the computer you browse from, with no sudo, and works for a remote browser.
install-ca is for this host's own system store, which curl, Prometheus and
other command-line clients on it read.

On first launch NIAC generates two certificates (both in certs/server.crt in
the service's directory): the one it serves, and the authority that signed it.
install-ca trusts the authority. Its name constraints limit it to NIAC's own
host names and the loopback addresses, and its private key was discarded once
it had signed, so trusting it cannot vouch for any other site; install-ca
refuses a CA certificate without those constraints.

To replace both, run install-ca --new-certificate, restart the service, and run
install-ca again, which also ends this host's trust in the old authority. The
service keeps its private key. Every other computer goes on trusting the old
authority until you remove it there, and has to trust the new one.

Without --cert, install-ca uses the certificate the local service uses, found
the same way the daemon finds it: NIAC_CERT_DIR, else the installed service's
directory (/var/lib/niac/certs on Linux, /usr/local/niac/certs on macOS,
%ProgramData%\NiAC\certs on Windows). It accepts it only from a directory that
root, this user or the packaged service account owns and nobody else can
write. It never looks in the current directory; name any other certificate
with --cert. If nothing is found, start the niac service once so it generates
its certificate.

It prints what it trusted: the path, subject, SANs, SHA-256 fingerprint and
the trust store. An older NIAC root still trusted is removed first, and
--uninstall removes every NIAC root the trust store holds, even after the
service has replaced its certificate. --wait gives the service that long to
write its certificate first, for an installer that starts the service and
trusts its certificate in one step.

Supported platforms:
  macOS    System Keychain (requires sudo)
  Linux    System CA bundle via update-ca-certificates / update-ca-trust
  Windows  LocalMachine\Root (requires elevated shell)

Verification:
  niac install-ca --print-fingerprint
  curl -sk https://localhost:8445/__version | jq -r .tlsFingerprint
The two values must match.`,
		Example: `  # Trust NIAC's certificate on this host
  sudo niac install-ca

  # Print the cert's SHA-256 fingerprint (no trust-store change)
  niac install-ca --print-fingerprint

  # Remove the trust again
  sudo niac install-ca --uninstall

  # Start the service and trust its certificate once it is written
  sudo systemctl start niac && sudo niac install-ca --wait 30s

  # Install a non-default certificate file
  sudo niac install-ca --cert /var/lib/niac/certs/server.crt`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cli.Exec(cmd.Context(), cmd.OutOrStdout(), flags)
		},
	}
	fs := flag.NewFlagSet(installCACommandName, flag.ContinueOnError)
	flags.Register(fs)
	installCACmd.Flags().AddGoFlagSet(fs)
	return installCACmd
}
