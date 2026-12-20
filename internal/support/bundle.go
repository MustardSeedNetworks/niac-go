package support

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/version"
)

// BundleOptions names what a support bundle collects. Everything is optional:
// a bundle taken on a host where the daemon has never run still carries the
// manifest, which is the part support asks for first.
type BundleOptions struct {
	// Configs are scenario files to include. Each is loaded, stripped of its
	// credentials and written back as YAML.
	Configs []string

	// LogPath is the daemon log to include. Only its tail is taken.
	LogPath string

	// CertDir is the daemon's certificate directory. Certificates are listed
	// by name and fingerprint-free metadata only; no file in it is read into
	// the bundle, because it holds the private key.
	CertDir string

	// Token is the daemon's bearer token, if the caller holds it. It is never
	// written to the bundle -- it is passed so log lines quoting it can be
	// scrubbed by value.
	Token string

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
	CollectedAt  string            `json:"collectedAt"`
	Version      map[string]string `json:"version"`
	OS           string            `json:"os"`
	Arch         string            `json:"arch"`
	GoVersion    string            `json:"goVersion"`
	Configs      []string          `json:"configs"`
	Certificates []string          `json:"certificates,omitempty"`
}

// WriteBundle collects diagnostics into a gzipped tar on w.
//
// Nothing reaches the archive without passing the redactor: configurations are
// stripped structurally over their typed credential fields, and every member,
// the log tail included, is then scrubbed of those same values plus anything
// else shaped like a credential. Private key material is never read at all.
func WriteBundle(options BundleOptions, w io.Writer) error {
	bundle := supportbundle.NewBundle(w, nil)
	if err := collect(bundle, options); err != nil {
		return err
	}
	return bundle.Close()
}

// collect adds every file the bundle carries. Configurations are read first so
// the credentials they declare are reported before the log is added, though
// the bundle removes them from every member either way.
func collect(bundle *supportbundle.Bundle, options BundleOptions) error {
	summary := manifest{
		CollectedAt: time.Now().UTC().Format(time.RFC3339),
		Version:     version.Info(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		GoVersion:   runtime.Version(),
	}
	bundle.Secrets(options.Token)

	for _, source := range options.Configs {
		scenario, redactErr := redactConfigFile(source)
		if redactErr != nil {
			return redactErr
		}
		bundle.Secrets(scenario.secrets...)
		summary.Configs = append(summary.Configs, scenario.name)
		if addErr := bundle.Add(path.Join("configs", scenario.name), string(scenario.content)); addErr != nil {
			return addErr
		}
	}

	certificates, listErr := listCertificates(options.CertDir)
	if listErr != nil {
		return listErr
	}
	summary.Certificates = certificates

	if manifestErr := addManifest(bundle, summary); manifestErr != nil {
		return manifestErr
	}
	if len(options.Interfaces) > 0 {
		if addErr := bundle.Add("interfaces.txt", strings.Join(options.Interfaces, "\n")+"\n"); addErr != nil {
			return addErr
		}
	}
	return addLogTail(bundle, options.LogPath)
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
func redactConfigFile(source string) (redactedConfig, error) {
	cfg, loadErr := config.Load(source)
	if loadErr != nil {
		return redactedConfig{}, fmt.Errorf("load %s: %w", source, loadErr)
	}
	secrets := Secrets(cfg)
	Redact(cfg)

	content, marshalErr := config.MarshalConfigYAML(cfg)
	if marshalErr != nil {
		return redactedConfig{}, fmt.Errorf("render %s: %w", source, marshalErr)
	}
	return redactedConfig{name: filepath.Base(source), content: content, secrets: secrets}, nil
}

// listCertificates records which certificates exist without reading any of
// them. The directory holds the daemon's private key, and a support bundle
// that carried it would hand support the host's identity.
func listCertificates(certDir string) ([]string, error) {
	if certDir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(certDir)
	if os.IsNotExist(err) {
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

func addManifest(bundle *supportbundle.Bundle, summary manifest) error {
	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return fmt.Errorf("render manifest: %w", err)
	}
	return bundle.Add("manifest.json", string(encoded)+"\n")
}

func addLogTail(bundle *supportbundle.Bundle, logPath string) error {
	if logPath == "" {
		return nil
	}
	tail, readErr := readTail(logPath, bundleLogTailBytes)
	if os.IsNotExist(readErr) {
		return nil
	}
	if readErr != nil {
		return readErr
	}
	return bundle.Add(path.Join("logs", filepath.Base(logPath)), string(tail))
}

// readTail returns the last limit bytes of path, starting at the first newline
// so the tail never opens mid-line.
func readTail(path string, limit int64) ([]byte, error) {
	file, openErr := os.Open(path)
	if openErr != nil {
		return nil, openErr
	}
	defer func() { _ = file.Close() }()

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
