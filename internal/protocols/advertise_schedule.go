package protocols

import (
	"context"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// advertiseSchedule remembers when each device last advertised one discovery
// protocol, so that each keeps the interval its configuration states. A reload
// builds new devices, which advertise at once.
type advertiseSchedule struct {
	sent map[*config.Device]time.Time
}

// run calls send now, and again whenever the wait it returned is over, until
// ctx ends.
func (s *advertiseSchedule) run(
	ctx context.Context, send func(*advertiseSchedule, time.Time) time.Duration,
) error {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			timer.Reset(send(s, time.Now()))
		case <-ctx.Done():
			return nil
		}
	}
}

// pass advertises every device that is due and returns how long until the next
// one is. every is a device's interval, or zero for one that does not advertise.
// The wait is never longer than idle, so a device a reload added is not left
// until the slowest one is due.
func (s *advertiseSchedule) pass(
	devices []*config.Device, now time.Time, idle time.Duration,
	every func(*config.Device) time.Duration, advertise func(*config.Device),
) time.Duration {
	sent := make(map[*config.Device]time.Time, len(devices))
	wait := idle
	for _, device := range devices {
		interval := every(device)
		if interval == 0 {
			continue
		}
		last, known := s.sent[device]
		if !known || now.Sub(last) >= interval {
			advertise(device)
			last = now
		}
		sent[device] = last
		wait = min(wait, interval-now.Sub(last))
	}
	s.sent = sent

	return wait
}

// advertiseEvery is an authored interval in seconds as a duration, or standard
// when none is authored.
func advertiseEvery(seconds int, standard time.Duration) time.Duration {
	if seconds <= 0 {
		return standard
	}

	return time.Duration(seconds) * time.Second
}
