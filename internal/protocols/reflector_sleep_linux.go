//go:build linux

package protocols

import (
	"time"

	"golang.org/x/sys/unix"
)

// sleepPrecisely blocks for d on the kernel's high-resolution clock. Go's own
// timers cannot: the scheduler waits in epoll_wait, whose timeout is whole
// milliseconds.
func sleepPrecisely(d time.Duration) {
	ts := unix.NsecToTimespec(d.Nanoseconds())
	_ = unix.ClockNanosleep(unix.CLOCK_MONOTONIC, 0, &ts, nil)
}
