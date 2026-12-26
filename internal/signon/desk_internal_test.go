// SPDX-License-Identifier: BUSL-1.1

package signon

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
)

const scenarioMAC = "02:00:00:00:00:99"

// fakeRadio keeps what the desk sent and whom the kernel would list.
type fakeRadio struct {
	mu     sync.Mutex
	frames chan hostradio.Frame
	sent   [][]byte
	listed map[string]hostradio.Client
	silent map[string]time.Duration
	refuse error
	// asked counts the questions; awake clients answer and are heard again.
	asked  int
	awake  map[string]bool
	askErr error
	// traffic is what joined clients send, and ends when the interface goes.
	traffic chan []byte
	// trouble is what a look at the interface finds, looks how often there was
	// one, and disturb the kernel's word that something changed.
	trouble error
	looks   int
	disturb chan struct{}
	closed  int
	// deafen, unplug and still end the three, once.
	deafen, unplug, still func()
}

func newFakeRadio() *fakeRadio {
	r := &fakeRadio{
		frames: make(chan hostradio.Frame), listed: make(map[string]hostradio.Client),
		silent: make(map[string]time.Duration), traffic: make(chan []byte),
		disturb: make(chan struct{}),
	}
	r.still = sync.OnceFunc(func() { close(r.disturb) })
	r.deafen = sync.OnceFunc(func() { close(r.frames) })
	r.unplug = sync.OnceFunc(func() { close(r.traffic) })
	return r
}

func (r *fakeRadio) ReceiveTraffic(buffer []byte) (int, error) {
	frame, open := <-r.traffic
	if !open {
		return 0, net.ErrClosed
	}
	return copy(buffer, frame), nil
}

// closes is what the kernel does when the interface goes.
func (r *fakeRadio) closes() {
	r.deafen()
	r.unplug()
	r.still()
}

func (r *fakeRadio) SendTraffic(frame []byte) error { return r.Send(frame) }

// finds sets what the next looks at the interface find.
func (r *fakeRadio) finds(trouble error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trouble = trouble
}

func (r *fakeRadio) Kept(context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.looks++
	return r.trouble
}

func (r *fakeRadio) Disturbed() error {
	if _, open := <-r.disturb; !open {
		return net.ErrClosed
	}
	return nil
}

func (r *fakeRadio) Close() error {
	r.mu.Lock()
	r.closed++
	r.mu.Unlock()
	r.closes()
	return nil
}

func (r *fakeRadio) Receive() (hostradio.Frame, error) {
	frame, open := <-r.frames
	if !open {
		return frame, net.ErrClosed
	}
	return frame, nil
}

func (r *fakeRadio) Send(frame []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, frame)
	return nil
}

func (r *fakeRadio) SendOnce(frame []byte) error { return r.Send(frame) }

func (r *fakeRadio) Admit(client hostradio.Client) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuse != nil {
		return r.refuse
	}
	r.listed[client.MAC.String()] = client
	return nil
}

func (r *fakeRadio) Dismiss(mac net.HardwareAddr) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.listed, mac.String())
	return nil
}

func (r *fakeRadio) Ask(mac net.HardwareAddr) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked++
	if r.awake[mac.String()] {
		delete(r.silent, mac.String())
	}
	return r.askErr
}

func (r *fakeRadio) Silent() (map[string]time.Duration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	silent := make(map[string]time.Duration)
	for mac := range r.listed {
		silent[mac] = r.silent[mac]
	}
	return silent, nil
}

// fakeModel is the simulation's list, with one word per change.
type fakeModel struct {
	on  map[string]string
	log []string
	// onAir holds the radios that have a way to their clients, and carried
	// what came from there.
	onAir   map[string]bool
	carried []string
}

func newFakeModel() *fakeModel {
	return &fakeModel{on: make(map[string]string), onAir: make(map[string]bool)}
}

func (m *fakeModel) RadioOnAir(device, _ string, _ func([]byte) error) { m.onAir[device] = true }
func (m *fakeModel) RadioOffAir(device, _ string)                      { delete(m.onAir, device) }
func (m *fakeModel) ReceiveOnAir(device, _ string, frame []byte) {
	m.carried = append(m.carried, device+" "+string(frame))
}

func (m *fakeModel) StationJoined(device string, station devicestate.Station) error {
	if m.on[station.MAC] != "" {
		return devicestate.ErrStationAssociated
	}
	m.on[station.MAC] = device
	m.log = append(m.log, "joined "+device)
	return nil
}

func (m *fakeModel) StationLeft(device, mac string, kind devicestate.EventKind) error {
	if m.on[mac] != device {
		return devicestate.ErrStationNotFound
	}
	delete(m.on, mac)
	m.log = append(m.log, string(kind)+" "+device)
	return nil
}

type office struct {
	desk   *Desk
	model  *fakeModel
	radios []*fakeRadio
}

func openOffice(t *testing.T, accessPoints int) *office {
	t.Helper()
	o := &office{model: newFakeModel()}
	posts := make([]Post, 0, accessPoints)
	for index := range accessPoints {
		radio := newFakeRadio()
		o.radios = append(o.radios, radio)
		posts = append(posts, Post{
			Device: fmt.Sprintf("ap-%d", index), Interface: "Dot11Radio0", Radio: radio,
			Beacon: dot11.Beacon{
				SSID: "ward", BSSID: bssid(index), Band: dot11.Band24GHz, Channel: 6,
			},
		})
	}
	o.desk = Open(o.model, map[string]bool{scenarioMAC: true}, posts)
	t.Cleanup(func() {
		o.desk.Close()
		for _, radio := range o.radios {
			radio.closes()
		}
		o.desk.Wait()
	})
	return o
}

func bssid(index int) net.HardwareAddr {
	return net.HardwareAddr{0x00, 0x0c, 0xce, 0x88, 0x23, byte(index)}
}

func clientMAC(number int) net.HardwareAddr {
	return net.HardwareAddr{2, 0, 0, 1, byte(number >> 8), byte(number)}
}

func frame(kind dot11.Kind, index int, client net.HardwareAddr, body ...byte) []byte {
	head := binary.LittleEndian.AppendUint16(nil, uint16(kind))
	return slices.Concat(head, []byte{0, 0}, bssid(index), client, bssid(index), []byte{0, 0}, body)
}

func wardBody() []byte {
	return []byte{1, 0, 5, 0, 0, 4, 'w', 'a', 'r', 'd', 1, 4, 0x02, 0x04, 0x0b, 0x16}
}

// ask hands the desk a frame and returns what the access point sent for it.
func (o *office) ask(index int, data []byte) [][]byte {
	radio := o.radios[index]
	before := len(radio.sent)
	o.desk.handle(o.desk.posts[index], hostradio.Frame{Data: data, SignalDBM: -60}, time.Now())
	return radio.sent[before:]
}

func (o *office) authenticate(index int, client net.HardwareAddr) [][]byte {
	return o.ask(index, frame(dot11.Authentication, index, client, 0, 0, 1, 0, 0, 0))
}

func (o *office) join(index int, client net.HardwareAddr) [][]byte {
	o.authenticate(index, client)
	return o.ask(index, frame(dot11.AssociationRequest, index, client, wardBody()...))
}

// status is an answer's status code, or the reason of a goodbye.
func status(t *testing.T, sent [][]byte, at int) uint16 {
	t.Helper()
	const header = 24
	if len(sent) != 1 {
		t.Fatalf("%d frames were sent, want one answer", len(sent))
	}
	return binary.LittleEndian.Uint16(sent[0][header+at:])
}

const (
	authenticationStatus = 4
	associationStatus    = 2
	goodbyeReason        = 0
)

func TestAClientJoinsAndLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 1)
		mac := clientMAC(1)
		if got := status(t, o.join(0, mac), associationStatus); got != 0 {
			t.Fatalf("status = %d", got)
		}
		listed, ok := o.radios[0].listed[mac.String()]
		if !ok || listed.ID != 1 || listed.ListenInterval != 5 || len(listed.Rates) != 4 ||
			o.model.on[mac.String()] != "ap-0" {
			t.Fatalf("kernel has %+v, the model %v", listed, o.model.on)
		}
		// The answer was lost: the client asks again and is still the same one.
		if got := status(
			t,
			o.ask(0, frame(dot11.AssociationRequest, 0, mac, wardBody()...)),
			associationStatus,
		); got != 0 {
			t.Errorf("asked again: status = %d", got)
		}
		o.ask(0, frame(dot11.Deauthentication, 0, mac, 3, 0))
		if len(o.radios[0].listed) != 0 || len(o.model.on) != 0 {
			t.Errorf("after it left the kernel has %v, the model %v", o.radios[0].listed, o.model.on)
		}
		if want := []string{"joined ap-0", "station.left ap-0"}; !slices.Equal(o.model.log, want) {
			t.Errorf("log = %q, want %q", o.model.log, want)
		}
	})
}

func TestAClientRoams(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 2)
		o.join(0, clientMAC(1))
		o.join(1, clientMAC(1))
		if len(o.radios[0].listed) != 0 || len(o.radios[1].listed) != 1 {
			t.Errorf("the kernel has it on %d and %d", len(o.radios[0].listed), len(o.radios[1].listed))
		}
		if want := []string{"joined ap-0", "station.roamed ap-0", "joined ap-1"}; !slices.Equal(o.model.log, want) {
			t.Errorf("log = %q, want %q", o.model.log, want)
		}
	})
}

func TestWhoIsTurnedAway(t *testing.T) {
	scenario, _ := net.ParseMAC(scenarioMAC)
	other, slow := wardBody(), wardBody()
	other[6], slow[15] = 'W', 0x0c
	for name, test := range map[string]struct {
		do   func(*office) [][]byte
		at   int
		want uint16
	}{
		"shared key": {func(o *office) [][]byte {
			return o.ask(0, frame(dot11.Authentication, 0, clientMAC(1), 1, 0, 1, 0, 0, 0))
		}, authenticationStatus, 13},
		"out of sequence": {func(o *office) [][]byte {
			return o.ask(0, frame(dot11.Authentication, 0, clientMAC(1), 0, 0, 3, 0, 0, 0))
		}, authenticationStatus, 14},
		"an address of the scenario": {func(o *office) [][]byte {
			return o.authenticate(0, scenario)
		}, authenticationStatus, 1},
		"on 6 GHz": {func(o *office) [][]byte {
			o.desk.posts[0].Beacon.Band = dot11.Band6GHz
			return o.authenticate(0, clientMAC(1))
		}, authenticationStatus, 1},
		"association before authentication": {func(o *office) [][]byte {
			return o.ask(0, frame(dot11.AssociationRequest, 0, clientMAC(1), wardBody()...))
		}, goodbyeReason, 9},
		"another network": {func(o *office) [][]byte {
			o.authenticate(0, clientMAC(1))
			return o.ask(0, frame(dot11.AssociationRequest, 0, clientMAC(1), other...))
		}, associationStatus, 1},
		"a required rate missing": {func(o *office) [][]byte {
			o.authenticate(0, clientMAC(1))
			return o.ask(0, frame(dot11.AssociationRequest, 0, clientMAC(1), slow...))
		}, associationStatus, 18},
		"refused by the kernel": {func(o *office) [][]byte {
			o.radios[0].refuse = errors.New("refused by the test")
			return o.join(0, clientMAC(1))
		}, associationStatus, 1},
		"refused by the model": {func(o *office) [][]byte {
			o.model.on[clientMAC(1).String()] = "elsewhere"
			return o.join(0, clientMAC(1))
		}, associationStatus, 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openOffice(t, 1)
				if got := status(t, test.do(o), test.at); got != test.want {
					t.Errorf("answered %d, want %d", got, test.want)
				}
				if len(o.radios[0].listed) != 0 || len(o.desk.posts[0].joined) != 0 {
					t.Error("it is listed all the same")
				}
			})
		})
	}
}

func TestSearchesAreAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 1)
		for body, want := range map[string]int{"\x00\x00": 1, "\x00\x04ward": 1, "\x00\x04home": 0} {
			if got := len(o.ask(0, frame(dot11.ProbeRequest, 0, clientMAC(1), []byte(body)...))); got != want {
				t.Errorf("search %q got %d answers, want %d", body, got, want)
			}
		}
	})
}

// A flood on one access point is answered up to the limit, leaves joining its
// own share, and does not touch the other access point.
func TestAnswersAreLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 2)
		answered := 0
		for number := range 1000 {
			answered += len(o.ask(0, frame(dot11.ProbeRequest, 0, clientMAC(number), 0, 0)))
		}
		if answered != probeAnswers {
			t.Errorf("%d searches were answered, want %d", answered, probeAnswers)
		}
		if got := status(t, o.join(0, clientMAC(1)), associationStatus); got != 0 {
			t.Errorf("joining during the flood: status = %d", got)
		}
		answered = 0
		for number := range 1000 {
			answered += len(o.authenticate(0, clientMAC(number)))
		}
		if want := signOnBurst - 2; answered != want {
			t.Errorf("%d sign-ons were answered, want %d", answered, want)
		}
		if got := status(t, o.join(1, clientMAC(2)), associationStatus); got != 0 {
			t.Errorf("joining elsewhere: status = %d", got)
		}
		time.Sleep(time.Second)
		if len(o.ask(0, frame(dot11.ProbeRequest, 0, clientMAC(1), 0, 0))) != 1 {
			t.Error("no answer a second later")
		}
	})
}

func TestTheOldestMakesRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const accessPoints = 5
		o := openOffice(t, accessPoints)
		next := 0
		join := func(index int) {
			next++
			o.join(index, clientMAC(next))
			time.Sleep(time.Second)
		}
		for range maxClientsPerRadio + 1 {
			join(0)
		}
		if _, there := o.radios[0].listed[clientMAC(1).String()]; there ||
			len(o.radios[0].listed) != maxClientsPerRadio {
			t.Fatalf("a full radio lists %d, the first client there: %v", len(o.radios[0].listed), there)
		}
		ids := make(map[uint16]bool)
		for _, listed := range o.radios[0].listed {
			ids[listed.ID] = true
		}
		if len(ids) != maxClientsPerRadio {
			t.Errorf("%d different IDs", len(ids))
		}
		for index := 1; index < 4; index++ {
			for range maxClientsPerRadio {
				join(index)
			}
		}
		join(4)
		if _, there := o.radios[0].listed[clientMAC(2).String()]; there || len(o.model.on) != maxClients {
			t.Errorf("a full session lists %d, its first client there: %v", len(o.model.on), there)
		}
	})
}

// Beginning to join costs nothing but a frame, so it never pushes out a client
// that has joined.
func TestBeginningPushesNobodyOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 1)
		o.join(0, clientMAC(1))
		for number := range 500 {
			o.authenticate(0, clientMAC(number+2))
			time.Sleep(time.Second)
		}
		if len(o.desk.posts[0].opening) != maxOpeningPerRadio || len(o.radios[0].listed) != 1 {
			t.Errorf("%d began, %d joined", len(o.desk.posts[0].opening), len(o.radios[0].listed))
		}
	})
}

// A client that sleeps longer than the limit answers when it is asked, and
// stays. One that does not, or that this radio cannot ask, goes.
func TestASilentClientIsAskedAndThenDropped(t *testing.T) {
	sleeper, gone := clientMAC(1).String(), clientMAC(2).String()
	silence := func(radio *fakeRadio) {
		radio.mu.Lock()
		defer radio.mu.Unlock()
		radio.silent[sleeper], radio.silent[gone] = silenceLimit+time.Second, silenceLimit+time.Second
	}
	listed := func(radio *fakeRadio) []string {
		synctest.Wait()
		radio.mu.Lock()
		defer radio.mu.Unlock()
		return slices.Sorted(maps.Keys(radio.listed))
	}
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 1)
		radio := o.radios[0]
		radio.awake = map[string]bool{sleeper: true}
		o.join(0, clientMAC(1))
		o.join(0, clientMAC(2))
		silence(radio)
		time.Sleep(silenceCheck + time.Second)
		if got := listed(radio); len(got) != 2 || radio.asked != 2 {
			t.Fatalf("after the question: %v, asked %d times", got, radio.asked)
		}
		time.Sleep(silenceCheck)
		if got := listed(radio); !slices.Equal(got, []string{sleeper}) {
			t.Fatalf("after the answer: %v", got)
		}
		// It sleeps as long again and is asked again.
		silence(radio)
		time.Sleep(silenceCheck)
		if got := listed(radio); !slices.Equal(got, []string{sleeper}) || radio.asked != 3 {
			t.Errorf("the second time: %v, asked %d times", got, radio.asked)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 1)
		o.radios[0].askErr = errors.New("this driver cannot ask")
		o.join(0, clientMAC(1))
		silence(o.radios[0])
		time.Sleep(silenceCheck + time.Second)
		if got := listed(o.radios[0]); len(got) != 0 {
			t.Errorf("a client that cannot be asked stays: %v", got)
		}
	})
}

// An access point that stops hearing its clients is named, and a stop is not
// taken for that.
func TestADeafAccessPointIsNamed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		radio := newFakeRadio()
		post := Post{
			Device: "ap-7", Interface: "Dot11Radio0", Radio: radio,
			Beacon: dot11.Beacon{SSID: "ward", BSSID: bssid(0), Band: dot11.Band24GHz, Channel: 6},
		}
		desk := Open(newFakeModel(), nil, []Post{post})
		radio.closes()
		synctest.Wait()
		if failure := desk.Failure(); !strings.Contains(failure, "ap-7") {
			t.Errorf("failure = %q", failure)
		}
		desk.Close()
		desk.Wait()

		stopped := newFakeRadio()
		post.Radio = stopped
		desk = Open(newFakeModel(), nil, []Post{post})
		desk.Close()
		stopped.closes()
		desk.Wait()
		if failure := desk.Failure(); failure != "" {
			t.Errorf("after a stop: %q", failure)
		}
	})
}

// An access point that is gone takes its clients with it and nothing else.
func TestALostAccessPoint(t *testing.T) {
	for name, lose := range map[string]func(r *fakeRadio){
		"its interface is gone":  func(r *fakeRadio) { r.unplug() },
		"nothing hears for it":   func(r *fakeRadio) { r.deafen() },
		"another program has it": func(r *fakeRadio) { r.finds(hostradio.ErrTakenOver) },
		"open to the host":       func(r *fakeRadio) { r.finds(hostradio.ErrNotApart) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openOffice(t, 2)
				o.join(0, clientMAC(1))
				o.join(1, clientMAC(2))
				o.radios[0].traffic <- []byte("hello")
				synctest.Wait()
				lose(o.radios[0])
				time.Sleep(silenceCheck)
				synctest.Wait()
				onlyTheSecondServes(t, o)
				if o.radios[0].closed != 1 || o.radios[1].closed != 0 {
					t.Errorf("given back %d and %d times", o.radios[0].closed, o.radios[1].closed)
				}
			})
		})
	}
}

// An access point where the host and the clients may reach each other leaves
// the air. One look without an answer proves nothing yet, three do.
func TestAnAccessPointOpenToTheHostIsTakenOff(t *testing.T) {
	silent := errors.New("the kernel does not answer")
	for name, test := range map[string]struct {
		found   []error
		notice  bool
		within  time.Duration
		removed bool
		reason  string
	}{
		"found at the next look": {[]error{hostradio.ErrNotApart}, false, silenceCheck, true, "apart"},
		"announced":              {[]error{hostradio.ErrNotApart}, true, settle, true, "apart"},
		"announced, but put back": {
			[]error{nil}, true, settle, false, "",
		},
		"no answer twice":       {[]error{silent, silent, nil}, false, 3 * silenceCheck, false, ""},
		"no answer three times": {[]error{silent, silent, silent}, false, 3 * silenceCheck, true, silent.Error()},
		"an answer in between": {
			[]error{silent, silent, nil, silent, silent, nil}, false, 6 * silenceCheck, false, "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openOffice(t, 1)
				o.join(0, clientMAC(1))
				for _, trouble := range test.found {
					o.radios[0].finds(trouble)
					if test.notice {
						o.radios[0].disturb <- struct{}{}
					}
					time.Sleep(test.within / time.Duration(len(test.found)))
					synctest.Wait()
				}
				if looks := o.radios[0].looks; looks != len(test.found) {
					t.Errorf("looked %d times", looks)
				}
				removed(t, o, test.removed, test.reason)
			})
		})
	}
}

// Without the kernel's announcements the regular check is what remains. The log
// says so once, and a stop is not taken for that.
func TestTheEndOfTheAnnouncementsIsLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		logging.SetErrorOutput(&log)
		logging.SetOutput(&log)
		const said = "no longer announced"
		t.Cleanup(func() { // after the office is closed
			synctest.Wait()
			logging.SetErrorOutput(nil)
			logging.SetOutput(nil)
			if got := strings.Count(log.String(), said); got != 1 {
				t.Errorf("after a stop it is logged %d times", got)
			}
		})
		o := openOffice(t, 2)
		o.join(0, clientMAC(1))
		o.radios[0].still()
		synctest.Wait()
		if got := strings.Count(log.String(), said); got != 1 || !strings.Contains(log.String(), "ap-0") {
			t.Errorf("logged %d times:\n%s", got, log.String())
		}
		o.radios[0].finds(hostradio.ErrNotApart)
		time.Sleep(silenceCheck)
		synctest.Wait()
		removed(t, o, true, "apart")
	})
}

func removed(t *testing.T, o *office, want bool, reason string) {
	t.Helper()
	if got := o.radios[0].closed == 1; got != want {
		t.Errorf("removed = %v", got)
	}
	if listed := len(o.model.on) == 1; listed == want {
		t.Errorf("listed are %v", o.model.on)
	}
	if got := o.desk.Failure(); (got == "") == want || !strings.Contains(got, reason) {
		t.Errorf("failure = %q", got)
	}
}

func onlyTheSecondServes(t *testing.T, o *office) {
	t.Helper()
	if !slices.Equal(o.model.carried, []string{"ap-0 hello"}) {
		t.Errorf("the simulation was handed %q", o.model.carried)
	}
	if want := map[string]string{clientMAC(2).String(): "ap-1"}; !maps.Equal(o.model.on, want) {
		t.Errorf("listed are %v, want %v", o.model.on, want)
	}
	if want := map[string]bool{"ap-1": true}; !maps.Equal(o.model.onAir, want) {
		t.Errorf("on the air are %v, want %v", o.model.onAir, want)
	}
	if got := o.desk.Failure(); !strings.Contains(got, "ap-0") || strings.Contains(got, "ap-1") {
		t.Errorf("failure = %q", got)
	}
	before := len(o.radios[0].sent)
	o.desk.handle(o.desk.posts[0], hostradio.Frame{
		Data: frame(dot11.Authentication, 0, clientMAC(3), 0, 0, 1, 0, 0, 0),
	}, time.Now())
	if len(o.radios[0].sent) != before {
		t.Error("it still answers")
	}
	if sent := o.join(1, clientMAC(3)); status(t, sent, associationStatus) != 0 {
		t.Error("the other access point stopped serving")
	}
}

func TestStrangersAndGoodbye(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openOffice(t, 1)
		radio := o.radios[0]
		radio.frames <- hostradio.Frame{Stranger: clientMAC(1)}
		synctest.Wait()
		if got := status(t, radio.sent, goodbyeReason); got != uint16(dot11.ReasonNotAssociated) {
			t.Errorf("a stranger was told %d", got)
		}
	})
	radio := newFakeRadio()
	desk := Open(newFakeModel(), nil, []Post{{
		Device: "ap", Radio: radio,
		Beacon: dot11.Beacon{SSID: "ward", BSSID: bssid(0), Band: dot11.Band24GHz, Channel: 6},
	}})
	desk.Close()
	radio.closes()
	desk.Wait()
	if len(radio.sent) != 1 || radio.sent[0][4] != 0xff {
		t.Errorf("a stop sent % x, want one goodbye to everyone", radio.sent)
	}
}

func FuzzDesk(f *testing.F) {
	for _, kind := range dot11.RequestKinds() {
		f.Add(frame(kind, 0, clientMAC(1), wardBody()...), frame(kind, 0, clientMAC(1), 0, 0, 1, 0, 0, 0))
	}
	f.Fuzz(func(t *testing.T, first, second []byte) {
		o := openOffice(t, 1)
		for _, data := range [][]byte{first, second, first} {
			if sent := o.ask(0, data); len(sent) > 1 {
				t.Fatalf("one frame got %d answers", len(sent))
			}
		}
		if len(o.radios[0].listed) != len(o.model.on) || len(o.model.on) != len(o.desk.posts[0].joined) {
			t.Fatal("the kernel, the model and the desk disagree")
		}
	})
}
