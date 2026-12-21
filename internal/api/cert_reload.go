package api

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// cliPinCheckEvery is how often the published credential's fingerprint is
// compared with the certificate being served. The listener picks up a
// renewed pair within a few seconds of it landing on disk; the CLI pin
// follows on the next check.
const cliPinCheckEvery = 2 * time.Second

// errNotListening reports a reload asked of a server with no HTTPS listener.
var errNotListening = errors.New("the API server is not listening")

// ReloadCertificate reads the certificate files now and serves them if they
// load and check out; otherwise the previous pair keeps serving and the
// error is returned. The published CLI credential is republished with the
// new fingerprint, so local commands keep reaching the daemon.
func (s *Server) ReloadCertificate(ctx context.Context) error {
	ln := s.listener.Load()
	if ln == nil {
		return errNotListening
	}
	if err := ln.Reload(); err != nil {
		return fmt.Errorf("reload the TLS certificate: %w", err)
	}
	s.followServedCertificate(ctx)
	return nil
}

// cliPinLoop keeps the published credential's pin on the certificate being
// served until ctx ends. The listener also reloads a pair replaced on disk
// without being asked, and a stale pin would refuse every local command.
func (s *Server) cliPinLoop(ctx context.Context, every time.Duration) error {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			s.followServedCertificate(ctx)
		}
	}
}

// followServedCertificate republishes the CLI credential when the served
// certificate is no longer the one it pins.
func (s *Server) followServedCertificate(ctx context.Context) {
	ln := s.listener.Load()
	if ln == nil {
		return
	}
	s.cliMu.Lock()
	stale := s.cliPin != "" && s.cliPin != ln.Fingerprint()
	s.cliMu.Unlock()
	if !stale {
		return
	}
	s.logger.InfoContext(ctx, "Serving a new TLS certificate", "event", "tls.certificate.reloaded",
		"fingerprint", ln.Fingerprint())
	s.republishCLITokenAfter(ctx, "certificate")
}
