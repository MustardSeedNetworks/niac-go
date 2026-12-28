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
			for _, sessions := range s.tcpHandler.sessionTables() {
				sessions.cleanupExpired()
			}
		case <-ctx.Done():
			return nil
		}
	}
}
