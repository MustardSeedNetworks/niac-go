// SPDX-License-Identifier: BUSL-1.1

package approvehelper

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"time"
)

// ErrUnavailable means no helper answered at the socket: it does not exist
// (no systemd, the socket unit is stopped, a foreground daemon) or this
// process may not connect to it.
var ErrUnavailable = errors.New("attachment approval helper is not available")

// Send asks the helper at socketPath to carry out request and returns its
// verdict. An error means there was no verdict; errors.Is(err,
// ErrUnavailable) when nothing could be reached.
func Send(ctx context.Context, socketPath string, request Request) (Reply, error) {
	dialer := net.Dialer{Timeout: exchangeTimeout}
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) ||
			errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
			return Reply{}, fmt.Errorf("%w at %s: %w", ErrUnavailable, socketPath, err)
		}
		return Reply{}, fmt.Errorf("connect to %s: %w", socketPath, err)
	}
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		_ = conn.Close()
		return Reply{}, fmt.Errorf("%s is not a unix socket", socketPath)
	}
	defer func() { _ = unixConn.Close() }()

	if err = unixConn.SetDeadline(time.Now().Add(exchangeTimeout)); err != nil {
		return Reply{}, err
	}
	if _, err = unixConn.Write([]byte(request.Line() + "\n")); err != nil {
		return Reply{}, fmt.Errorf("send to %s: %w", socketPath, err)
	}
	if err = unixConn.CloseWrite(); err != nil {
		return Reply{}, fmt.Errorf("send to %s: %w", socketPath, err)
	}
	data, err := bufio.NewReader(io.LimitReader(unixConn, maxReplyBytes)).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return Reply{}, fmt.Errorf("read reply from %s: %w", socketPath, err)
	}
	var reply Reply
	if err = json.Unmarshal(data, &reply); err != nil || reply.Outcome == "" {
		return Reply{}, fmt.Errorf("unreadable reply from %s: %q", socketPath, data)
	}
	return reply, nil
}
