// SPDX-License-Identifier: BUSL-1.1

package hostradio

import (
	"context"
	"errors"
	"slices"
	"testing"
)

var errRefused = errors.New("refused by the test")

// fakeHost is a host with Wi-Fi interfaces and a ledger, and notes every step
// taken, so a test can say in which order the radio changed hands.
type fakeHost struct {
	present []wireless
	steps   []string
	fail    string // the step that fails
	noted   []Link
}

func (f *fakeHost) step(name string) error {
	f.steps = append(f.steps, name)
	if name == f.fail {
		return errRefused
	}
	return nil
}

func (f *fakeHost) interfaces(context.Context) ([]wireless, error) {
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

func (f *fakeHost) serve(_ context.Context, _ uint32, ap AccessPoint) (func(context.Context) error, error) {
	if err := f.step("serve " + ap.SSID); err != nil {
		return nil, err
	}
	return func(context.Context) error { return f.step("remove " + ap.SSID) }, nil
}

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
			wantSteps: []string{"note wlan0", "down wlan0", "serve ward", "remove ward", "up wlan0", "forget wlan0"},
		},
		"after a stop, when it was down": {
			wantStart: true, wantSteps: []string{"serve ward", "remove ward"},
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
			wantSteps: []string{"note wlan0", "down wlan0", "serve ward", "remove ward", "up wlan0", "forget wlan0"},
		},
		"and kept in the note while it stays down": {
			up: true, fail: "up wlan0", wantStart: true, wantNoted: 1,
			wantSteps: []string{"note wlan0", "down wlan0", "serve ward", "remove ward", "up wlan0"},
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
			if err := raise(t.Context(), host, link); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(host.steps, test.want) {
				t.Errorf("steps = %q, want %q", host.steps, test.want)
			}
		})
	}
}
