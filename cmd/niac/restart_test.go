// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
)

func TestAwaitStop(t *testing.T) {
	t.Parallel()
	stop, restart, failed := make(chan os.Signal, 1), make(chan struct{}, 1), make(chan error, 1)
	stop <- syscall.SIGTERM
	if again, err := awaitStop(stop, restart, failed); again || err != nil {
		t.Errorf("a stop signal = %v, %v; want a clean stop", again, err)
	}
	restart <- struct{}{}
	if again, err := awaitStop(stop, restart, failed); !again || err != nil {
		t.Errorf("a restart request = %v, %v; want a restart", again, err)
	}
	failed <- net.ErrClosed
	if again, err := awaitStop(stop, restart, failed); again || !errors.Is(err, net.ErrClosed) {
		t.Errorf("a failed listener = %v, %v; want its error and no restart", again, err)
	}
}
