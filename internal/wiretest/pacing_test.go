//go:build linux || darwin

package wiretest_test

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// The timing assertion is a ratio of the median gap, not a window on each
// arrival. The engine's absolute schedule is already pinned exactly, against a
// frozen clock, in internal/capture (TestPlaybackEngine_CalculatePacketDelay).
// What the wire adds is a scheduler: a shared macOS runner delivers the odd
// frame tens of milliseconds late (frame 7 at +41ms in CI job 151996744065),
// and no per-frame window is both tight enough to mean something and wide
// enough to survive that. The median ignores a late frame and the catch-up gap
// after it, while an unpaced replay (every gap near zero) or a wrong Scale
// (every gap halved or doubled) moves it by a factor, far outside the band.
const (
	pacingRatioMin = 0.9
	pacingRatioMax = 1.1
)

// pacedLike reports whether arrivals reproduce the source's spacing: arrival
// order is the caller's to check, so this looks only at the gaps.
func pacedLike(arrivals []time.Time, sourceGap time.Duration) error {
	if len(arrivals) < 2 {
		return fmt.Errorf("need at least two arrivals to measure a gap, got %d", len(arrivals))
	}
	gaps := make([]time.Duration, 0, len(arrivals)-1)
	for i := 1; i < len(arrivals); i++ {
		gaps = append(gaps, arrivals[i].Sub(arrivals[i-1]))
	}
	slices.Sort(gaps)
	median := gaps[len(gaps)/2]
	if ratio := float64(median) / float64(sourceGap); ratio < pacingRatioMin || ratio > pacingRatioMax {
		return fmt.Errorf(
			"median inter-arrival gap %v is %.2fx the source's %v (want %.1f-%.1fx); gaps %v",
			median, ratio, sourceGap, pacingRatioMin, pacingRatioMax, gaps,
		)
	}
	return nil
}

func TestPacedLike(t *testing.T) {
	const gap = 150 * time.Millisecond
	base := time.Date(2026, time.December, 14, 20, 31, 0, 0, time.UTC)
	schedule := func(frames int, every time.Duration, late map[int]time.Duration) []time.Time {
		at := make([]time.Time, frames)
		for i := range at {
			at[i] = base.Add(time.Duration(i)*every + late[i])
		}
		return at
	}

	tests := []struct {
		name     string
		arrivals []time.Time
		paced    bool
	}{
		{"on schedule", schedule(12, gap, nil), true},
		{"one frame 41ms late, as in CI", schedule(12, gap, map[int]time.Duration{7: 41 * time.Millisecond}), true},
		{
			"first frame late shifts the anchor",
			schedule(12, gap, map[int]time.Duration{0: 60 * time.Millisecond}),
			true,
		},
		{"topspeed", schedule(12, 200*time.Microsecond, nil), false},
		{"Scale 2 halves every gap", schedule(12, gap/2, nil), false},
		{"Scale 0.5 doubles every gap", schedule(12, 2*gap, nil), false},
		{"one arrival", schedule(1, gap, nil), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := pacedLike(tt.arrivals, gap)
			if paced := err == nil; paced != tt.paced {
				t.Errorf("pacedLike = %v, want paced=%v", err, tt.paced)
			}
		})
	}
}
