// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"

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
	dataDir, err := securedir.Canonical(s.cfg.DataDir, trust)
	if errors.Is(err, securedir.ErrUntrustedOwner) || errors.Is(err, securedir.ErrUnsafeAccess) {
		return fmt.Errorf("resolve the data directory %s: %w (run the daemon as the account that owns it, "+
			"or point NIAC_LIBRARY_ROOT at a directory this account owns; with sudo, use sudo -H)", s.cfg.DataDir, err)
	}
	if err != nil {
		return fmt.Errorf("resolve the data directory: %w", err)
	}
	s.account, err = account.Open(account.Config{DataDir: dataDir, Trust: trust, CSRF: s.csrf, Logger: s.logger})
	if err != nil {
		return fmt.Errorf("open the administrator account: %w", err)
	}
	return s.publishCLIToken(dataDir, trust)
}
