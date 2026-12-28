package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/runas"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

type supportOptions struct {
	libraryRoot string
	logPath     string
	configs     []string
	force       bool
}

func addBackupCommand(root *cobra.Command, _ *serviceOptions) {
	options := new(supportOptions)

	cmd := &cobra.Command{
		Use:   "backup <archive.tar.gz>",
		Short: "Archive the content library",
		Long: `Archive the content library -- networks, walks, captures, drafts and
device profiles -- into a single compressed file.

The archive holds authored content and nothing else. Certificates, the run
history database and the daemon token stay behind: they are the identity of
this host, not authored truth, and a backup carrying them would move a private
key onto whatever machine restores it. Anything else in the library's directory is
left out too, and named.

The archive begins with backup.json, which says which versions of NIAC can
restore it. A device profile that this version cannot use is backed up as it is.

Two backups of an unchanged library are byte-identical, so a diff of the
archives is a diff of the content.

A link or any other non-regular file in the library fails the backup rather
than being left out, and so does a library larger than a restore accepts:
100,000 files, 1 GiB each, 16 GiB in all.

The installed service has a library of its own, which this backs up when it is
run with sudo or, on Windows, from an elevated prompt.

In the web UI: Settings > Daemon > Back up library.`,
		Example: `  # Back the library up
  niac backup niac-library.tar.gz

  # Back up the installed service's library (Linux)
  sudo niac backup niac-library.tar.gz

  # Back up a library somewhere other than the default
  niac backup niac-library.tar.gz --library /var/lib/niac/.niac/library`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return runBackup(args[0], options)
		},
	}
	addLibraryFlag(cmd, options)
	root.AddCommand(cmd)
}

func addRestoreCommand(root *cobra.Command, _ *serviceOptions) {
	options := new(supportOptions)

	cmd := &cobra.Command{
		Use:   "restore <archive.tar.gz>",
		Short: "Restore a content library from a backup",
		Long: `Restore a content library from an archive written by 'niac backup'.

Every entry is checked and staged beside the file it replaces before anything
live changes, and a failed swap puts every original back, so a truncated or
refused archive leaves the existing library's files as they were. An archive
holding a link, a path outside the library, or more than a backup can carry
is refused, and so is a restore over a link in the library. So is a backup that
a later version of NIAC made, and one without a backup.json.

Restoring replaces the library's drafts, networks, pcaps, profiles and walks
directories as a whole, and nothing else beside them. A library that has files
in them is refused unless --force is given. With --force, directories of these
names are replaced in whatever directory --library names, a library or not.

Stop the daemon first: a restore under a running daemon replaces content it
holds open. Settings > Daemon > Restore library in the web UI needs no stop,
only that no simulation is running.`,
		Example: `  # Restore into an empty or missing library
  niac restore niac-library.tar.gz

  # Replace an existing library
  niac restore niac-library.tar.gz --force

  # Replace the installed service's library (Linux)
  sudo systemctl stop niac
  sudo niac restore niac-library.tar.gz --force`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return runRestore(args[0], options)
		},
	}
	addLibraryFlag(cmd, options)
	cmd.Flags().BoolVar(&options.force, "force", false,
		"Replace an existing non-empty library")
	root.AddCommand(cmd)
}

func addSupportBundleCommand(root *cobra.Command, _ *serviceOptions) {
	options := new(supportOptions)

	cmd := &cobra.Command{
		Use:   "support-bundle <bundle.tar.gz>",
		Short: "Collect redacted diagnostics for support",
		Long: `Collect a diagnostics bundle: build metadata, the host's interface
inventory, the library's scenarios and, when named, a tail of the daemon log.

Every credential is removed before anything is written. Scenario files are
stripped over their typed fields -- SNMP communities, SNMPv3 auth and privacy
passwords, FTP passwords -- and the log tail is scrubbed of those same values
plus anything else shaped like a token or a password. Certificates are listed
by name only; no key material is read.

Read the bundle before sending it. It is your content, redacted, not
anonymised: device names, addresses and topology are all still in it.

Settings > Daemon > Download support bundle in the web UI collects the same,
with the end of the daemon's own log.`,
		Example: `  # Bundle the library's scenarios and the host inventory
  niac support-bundle niac-support.tar.gz

  # Include a log captured from the service (Linux)
  journalctl -u niac --no-pager > /tmp/niac.log
  niac support-bundle niac-support.tar.gz --log /tmp/niac.log

  # Include the service's log file (Windows, elevated)
  niac support-bundle niac-support.tar.gz --log C:\ProgramData\NiAC\logs\niac.log

  # Bundle one scenario instead of the whole library
  niac support-bundle niac-support.tar.gz --config office.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return runSupportBundle(args[0], options)
		},
	}
	addLibraryFlag(cmd, options)
	cmd.Flags().StringVar(&options.logPath, "log", "",
		"Daemon log file to include, scrubbed (default: none)")
	cmd.Flags().StringArrayVar(&options.configs, "config", nil,
		"Scenario file to include, repeatable (default: every scenario in the library)")
	root.AddCommand(cmd)
}

func addLibraryFlag(cmd *cobra.Command, options *supportOptions) {
	cmd.Flags().StringVar(&options.libraryRoot, "library", "",
		"Content library directory (default: the installed service's for an administrator, else your own)")
}

func runBackup(target string, options *supportOptions) error {
	output, err := validateCLIPath(target)
	if err != nil {
		return fmt.Errorf("invalid output path: %w", err)
	}
	if existsErr := checkOutputNotExists(output); existsErr != nil {
		return existsErr
	}
	source := commandLibrary(options.libraryRoot)
	dataDir, inside, err := dataDirOf(source)
	if err != nil {
		return err
	}
	if inside {
		if stateErr := checkWholeData(dataDir); stateErr != nil {
			return stateErr
		}
	}
	if _, statErr := os.Stat(source); statErr != nil {
		return fmt.Errorf("library %s: %w", source, statErr)
	}

	file, err := createOperatorFile(output)
	if err != nil {
		return err
	}
	// It takes no hold on the data, which a running simulation has.
	var others []string
	if err = actAsOwner(source); err == nil {
		others, err = support.Backup(source, file)
	}
	if err = file.finish(err); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Library %s backed up to %s\n", source, output)
	if len(others) > 0 {
		fmt.Fprintf(os.Stderr, "Not backed up, because it is not part of the library: %s\n", someNames(others))
	}

	return nil
}

func runRestore(source string, options *supportOptions) error {
	input, err := validateCLIPath(source)
	if err != nil {
		return fmt.Errorf("invalid archive path: %w", err)
	}
	target := commandLibrary(options.libraryRoot)
	dataDir, inside, err := dataDirOf(target)
	if err != nil {
		return err
	}
	if inside {
		err = checkForChange(dataDir)
	}
	if _, held := errors.AsType[*instance.HeldError](err); held {
		return fmt.Errorf("%w: stop the daemon first, or use Settings > Daemon > Restore library in the web UI", err)
	}
	if err != nil {
		return err
	}
	file, err := os.Open(input)
	if err != nil {
		return fmt.Errorf("open %s: %w", input, err)
	}
	defer func() { _ = file.Close() }()
	release, err := takeLibrary(target, dataDir, inside)
	if err != nil {
		return err
	}
	defer release()
	if targetErr := checkRestoreTarget(target, options.force); targetErr != nil {
		return targetErr
	}

	skipped, err := support.Restore(file, target)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Library restored from %s into %s\n", input, target)
	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "Not restored: %s\nThis archive also holds files that don't belong in a library "+
			"and may contain keys. Make a new backup and delete this one.\n", someNames(skipped))
	}
	return nil
}

// someNames lists the first names and counts the rest.
func someNames(names []string) string {
	const shown = 10
	if len(names) <= shown {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:shown], ", "), len(names)-shown)
}

// takeLibrary makes the process the owner of the library at root, and holds
// dataDir until release is called if the library is inside it.
func takeLibrary(root, dataDir string, inside bool) (func(), error) {
	if !inside {
		return func() {}, actAsOwner(root)
	}
	if err := actAsOwner(root, dataDir); err != nil {
		return nil, err
	}

	return holdForChange(dataDir)
}

// dataDirOf returns the data directory path is in, if NIAC runs on it here.
// Anything kept elsewhere has no daemon and no update to wait for. However path
// is spelled, it is found: relative, through links or in another case. One that
// cannot be resolved is an error, because it could be inside.
func dataDirOf(path string) (string, bool, error) {
	resolved, err := resolvePath(path)
	if err != nil {
		return "", false, err
	}
	for _, dataDir := range []string{daemon.DefaultDataDir(), adminDataDir()} {
		// What is below a directory this account cannot reach did not resolve.
		dir, dirErr := resolvePath(dataDir)
		if dirErr == nil && (withinDir(resolved, dir) || hasParent(resolved, dir)) {
			return dataDir, true, nil
		}
	}
	return "", false, nil
}

// resolvePath is path as an absolute one without links. Its last elements need
// not exist yet, but a link that leads nowhere is refused.
func resolvePath(path string) (string, error) {
	existing, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", path, err)
	}
	missing := ""
	for {
		resolved, evalErr := filepath.EvalSymlinks(existing)
		if evalErr == nil {
			return filepath.Join(resolved, missing), nil
		}
		_, linkErr := os.Readlink(existing)
		parent := filepath.Dir(existing)
		if linkErr == nil || !errors.Is(evalErr, fs.ErrNotExist) || parent == existing {
			return "", fmt.Errorf("resolve %s: %w", path, evalErr)
		}
		existing, missing = parent, filepath.Join(filepath.Base(existing), missing)
	}
}

// hasParent reports whether path is dir or below it, going by the directories
// themselves: a file system that ignores case has more than one name for each.
func hasParent(path, dir string) bool {
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for {
		if info, statErr := os.Stat(path); statErr == nil && os.SameFile(info, want) {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

// checkRestoreTarget refuses to overwrite content the operator did not ask to
// lose. A missing or empty library needs no confirmation.
func checkRestoreTarget(target string, force bool) error {
	files, err := support.CountFiles(target)
	if err != nil {
		return err
	}
	if files == 0 || force {
		return nil
	}
	return fmt.Errorf("library %s is not empty; restore replaces its %d files (pass --force)", target, files)
}

// takeScenarios makes the process the owner of the data and returns the scenarios
// for a support bundle: the ones named, or else those of the library.
func takeScenarios(options *supportOptions, dataDir string) ([]string, error) {
	if len(options.configs) > 0 {
		return options.configs, actAsOwner(dataDir)
	}
	library := commandLibrary(options.libraryRoot)
	err := actAsOwner(library, dataDir)
	if errors.Is(err, runas.ErrOwnersDiffer) {
		return nil, fmt.Errorf("the library %s does not belong to the account of the data directory %s "+
			"(name its scenarios with --config instead): %w", library, dataDir, err)
	}
	if err != nil {
		return nil, err
	}

	return support.LibraryScenarios(library)
}

func runSupportBundle(target string, options *supportOptions) error {
	output, err := validateCLIPath(target)
	if err != nil {
		return fmt.Errorf("invalid output path: %w", err)
	}
	if existsErr := checkOutputNotExists(output); existsErr != nil {
		return existsErr
	}

	// What is wrong with the data is what support needs to see, so half-replaced
	// data is bundled all the same, but not without saying so.
	var warnings []string
	// Both depend on the account, which changes below.
	dataDir, certDir := adminDataDir(), api.CertLocator("").Resolve().Dir
	if stateErr := checkWholeData(dataDir); stateErr != nil {
		warnings = append(warnings, fmt.Sprintf("the bundle can be incomplete: %v", stateErr))
		fmt.Fprintf(os.Stderr, "Warning: %s\n", warnings[0])
	}

	logFile, logInside, err := openNamedLog(options.logPath)
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()
	file, err := createOperatorFile(output)
	if err != nil {
		return err
	}
	configs, err := takeScenarios(options, dataDir)
	if err == nil && logInside {
		if logFile, err = openLogInData(options.logPath); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if err == nil {
		// Only now is this the account of the data.
		webhookURL, webhookErr := api.SavedAlertWebhook(dataDir)
		err = support.WriteBundle(support.BundleOptions{
			Configs: configs,
			// A scenario named with --config must be in the bundle; one the library
			// merely holds must not cost support the rest of it.
			SkipUnreadable: len(options.configs) == 0,
			LogFile:        logFile,
			Warnings:       warnings,
			CertDir:        certDir,
			Token:          os.Getenv("NIAC_API_TOKEN"),
			WebhookURL:     webhookURL,
			WebhookErr:     webhookErr,
			SecretFiles:    account.DirsUnder(dataDir).CodeFiles(),
			Interfaces:     support.InterfaceInventory(),
		}, file)
	}
	if err = file.finish(err); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Support bundle written to %s (%d scenarios)\n", output, len(configs))

	return nil
}
