package protocols

import (
	"strings"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// transportWarnInterval spaces the warnings for a link that keeps failing:
// the first failure is logged at once, then one reminder per interval.
const transportWarnInterval = 30 * time.Second

// transportHealth tracks whether the host interface still carries frames in
// one direction. A failing read or write used to be counted as an error and
// logged only at verbose debug, so a session whose capture had died kept
// reporting itself as running while every frame was lost.
type transportHealth struct {
	direction string
	failure   atomic.Pointer[string]
	warnedAt  atomic.Int64
}

// fail records err as the reason this direction is down and warns, rate
// limited.
func (h *transportHealth) fail(err error) {
	message := "packet " + h.direction + " is failing: " + err.Error()
	first := h.failure.Swap(&message) == nil
	now := time.Now().UnixNano()
	if first || now-h.warnedAt.Load() >= int64(transportWarnInterval) {
		h.warnedAt.Store(now)
		logging.Warningf("%s (frames in this direction are lost until it recovers)", message)
	}
}

// ok clears a recorded failure, logging the recovery once.
func (h *transportHealth) ok() {
	if h.failure.Load() == nil {
		return
	}
	if h.failure.Swap(nil) != nil {
		logging.Infof("Packet %s recovered", h.direction)
	}
}

func (h *transportHealth) reason() string {
	if message := h.failure.Load(); message != nil {
		return *message
	}
	return ""
}

// TransportFailure reports why the host interface is not carrying frames, or
// "" while it is. The session reports it as degraded.
func (s *Stack) TransportFailure() string {
	if s == nil {
		return ""
	}
	var reasons []string
	for _, health := range []*transportHealth{&s.receiveHealth, &s.sendHealth} {
		if reason := health.reason(); reason != "" {
			reasons = append(reasons, reason)
		}
	}
	return strings.Join(reasons, "; ")
}
