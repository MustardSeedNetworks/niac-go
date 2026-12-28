package protocols

import (
	"context"
	"time"
)

func (s *Stack) sessionCleanupLoop(ctx context.Context) error {
	ticker := time.NewTicker(tcpSessionCleanup)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.tcpHandler.ssh.cleanupExpired()
			s.tcpHandler.web.cleanupExpired()
			s.tcpHandler.databases.cleanupExpired()
		case <-ctx.Done():
			return nil
		}
	}
}
