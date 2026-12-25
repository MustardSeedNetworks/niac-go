// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

const (
	// AuthRateLimit bounds the public login, setup, refresh and recovery
	// routes per client. It is a flood guard, sized so that loading the
	// sign-in page a few times in a row (each load asks for the setup and
	// recovery status) is never refused; password guessing is bounded by the
	// login guard's lockout behind it.
	AuthRateLimit = 5 // 5 requests per second
	// AuthBurst is the burst allowance paired with AuthRateLimit.
	AuthBurst = 30
)

// errDataDirRequired is a wiring bug: the daemon always passes its data
// directory, where the human login keeps its private files.
var errDataDirRequired = errors.New("api: ServerConfig.DataDir is required")

// CheckDirs refuses directories the daemon would not start on, because another
// account can change them. It creates nothing, so it can run before anything
// does. certDir is empty when the operator has a certificate of their own.
func CheckDirs(dataDir, certDir string) error {
	trust, err := credstore.ProcessTrust()
	if err != nil {
		return fmt.Errorf("resolve the process identity: %w", err)
	}
	if _, err = resolveDataDir(dataDir, trust); err != nil || certDir == "" {
		return err
	}
	if _, err = resolveOwnDir(certDir, trust); err != nil {
		return fmt.Errorf("resolve the certificate directory %s: %w (name one that this account owns "+
			"with --cert-dir or %s)", certDir, err, CertDirEnv)
	}
	return nil
}

func resolveDataDir(dir string, trust securedir.Options) (string, error) {
	resolved, err := resolveOwnDir(dir, trust)
	if errors.Is(err, securedir.ErrUntrustedOwner) || errors.Is(err, securedir.ErrUnsafeAccess) {
		return "", fmt.Errorf("resolve the data directory %s: %w (run the daemon as the account that owns it, "+
			"or point NIAC_LIBRARY_ROOT at a directory this account owns; with sudo, use sudo -H)", dir, err)
	}
	if err != nil {
		return "", fmt.Errorf("resolve the data directory: %w", err)
	}
	return resolved, nil
}

// resolveOwnDir returns dir with its links resolved. Canonical judges only what
// is above a directory, so the owner of dir itself is asked for through a name
// inside it. Its access is not: that is replaced when the daemon opens it.
func resolveOwnDir(dir string, trust securedir.Options) (string, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	resolved, err := securedir.Canonical(absolute, trust)
	if err != nil {
		return "", err
	}
	_, err = securedir.Canonical(filepath.Join(resolved, "inside"), trust)
	if errors.Is(err, securedir.ErrUntrustedOwner) {
		return "", err
	}
	return resolved, nil
}

// openAccount opens the human login under the data directory and publishes
// the local CLI credential beside it. A credential store that cannot be read
// stops the daemon: serving it as unclaimed would hand the daemon to whoever
// reaches the setup page first.
func (s *Server) openAccount() error {
	if s.cfg.DataDir == "" {
		return errDataDirRequired
	}
	trust, err := credstore.ProcessTrust()
	if err != nil {
		return fmt.Errorf("resolve the process identity: %w", err)
	}
	dataDir, err := resolveDataDir(s.cfg.DataDir, trust)
	if err != nil {
		return err
	}
	s.account, err = account.Open(account.Config{DataDir: dataDir, Trust: trust, CSRF: s.csrf, Logger: s.logger})
	if err != nil {
		return fmt.Errorf("open the administrator account: %w", err)
	}
	return s.prepareCLIToken(dataDir, trust)
}
