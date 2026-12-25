// SPDX-License-Identifier: BUSL-1.1

// Package signon decides who joins the simulated access points that are on
// the air. The kernel carries the frames; what a client asks, whether it is
// let in and when it is gone is decided here. What joined clients send is
// handed to the simulation unread.
//
// Every frame comes from whoever is in range, so nothing in one is trusted:
// the clients are capped, the answers are metered, and an address the scenario
// uses itself is turned away.
package signon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/ratelimit"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
)

const (
	// maxClientsPerRadio and maxClients bound who is joined, and
	// maxOpeningPerRadio who has only begun to. The oldest makes room.
	maxClientsPerRadio = 64
	maxClients         = 256
	maxOpeningPerRadio = 64

	// Answers a second, per radio. Searching clients ask on every channel, so
	// they get more, and use none of what joining needs.
	probeAnswers  = 50
	signOnAnswers = 20
	signOnBurst   = 2 * maxClientsPerRadio

	// silenceCheck is how often the desk looks for clients that left without a
	// word. An idle one may sleep for minutes, so after silenceLimit it is
	// asked, and it is gone when the next check has still not heard it.
	silenceCheck = 30 * time.Second
	silenceLimit = 5 * time.Minute

	// largestFrame holds what the kernel makes of several packets that belong
	// together, which can be a little more than 64 KiB.
	largestFrame = 1 << 17

	// maxUnsure is how many checks in a row may end without an answer.
	maxUnsure = 3
	// settle is how long the kernel may take for a change it has announced.
	settle = 100 * time.Millisecond
)

// Hold is NIAC's hold on the host's adapter.
type Hold interface {
	Kept(ctx context.Context) error
	Disturbed() error
	// Close takes the access point off the air. Closing it again does nothing.
	Close() error
}

// Roster is the kernel's list of who is joined.
type Roster interface {
	Admit(client hostradio.Client) error
	Trust(mac net.HardwareAddr, key []byte) error
	Dismiss(mac net.HardwareAddr) error
	Ask(mac net.HardwareAddr) error
	Silent() (map[string]time.Duration, error)
}

// Radio is the access point on the air, [hostradio.Running] outside tests.
type Radio interface {
	Hold
	Receive() (hostradio.Frame, error)
	Send(frame []byte) error
	SendOnce(frame []byte) error
	Roster
	ReceiveTraffic(buffer []byte) (int, error)
	SendTraffic(frame []byte) error
}

// Model is the simulation behind the access points: its own list of who is on
// which one, and the network their traffic goes to.
type Model interface {
	RadioOnAir(device, radio string, send func(frame []byte) error)
	RadioOffAir(device, radio string)
	// ReceiveOnAir keeps nothing of frame.
	ReceiveOnAir(device, radio string, frame []byte)
	StationJoined(device string, station devicestate.Station) error
	StationLeft(device, mac string, kind devicestate.EventKind) error
}

// Post is one access point the desk serves.
type Post struct {
	Device, Interface string
	Beacon            dot11.Beacon
	Radio             Radio
}

type post struct {
	Post

	opening map[string]time.Time
	joined  map[string]client
	lost    bool // for good: only a new start brings it back
	unsure  int  // checks in a row without an answer
}

type client struct {
	id    uint16
	since time.Time
	asked bool   // whether it is still there
	proof *proof // of a client on a secured network
}

// Desk signs clients on and off on the access points of one session.
type Desk struct {
	model  Model
	taken  map[string]bool
	probes *ratelimit.Limiter
	others *ratelimit.Limiter
	done   chan struct{}
	served sync.WaitGroup
	// failure names the access points that were lost. It is read apart from
	// mu, which is held while the kernel answers.
	failure atomic.Pointer[string]

	// mu makes a client's move from one access point to another one step.
	mu    sync.Mutex
	posts []*post
}

// Open starts serving the posts. No client gets in with an address in taken,
// which are those of the scenario itself, in lower-case colon form.
func Open(model Model, taken map[string]bool, posts []Post) *Desk {
	d := &Desk{
		model: model, taken: taken, done: make(chan struct{}),
		probes: ratelimit.New(ratelimit.Config{Limit: probeAnswers, Window: time.Second}),
		others: ratelimit.New(ratelimit.Config{Limit: signOnAnswers, Window: time.Second, Burst: signOnBurst}),
	}
	for _, served := range posts {
		d.posts = append(d.posts, &post{
			Post: served, opening: make(map[string]time.Time), joined: make(map[string]client),
		})
	}
	for _, p := range d.posts {
		model.RadioOnAir(p.Device, p.Interface, p.Radio.SendTraffic)
		d.served.Go(func() { d.serve(p) })
		d.served.Go(func() { d.carry(p) })
		d.served.Go(func() { d.guard(p) })
	}
	d.served.Go(d.watchSilence)
	return d
}

// Close tells every client that its access point goes. The radios are closed
// after it, which ends the serving, and [Desk.Wait] waits for that.
func (d *Desk) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	close(d.done)
	for _, p := range d.posts {
		if err := p.Radio.SendOnce(p.Beacon.Goodbye(nil, dot11.ReasonLeaving)); err != nil {
			logging.Debugf("Wi-Fi: %s could not say goodbye: %v", p.Device, err)
		}
	}
}

// Wait returns once nothing is served any more.
func (d *Desk) Wait() { d.served.Wait() }

// Failure says which access points were lost, empty while all of them serve.
func (d *Desk) Failure() string {
	if failure := d.failure.Load(); failure != nil {
		return *failure
	}
	return ""
}

func (d *Desk) closed() bool {
	select {
	case <-d.done:
		return true
	default:
		return false
	}
}

func (d *Desk) serve(p *post) {
	for {
		frame, err := p.Radio.Receive()
		if err != nil {
			d.lose(p, err)
			return
		}
		d.handle(p, frame, time.Now())
	}
}

// carry hands the simulation what the joined clients of p send.
func (d *Desk) carry(p *post) {
	buffer := make([]byte, largestFrame)
	for {
		length, err := p.Radio.ReceiveTraffic(buffer)
		if err != nil {
			d.lose(p, err)
			return
		}
		if p.Beacon.Secured && d.handshake(p, buffer[:length]) {
			continue
		}
		d.model.ReceiveOnAir(p.Device, p.Interface, buffer[:length])
	}
}

func (d *Desk) lose(p *post, reason error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.loseLocked(p, reason)
}

// loseLocked takes an access point that is lost off the air and out of the
// session. The others and the wired side go on. Caller holds d.mu.
func (d *Desk) loseLocked(p *post, reason error) {
	if d.closed() || p.lost {
		return
	}
	p.lost = true
	if err := p.Radio.Close(); err != nil {
		reason = fmt.Errorf("%w; its radio was not given back completely: %w", reason, err)
	}
	clear(p.opening)
	for mac := range p.joined {
		d.release(p, mac, devicestate.EventStationLeft)
	}
	d.model.RadioOffAir(p.Device, p.Interface)
	failure := fmt.Sprintf("Wi-Fi: %s %s is off the air: %v", p.Device, p.Interface, reason)
	logging.Errorf("%s", failure)
	if earlier := d.Failure(); earlier != "" {
		failure = earlier + "; " + failure
	}
	d.failure.Store(&failure)
}

// guard looks after p as soon as a program of the host changes something there.
func (d *Desk) guard(p *post) {
	for {
		err := p.Radio.Disturbed()
		if err == nil {
			time.Sleep(settle)
		}
		d.mu.Lock()
		if !d.closed() && !p.lost {
			if err != nil {
				logging.Warningf("Wi-Fi: changes to %s %s are no longer announced, it is only checked every %v now: %v",
					p.Device, p.Interface, silenceCheck, err)
			} else {
				d.kept(p)
			}
		}
		d.mu.Unlock()
		if err != nil {
			return
		}
	}
}

// kept reports whether p still serves and the host and its clients are still
// kept apart. If not, or if nobody can tell, p is lost: it is not put right,
// because whoever changed it would do it again. The kernel says nothing when a
// program stops the access point and leaves its interface up. Caller holds d.mu.
func (d *Desk) kept(p *post) bool {
	err := p.Radio.Kept(context.Background())
	switch {
	case err == nil:
		p.unsure = 0
		return true
	case errors.Is(err, hostradio.ErrTakenOver):
		d.loseLocked(p, err)
		return false
	case !errors.Is(err, hostradio.ErrNotApart):
		p.unsure++
		logging.Warningf("Wi-Fi: %s %s could not be checked: %v", p.Device, p.Interface, err)
		if p.unsure < maxUnsure {
			return true
		}
		err = fmt.Errorf("whether this host and its clients are kept apart is not known: %w", err)
	}
	d.loseLocked(p, err)
	return false
}

func (d *Desk) handle(p *post, frame hostradio.Frame, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed() || p.lost {
		return
	}
	if len(frame.Stranger) > 0 {
		d.answerStranger(p, frame.Stranger)
		return
	}
	request, ok := dot11.ParseRequest(frame.Data, p.Beacon.BSSID)
	if !ok {
		return
	}
	switch request.Kind {
	case dot11.ProbeRequest:
		d.answerProbe(p, request)
	case dot11.Authentication:
		d.authenticate(p, request, now)
	case dot11.AssociationRequest, dot11.ReassociationRequest:
		d.associate(p, request, frame.SignalDBM, now)
	case dot11.Disassociation, dot11.Deauthentication:
		delete(p.opening, request.Client.String())
		d.release(p, request.Client.String(), devicestate.EventStationLeft)
	}
}

func (d *Desk) allowed(limiter *ratelimit.Limiter, p *post) bool {
	return limiter.Allow(p.Device + "/" + p.Interface).Allowed
}

func (d *Desk) answerProbe(p *post, request dot11.Request) {
	if request.SSID != "" && request.SSID != p.Beacon.SSID || !d.allowed(d.probes, p) {
		return
	}
	response, err := p.Beacon.ProbeResponse(request.Client)
	if err == nil {
		err = p.Radio.SendOnce(response)
	}
	if err != nil {
		logging.Debugf("Wi-Fi: %s did not answer a search: %v", p.Device, err)
	}
}

// answerStranger tells a client that still believes it is joined, from before
// a restart, to sign on again.
func (d *Desk) answerStranger(p *post, mac net.HardwareAddr) {
	if _, joined := p.joined[mac.String()]; joined || !d.allowed(d.others, p) {
		return
	}
	d.send(p, p.Beacon.Goodbye(mac, dot11.ReasonNotAssociated))
}

func (d *Desk) authenticate(p *post, request dot11.Request, now time.Time) {
	if !d.allowed(d.others, p) {
		return
	}
	mac := request.Client.String()
	status := dot11.StatusSuccess
	switch {
	case request.Algorithm != dot11.OpenSystem:
		status = dot11.StatusUnknownMethod
	case request.Sequence != 1:
		status = dot11.StatusOutOfSequence
	case d.taken[mac]:
		logging.Warningf("Wi-Fi: %s was turned away from %s: the scenario uses this address itself", mac, p.Device)
		status = dot11.StatusRefused
	}
	if status == dot11.StatusSuccess {
		// A client that was joined here starts over.
		d.release(p, mac, devicestate.EventStationLeft)
		if _, again := p.opening[mac]; !again && len(p.opening) >= maxOpeningPerRadio {
			delete(p.opening, oldest(p.opening, func(since time.Time) time.Time { return since }))
		}
		p.opening[mac] = now
	}
	d.send(p, p.Beacon.AuthenticationResponse(request, status))
}

func (d *Desk) associate(p *post, request dot11.Request, signalDBM int, now time.Time) {
	if !d.allowed(d.others, p) {
		return
	}
	mac := request.Client.String()
	if known, joined := p.joined[mac]; joined {
		// It did not hear the answer.
		d.send(p, p.Beacon.AssociationResponse(request, known.id, dot11.StatusSuccess))
		return
	}
	if _, began := p.opening[mac]; !began {
		d.send(p, p.Beacon.Goodbye(request.Client, dot11.ReasonNotAuthenticated))
		return
	}
	status := dot11.StatusSuccess
	switch {
	case request.SSID != p.Beacon.SSID:
		status = dot11.StatusRefused
	case !p.Beacon.Supports(request.Rates):
		status = dot11.StatusUnsupportedRate
	case p.Beacon.Secured && !bytes.Equal(request.Security, dot11.Security()):
		logging.Warningf("trial: %s asks for security %x", mac, request.Security)
		status = dot11.StatusWrongSecurity
	}
	if status != dot11.StatusSuccess {
		d.send(p, p.Beacon.AssociationResponse(request, 0, status))
		return
	}
	delete(p.opening, mac)
	id, err := d.join(p, request, signalDBM, now)
	if err != nil {
		logging.Warningf("Wi-Fi: %s could not join %s: %v", mac, p.Device, err)
		status = dot11.StatusRefused
	}
	d.send(p, p.Beacon.AssociationResponse(request, id, status))
	if status == dot11.StatusSuccess && p.Beacon.Secured {
		d.beginHandshake(p, request)
	}
}

// join lists the client in the kernel first, so it is known there before its
// answer is on the way.
func (d *Desk) join(p *post, request dot11.Request, signalDBM int, now time.Time) (uint16, error) {
	mac := request.Client.String()
	for _, other := range d.posts {
		if _, there := other.joined[mac]; there {
			d.release(other, mac, devicestate.EventStationRoamed)
		}
	}
	d.makeRoom(p)
	joining := client{id: p.freeID(), since: now}
	if err := p.Radio.Admit(hostradio.Client{
		MAC: request.Client, ID: joining.id, Capability: request.Capability,
		ListenInterval: request.ListenInterval, Rates: request.Rates,
		Waiting: p.Beacon.Secured,
	}); err != nil {
		return 0, err
	}
	p.joined[mac] = joining
	if err := d.model.StationJoined(p.Device, devicestate.Station{
		MAC: mac, Radio: p.Interface, SignalDBM: signalDBM, SignalQualityPct: quality(signalDBM), AssociatedAt: now,
	}); err != nil {
		d.release(p, mac, devicestate.EventStationLeft)
		return 0, err
	}
	logging.Infof("Wi-Fi: %s joined %q on %s %s at %d dBm", mac, p.Beacon.SSID, p.Device, p.Interface, signalDBM)
	return joining.id, nil
}

// makeRoom takes the client that joined longest ago off this radio when the
// radio is full, or off whichever has it when the session is.
func (d *Desk) makeRoom(p *post) {
	since := func(joined client) time.Time { return joined.since }
	if len(p.joined) >= maxClientsPerRadio {
		d.turnOut(p, oldest(p.joined, since), dot11.ReasonFull)
		return
	}
	total, from, first := 0, (*post)(nil), ""
	for _, candidate := range d.posts {
		total += len(candidate.joined)
		if len(candidate.joined) == 0 {
			continue
		}
		mac := oldest(candidate.joined, since)
		if from == nil || candidate.joined[mac].since.Before(from.joined[first].since) {
			from, first = candidate, mac
		}
	}
	if total >= maxClients {
		d.turnOut(from, first, dot11.ReasonFull)
	}
}

func (d *Desk) turnOut(p *post, mac string, reason dot11.Reason) {
	if address, err := net.ParseMAC(mac); err == nil {
		d.send(p, p.Beacon.Goodbye(address, reason))
	}
	d.release(p, mac, devicestate.EventStationLeft)
}

// release forgets a joined client in the kernel, here and in the model.
func (d *Desk) release(p *post, mac string, kind devicestate.EventKind) {
	if _, joined := p.joined[mac]; !joined {
		return
	}
	delete(p.joined, mac)
	address, err := net.ParseMAC(mac)
	if err == nil && !p.lost {
		err = p.Radio.Dismiss(address)
	}
	if err != nil {
		logging.Warningf("Wi-Fi: the radio of %s still lists %s: %v", p.Device, mac, err)
	}
	if err = d.model.StationLeft(p.Device, mac, kind); err != nil {
		logging.Debugf("Wi-Fi: %s was not listed on %s: %v", mac, p.Device, err)
	}
	logging.Infof("Wi-Fi: %s left %s %s", mac, p.Device, p.Interface)
}

func (d *Desk) send(p *post, frame []byte) {
	if err := p.Radio.Send(frame); err != nil {
		logging.Debugf("Wi-Fi: %s did not send an answer: %v", p.Device, err)
	}
}

func (d *Desk) watchSilence() {
	ticker := time.NewTicker(silenceCheck)
	defer ticker.Stop()
	for {
		select {
		case <-d.done:
			return
		case <-ticker.C:
			d.dropSilent()
		}
	}
}

func (d *Desk) dropSilent() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed() {
		return
	}
	for _, p := range d.posts {
		if p.lost {
			continue
		}
		if !d.kept(p) {
			continue
		}
		silent, err := p.Radio.Silent()
		if err != nil {
			logging.Debugf("Wi-Fi: %s could not say who is silent: %v", p.Device, err)
			continue
		}
		for mac, joined := range p.joined {
			since, listed := silent[mac]
			switch {
			case listed && since <= silenceLimit:
				joined.asked = false
				p.joined[mac] = joined
			case listed && !joined.asked && d.ask(p, mac):
				joined.asked = true
				p.joined[mac] = joined
			default: // one the kernel no longer lists is gone too
				d.turnOut(p, mac, dot11.ReasonInactive)
			}
		}
	}
}

func (d *Desk) ask(p *post, mac string) bool {
	address, err := net.ParseMAC(mac)
	if err == nil {
		err = p.Radio.Ask(address)
	}
	if err != nil {
		logging.Debugf("Wi-Fi: %s could not ask for %s: %v", p.Device, mac, err)
	}
	return err == nil
}

func (p *post) freeID() uint16 {
	used := make(map[uint16]bool, len(p.joined))
	for _, joined := range p.joined {
		used[joined.id] = true
	}
	id := uint16(1)
	for used[id] {
		id++
	}
	return id
}

func oldest[V any](entries map[string]V, since func(V) time.Time) string {
	var first string
	var when time.Time
	for key, value := range entries {
		if at := since(value); first == "" || at.Before(when) {
			first, when = key, at
		}
	}
	return first
}

// quality is the usual reading of a signal: none at -100 dBm, full at -50.
func quality(dBm int) int {
	const none, perDB, full = -100, 2, 100
	return min(max((dBm-none)*perDB, 0), full)
}
