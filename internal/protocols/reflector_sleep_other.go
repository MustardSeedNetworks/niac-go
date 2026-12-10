//go:build !linux

package protocols

import (
	"runtime"
	"time"
)

// sleepPrecisely yields instead of sleeping, so the waiter polls the clock and
// holds a core while a reply is within reflectorPreciseWindow of its deadline.
// There is no portable sleep finer than the runtime timer.
func sleepPrecisely(time.Duration) {
	runtime.Gosched()
}
