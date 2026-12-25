// SPDX-License-Identifier: BUSL-1.1

package hostradio

import (
	"cmp"
	"context"
	"errors"
	"net"
	"os"
	"slices"
	"testing"
	"time"
)

var errRefused = errors.New("refused by the test")

// fakeHost is a host with Wi-Fi interfaces and a ledger, and notes every step
// taken, so a test can say in which order the radio changed hands.
type fakeHost struct {
	present []wireless
	steps   []string
	fail    string // the step that fails
	noted   []Link
	// failWith is what the failing step says, errRefused when unset.
	failWith error
	// bounded is set when the last look at the host had a time limit.
	bounded bool
	// wholeRadioPower is a driver without a power per interface.
	wholeRadioPower bool
}

func (f *fakeHost) step(name string) error {
	f.steps = append(f.steps, name)
	if name == f.fail {
		return cmp.Or(f.failWith, errRefused)
	}
	return nil
}

func (f *fakeHost) interfaces(ctx context.Context) ([]wireless, error) {
	_, f.bounded = ctx.Deadline()
	return slices.Clone(f.present), nil
}

func (f *fakeHost) setUp(link Link, up bool) error {
	name := "down " + link.Name
	if up {
		name = "up " + link.Name
	}
	if err := f.step(name); err != nil {
		return err
	}
	for index := range f.present {
		if f.present[index].Link == link {
			f.present[index].up = up
		}
	}
	return nil
}

func (f *fakeHost) serve(_ context.Context, _ uint32, ap AccessPoint) (serving, error) {
	if err := f.step("serve " + ap.SSID); err != nil {
		return nil, err
	}
	return fakeServing{host: f, ssid: ap.SSID}, nil
}

func (f *fakeHost) powerPerInterface(context.Context, uint32) (bool, error) {
	return !f.wholeRadioPower, nil
}

type fakeServing struct {
	host *fakeHost
	ssid string
}

func (s fakeServing) link() Link { return Link{Name: "niac3", Index: 7} }

func (s fakeServing) limitPower(context.Context, int) error { return s.host.step("limit power") }

func (s fakeServing) receive() (Frame, error) { return Frame{}, nil }

func (s fakeServing) send(context.Context, []byte, bool) error { return nil }

func (s fakeServing) admit(context.Context, Client) error { return nil }

func (s fakeServing) trust(context.Context, net.HardwareAddr, []byte) error { return nil }

func (s fakeServing) dismiss(context.Context, net.HardwareAddr) error { return nil }

func (s fakeServing) ask(context.Context, net.HardwareAddr) error { return nil }

func (s fakeServing) silent(context.Context) (map[string]time.Duration, error) {
	return map[string]time.Duration{}, nil
}

func (s fakeServing) receiveTraffic([]byte) (int, error) { return 0, nil }

func (s fakeServing) sendTraffic([]byte) error { return nil }

func (s fakeServing) apart(context.Context) error { return s.host.step("apart") }

func (s fakeServing) disturbed() error { return nil }

func (s fakeServing) remove(context.Context) error { return s.host.step("remove " + s.ssid) }

func (f *fakeHost) Lowered(link Link) error {
	f.noted = append(f.noted, link)
	return f.step("note " + link.Name)
}

func (f *fakeHost) Raised(link Link) error {
	f.noted = slices.DeleteFunc(f.noted, func(held Link) bool { return held == link })
	return f.step("forget " + link.Name)
}

func station(name string, index int, radio uint32, up bool) wireless {
	return wireless{Name: name, Index: index, radio: radio, up: up}
}

func TestRadioIsGivenBack(t *testing.T) {
	for name, test := range map[string]struct {
		up        bool
		fail      string
		wantSteps []string
		wantStart bool
		wantNoted int
	}{
		"after a stop": {
			up: true, wantStart: true,
			wantSteps: []string{"note wlan0", "down wlan0", "serve ward", "limit power", "remove ward", "up wlan0", "forget wlan0"},
		},
		"after a stop, when it was down": {
			wantStart: true, wantSteps: []string{"serve ward", "limit power", "remove ward"},
		},
		"after a start that failed": {
			up: true, fail: "serve ward",
			wantSteps: []string{"note wlan0", "down wlan0", "serve ward", "up wlan0", "forget wlan0"},
		},
		"when it cannot be taken down": {
			up: true, fail: "down wlan0",
			wantSteps: []string{"note wlan0", "down wlan0", "up wlan0", "forget wlan0"},
		},
		"never taken without a note": {
			up: true, fail: "note wlan0", wantSteps: []string{"note wlan0"}, wantNoted: 1,
		},
		"even when the access point does not go away": {
			up: true, fail: "remove ward", wantStart: true,
			wantSteps: []string{"note wlan0", "down wlan0", "serve ward", "limit power", "remove ward", "up wlan0", "forget wlan0"},
		},
		"and kept in the note while it stays down": {
			up: true, fail: "up wlan0", wantStart: true, wantNoted: 1,
			wantSteps: []string{"note wlan0", "down wlan0", "serve ward", "limit power", "remove ward", "up wlan0"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			host := &fakeHost{present: []wireless{station("wlan0", 3, 0, test.up)}, fail: test.fail}
			running, err := start(t.Context(), host, AccessPoint{Host: "wlan0", SSID: "ward"}, host)
			if (err == nil) != test.wantStart {
				t.Fatalf("start error = %v, want started %v", err, test.wantStart)
			}
			if running != nil {
				err = running.Close()
			}
			if (err != nil) != (test.fail != "") {
				t.Errorf("error = %v with failing step %q", err, test.fail)
			}
			if !slices.Equal(host.steps, test.wantSteps) {
				t.Errorf("steps = %q\n  want %q", host.steps, test.wantSteps)
			}
			if len(host.noted) != test.wantNoted {
				t.Errorf("still noted = %v, want %d", host.noted, test.wantNoted)
			}
		})
	}
}

func TestRadioInUseIsLeftAlone(t *testing.T) {
	connected := station("wlan0", 3, 0, true)
	connected.network = true
	addressed := station("wlan0", 3, 0, true)
	addressed.address = "192.0.2.7"
	listening := station("mon0", 4, 0, true)
	listening.monitor = true
	idleMonitor := listening
	idleMonitor.up = false
	for name, test := range map[string]struct {
		present []wireless
		want    error
	}{
		"free":                           {[]wireless{station("wlan0", 3, 0, true)}, nil},
		"free beside a stopped monitor":  {[]wireless{station("wlan0", 3, 0, true), idleMonitor}, nil},
		"free beside another radio":      {[]wireless{station("wlan0", 3, 0, true), station("wlan1", 5, 1, true)}, nil},
		"connected to a network":         {[]wireless{connected}, ErrInUse},
		"holds an address":               {[]wireless{addressed}, ErrInUse},
		"its radio is listening":         {[]wireless{station("wlan0", 3, 0, false), listening}, ErrInUse},
		"another interface is up on it":  {[]wireless{station("wlan0", 3, 0, false), station("ap0", 4, 0, true)}, ErrInUse},
		"not a Wi-Fi interface, or gone": {[]wireless{station("wlan1", 5, 1, true)}, ErrNotWireless},
	} {
		t.Run(name, func(t *testing.T) {
			host := &fakeHost{present: test.present}
			if _, err := usable(t.Context(), host, "wlan0"); !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
			if err := check(context.Background(), host, "wlan0"); !errors.Is(err, test.want) || !host.bounded {
				t.Errorf("check error = %v, with a time limit %v", err, host.bounded)
			}
			if len(host.steps) != 0 {
				t.Errorf("checking changed the host: %q", host.steps)
			}
		})
	}
}

// The next start raises only the very interface that was lowered: an adapter
// plugged in again has another index, and its state is the host's business.
func TestRaiseAfterACrash(t *testing.T) {
	link := Link{Name: "wlan0", Index: 3}
	for name, test := range map[string]struct {
		present []wireless
		want    []string
	}{
		"still down":      {[]wireless{station("wlan0", 3, 0, false)}, []string{"up wlan0"}},
		"up already":      {[]wireless{station("wlan0", 3, 0, true)}, nil},
		"plugged in anew": {[]wireless{station("wlan0", 9, 2, false)}, nil},
		"unplugged":       {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			host := &fakeHost{present: test.present}
			if err := raise(context.Background(), host, link); err != nil {
				t.Fatal(err)
			}
			if !host.bounded {
				t.Error("a driver that does not answer would hold up the daemon's start")
			}
			if !slices.Equal(host.steps, test.want) {
				t.Errorf("steps = %q, want %q", host.steps, test.want)
			}
		})
	}
}

// Not being able to set the authored power costs the power, never the start,
// and a limit that would outlive the access point is not set at all.
func TestPowerIsLimitedOnlyOnOurInterface(t *testing.T) {
	for name, test := range map[string]struct {
		host *fakeHost
		want []string
	}{
		"a power per interface": {&fakeHost{}, []string{"serve ward", "limit power", "remove ward"}},
		"the whole radio only":  {&fakeHost{wholeRadioPower: true}, []string{"serve ward", "remove ward"}},
		"no power to set":       {&fakeHost{fail: "limit power"}, []string{"serve ward", "limit power", "remove ward"}},
	} {
		t.Run(name, func(t *testing.T) {
			test.host.present = []wireless{station("wlan0", 3, 0, false)}
			running, err := start(t.Context(), test.host, AccessPoint{Host: "wlan0", SSID: "ward"}, test.host)
			if err != nil {
				t.Fatal(err)
			}
			if err = running.Close(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(test.host.steps, test.want) {
				t.Errorf("steps = %q, want %q", test.host.steps, test.want)
			}
		})
	}
}

// Switched off meanwhile, the link would be down without NIAC too: there is
// nothing left to give back, now or at the next start.
func TestSwitchedOffRadioIsNotRaised(t *testing.T) {
	host := &fakeHost{
		present: []wireless{station("wlan0", 3, 0, true)}, fail: "up wlan0", failWith: ErrSwitchedOff,
	}
	running, err := start(t.Context(), host, AccessPoint{Host: "wlan0", SSID: "ward"}, host)
	if err != nil {
		t.Fatal(err)
	}
	if err = running.Close(); err != nil || len(host.noted) != 0 {
		t.Errorf("close = %v, still noted %v", err, host.noted)
	}
	if err = raise(t.Context(), host, Link{Name: "wlan0", Index: 3}); err != nil {
		t.Errorf("raise = %v", err)
	}
}

func TestKeptNoticesATakeover(t *testing.T) {
	serving := station("niac3", 7, 0, true)
	serving.network, serving.accessPoint = true, true
	joined := serving
	joined.accessPoint = false
	for name, test := range map[string]struct {
		present []wireless
		apart   error
		want    error
	}{
		"still serving":        {[]wireless{serving}, nil, nil},
		"made a client":        {[]wireless{station("niac3", 7, 0, true)}, nil, ErrTakenOver},
		"joined to a network":  {[]wireless{joined}, nil, ErrTakenOver},
		"interface removed":    {nil, nil, ErrTakenOver},
		"open to the host":     {[]wireless{serving}, ErrNotApart, ErrNotApart},
		"the kernel is silent": {[]wireless{serving}, os.ErrDeadlineExceeded, os.ErrDeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			host := &fakeHost{present: test.present}
			if test.apart != nil {
				host.fail, host.failWith = "apart", test.apart
			}
			running := &Running{kernel: host, serving: fakeServing{host: host}}
			if err := running.Kept(context.Background()); !errors.Is(err, test.want) || !host.bounded {
				t.Errorf("error = %v, want %v, with a time limit %v", err, test.want, host.bounded)
			}
		})
	}
}
