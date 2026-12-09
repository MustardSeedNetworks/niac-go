// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"os"
	"syscall"
	"testing"
)

func TestAwaitStop(t *testing.T) {
	t.Parallel()
	stop, restart := make(chan os.Signal, 1), make(chan struct{}, 1)
	stop <- syscall.SIGTERM
	if awaitStop(stop, restart) {
		t.Error("a stop signal reported a restart")
	}
	restart <- struct{}{}
	if !awaitStop(stop, restart) {
		t.Error("a restart request reported a stop")
	}
}
