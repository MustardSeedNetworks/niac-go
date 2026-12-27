package support

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
	"github.com/MustardSeedNetworks/niac-go/internal/version"
)

// BundleOptions names what a support bundle collects. Everything is optional:
// a bundle taken on a host where the daemon has never run still carries the
// manifest, which is the part support asks for first.
type BundleOptions struct {
	// Configs are scenario files to include. Each is loaded, stripped of its
	// credentials and written back as YAML.
	Configs []string

	// Roots confine the files Configs name, for a bundle an API caller asked
	// for. Nil confines nothing.
	Roots []string

	// SkipUnreadable leaves out a scenario that does not load, naming it in the
	// manifest, instead of failing the bundle. What it holds is not written:
	// credentials in a file that does not parse cannot be found and removed.
	SkipUnreadable bool

	// Log is the end of the daemon's own log, when the daemon collects the
	// bundle itself.
	Log []byte

	// LogFile is a daemon log to include, or nil. Only its tail is taken.
	LogFile *os.File

	// CertDir is the daemon's certificate directory. Certificates are listed
	// by name and fingerprint-free metadata only; no file in it is read into
	// the bundle, because it holds the private key.
	CertDir string

	// Token is the daemon's bearer token, if the caller holds it. It is never
	// written to the bundle -- it is passed so log lines quoting it can be
	// scrubbed by value.
	Token string

	// WebhookURL is the saved alert webhook, if the caller can read it. Like
	// Token it is never written, only scrubbed from the log by value.
	WebhookURL string

	// WebhookErr is why the saved webhook, or an earlier one, is not known here.
	WebhookErr error

	// Secrets are credentials in use that no scenario in Configs holds, such as
	// those of a scenario that was only started. They are scrubbed by value.
	Secrets []string

	// SecretFiles hold a secret each, such as the setup code. They are read only
	// to scrub it by value.
	SecretFiles []string

	// Warnings say why the bundle may be incomplete. Whoever reads it did not see
	// the terminal it was made in.
	Warnings []string

	// Interfaces is the host's interface inventory as the operator would see
	// it, one entry per line.
	Interfaces []string
}

// bundleLogTailBytes is how much of the log the bundle carries. A support
// bundle is mailed, and the last few megabytes hold the failure; the whole
// file makes it unsendable and adds nothing.
const bundleLogTailBytes = 4 << 20

// manifest is the bundle's first file: what was running, on what, when.
type manifest struct {
	CollectedAt string            `json:"collectedAt"`
	Version     map[string]string `json:"version"`
	OS          string            `json:"os"`
	Arch        string            `json:"arch"`
	GoVersion   string            `json:"goVersion"`
	Configs     []string          `json:"configs"`
	// Unreadable names the scenarios left out because they do not load.
	Unreadable []string `json:"unreadable,omitempty"`
	// Warnings are those of [BundleOptions].
	Warnings []string `json:"warnings,omitempty"`
	// UnreadableSecrets says which secrets could not be read, so that the bundle
	// was not searched for them.
	UnreadableSecrets string   `json:"unreadableSecrets,omitempty"`
	Certificates      []string `json:"certificates,omitempty"`
}

// WriteBundle collects diagnostics into a gzipped tar on w.
//
// Nothing reaches the archive without passing the redactor: configurations are
// stripped structurally over their typed credential fields, and every member
// is then scrubbed of those same values plus anything else shaped like a
// credential. Private key material is never read at all.
func WriteBundle(options BundleOptions, w io.Writer) error {
	bundle := supportbundle.NewBundle(w, redact.New(redact.Options{Shapes: []*regexp.Regexp{tokenfile.TokenShape}}))
	if err := collect(bundle, options); err != nil {
		return err
	}
	return bundle.Close()
}

// collect queues every file the bundle carries. Configurations are read first
// because the credentials they declare are what the scrub then removes from
// free text.
func collect(bundle *supportbundle.Bundle, options BundleOptions) error {
	summary := manifest{
		CollectedAt: time.Now().UTC().Format(time.RFC3339),
		Version:     version.Info(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		GoVersion:   runtime.Version(),
		Warnings:    options.Warnings,
	}
	bundle.Secrets(options.Token)
	bundle.Secrets(WebhookSecrets(options.WebhookURL)...)
	bundle.Secrets(options.Secrets...)
	codes, codesErr := supportbundle.SecretFiles(options.SecretFiles...)
	if secretsErr := errors.Join(options.WebhookErr, codesErr); secretsErr != nil {
		summary.UnreadableSecrets = secretsErr.Error()
	}
	bundle.Secrets(codes...)

	if err := addScenarios(bundle, options, &summary); err != nil {
		return err
	}

	certificates, listErr := listCertificates(options.CertDir)
	if listErr != nil {
		return listErr
	}
	summary.Certificates = certificates

	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return fmt.Errorf("render manifest: %w", err)
	}
	if addErr := bundle.Add("manifest.json", string(encoded)+"\n"); addErr != nil {
		return addErr
	}
	if len(options.Interfaces) > 0 {
		if addErr := bundle.Add("interfaces.txt", strings.Join(options.Interfaces, "\n")+"\n"); addErr != nil {
			return addErr
		}
	}
	if len(options.Log) > 0 {
		if addErr := bundle.Add(path.Join("logs", "niac.log"), scrubWebhookLog(string(options.Log))); addErr != nil {
			return addErr
		}
	}
	return addLogTail(bundle, options.LogFile)
}

func addScenarios(bundle *supportbundle.Bundle, options BundleOptions, summary *manifest) error {
	for _, source := range options.Configs {
		if options.SkipUnreadable && !isFile(source) {
			summary.Unreadable = append(summary.Unreadable, filepath.Base(source))
			continue
		}
		scenario, err := redactConfigFile(source, options.Roots)
		if err != nil && options.SkipUnreadable {
			summary.Unreadable = append(summary.Unreadable, filepath.Base(source))
			continue
		}
		if err != nil {
			return err
		}
		bundle.Secrets(scenario.secrets...)
		summary.Configs = append(summary.Configs, scenario.name)
		if err = bundle.Add(path.Join("configs", scenario.name), string(scenario.content)); err != nil {
			return err
		}
	}

	return nil
}

// isFile reports whether path leads to a regular file. Opening a pipe would wait
// for its other end.
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}

// redactedConfig is one scenario as the bundle carries it: the credential-free
// document, and the credential values it used to hold so free text elsewhere
// can be scrubbed of the same strings.
type redactedConfig struct {
	name    string
	content []byte
	secrets []string
}

// redactConfigFile loads one scenario, removes its credentials and renders it
// back through the canonical YAML writer, so the bundle carries the same
// document the loader would read rather than a text-mangled copy.
func redactConfigFile(source string, roots []string) (redactedConfig, error) {
	cfg, loadErr := loadConfig(source, roots)
	if loadErr != nil {
		return redactedConfig{}, fmt.Errorf("load %s: %w", source, loadErr)
	}
	content, marshalErr := config.MarshalConfigYAML(cfg.WithoutCredentials())
	if marshalErr != nil {
		return redactedConfig{}, fmt.Errorf("render %s: %w", source, marshalErr)
	}
	return redactedConfig{name: filepath.Base(source), content: content, secrets: cfg.Credentials()}, nil
}

func loadConfig(source string, roots []string) (*config.Config, error) {
	if roots == nil {
		return config.Load(source)
	}
	cfg, _, err := config.LoadYAMLManaged(source, roots)
	return cfg, err
}

// listCertificates records which certificates exist without reading any of
// them. The directory holds the daemon's private key, and a support bundle
// that carried it would hand support the host's identity.
func listCertificates(certDir string) ([]string, error) {
	if certDir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(certDir)
	// The account that owns the data may not look into the caller's directory,
	// where an install without a certificate directory of its own keeps them.
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", certDir, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func addLogTail(bundle *supportbundle.Bundle, file *os.File) error {
	if file == nil {
		return nil
	}
	tail, err := readTail(file, bundleLogTailBytes)
	if err != nil {
		return err
	}
	return bundle.Add(path.Join("logs", filepath.Base(file.Name())), scrubWebhookLog(string(tail)))
}

// readTail returns the last limit bytes of file, starting at the first newline
// so the tail never opens mid-line.
func readTail(file *os.File, limit int64) ([]byte, error) {
	path := file.Name()
	info, statErr := file.Stat()
	if statErr != nil {
		return nil, fmt.Errorf("stat %s: %w", path, statErr)
	}
	truncated := info.Size() > limit
	if truncated {
		if _, seekErr := file.Seek(info.Size()-limit, io.SeekStart); seekErr != nil {
			return nil, fmt.Errorf("seek %s: %w", path, seekErr)
		}
	}
	data, readErr := io.ReadAll(file)
	if readErr != nil {
		return nil, fmt.Errorf("read %s: %w", path, readErr)
	}
	if truncated {
		if cut := bytes.IndexByte(data, '\n'); cut >= 0 {
			data = data[cut+1:]
		}
	}
	return data, nil
}
