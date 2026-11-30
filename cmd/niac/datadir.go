package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/foundation/pkg/securedir"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
)

// serviceDirs are the service's data and certificate directories, resolved
// once with every link in them followed by securedir.Canonical. securedir
// refuses a link anywhere in the paths it is given, so everything downstream
// uses these and not the raw environment values.
type serviceDirs struct {
	data string
	cert string
}

// resolveServiceDirs canonicalises the data directory and the certificate
// directory api.CertLocator chooses, without touching them.
func resolveServiceDirs(dataDir string, opts securedir.Options) (serviceDirs, error) {
	// The Locator would resolve a relative value against the service's working
	// directory, System32, which is never what the operator meant.
	if dir := os.Getenv(api.CertDirEnv); dir != "" && !filepath.IsAbs(dir) {
		return serviceDirs{}, fmt.Errorf("%s=%q is relative; set it to an absolute path", api.CertDirEnv, dir)
	}
	data, err := securedir.Canonical(dataDir, opts)
	if err != nil {
		return serviceDirs{}, fmt.Errorf("resolve data directory: %w", err)
	}
	cert, err := securedir.Canonical(api.CertLocator("").Resolve().Dir, opts)
	if err != nil {
		return serviceDirs{}, fmt.Errorf("resolve certificate directory: %w", err)
	}
	return serviceDirs{data: data, cert: cert}, nil
}

func (d serviceDirs) all() []string { return []string{d.data, d.cert} }

// ensure creates the directories as private, or takes over an existing one
// that securedir can show was never untrusted. It is for service install and
// start, which run as SYSTEM or an Administrator.
func (d serviceDirs) ensure(opts securedir.Options) error {
	for _, dir := range d.all() {
		if err := securedir.Ensure(dir, opts); err != nil {
			return fmt.Errorf("secure %s: %w", dir, err)
		}
	}
	return nil
}

// verify refuses to start on a directory that is no longer private: a swapped
// owner, a planted link, or anything under it an unprivileged user can write.
func (d serviceDirs) verify(opts securedir.Options) error {
	for _, dir := range d.all() {
		if err := securedir.Verify(dir, opts); err != nil {
			return fmt.Errorf("verify %s: %w", dir, err)
		}
	}
	return nil
}

// prepareServiceDirs is the service's start-up check: resolve, ensure, verify.
func prepareServiceDirs(dataDir string, opts securedir.Options) (serviceDirs, error) {
	dirs, err := resolveServiceDirs(dataDir, opts)
	if err != nil {
		return serviceDirs{}, err
	}
	if err = dirs.ensure(opts); err != nil {
		return serviceDirs{}, err
	}
	if err = dirs.verify(opts); err != nil {
		return serviceDirs{}, err
	}
	return dirs, nil
}
