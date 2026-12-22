// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"net"
	"testing"
	"time"
)

// A listener that fails after the bind is delivered to whoever runs the
// daemon, instead of leaving a process that serves nothing.
func TestServeFailedDeliversAListenerFailure(t *testing.T) {
	if NewServer(ServerConfig{}).ServeFailed() != nil {
		t.Error("a server with no listener reported one that can fail")
	}
	d := startOperatorPairDaemon(t)
	if err := d.s.listener.Load().Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-d.s.ServeFailed():
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("ServeFailed = %v, want net.ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the failed listener was not reported")
	}
}
