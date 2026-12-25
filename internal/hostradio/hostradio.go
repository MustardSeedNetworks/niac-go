// SPDX-License-Identifier: BUSL-1.1

// Package hostradio puts a simulated access point on one of the host's Wi-Fi
// radios and gives the radio back afterwards.
//
// The host's own wireless interface is never changed. NIAC adds an interface
// of its own to the radio and only takes the host's down meanwhile, because a
// radio cannot serve both. The kernel removes NIAC's interface when the
// process ends, however it ends, so after a crash the one thing left to undo
// is the link that was taken down; the [Ledger] remembers it.
package hostradio

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Errors a caller tells apart to say what the operator can do.
var (
	// ErrUnsupported means this operating system offers no way to be an
	// access point.
	ErrUnsupported = errors.New("simulated radios need Linux")
	// ErrNotWireless means the interface does not exist or is not Wi-Fi.
	ErrNotWireless = errors.New("not a Wi-Fi interface of this host")
	// ErrInUse means the host itself is using the radio.
	ErrInUse = errors.New("the host is using this radio")
	// ErrNoAccessPoint means the radio or its driver cannot be an access point.
	ErrNoAccessPoint = errors.New("this radio cannot be an access point")
	// ErrChannelRefused means the radio may not transmit on the channel.
	ErrChannelRefused = errors.New("this radio may not transmit on the channel")
	// ErrOwnSignOn means the driver signs clients on by itself, so NIAC cannot
	// say who joins or list them.
	ErrOwnSignOn = errors.New("the driver of this radio signs clients on by itself")
	// ErrTakenOver means another program took NIAC's interface for its own use.
	ErrTakenOver = errors.New("another program took over the simulated access point")
	// ErrNotApart means that the host and the clients are not kept apart any
	// more. What does it is named after it.
	ErrNotApart = errors.New("another program removed or replaced what keeps this host and Wi-Fi clients apart")
	// ErrSwitchedOff means rfkill, a key or a hardware switch holds the radio off.
	ErrSwitchedOff = errors.New("this radio is switched off")
)

// commandWait bounds each change to a radio, so a driver that stops answering
// cannot hold up a start or a stop.
const commandWait = 10 * time.Second

// AccessPoint is one simulated radio on air.
type AccessPoint struct {
	// Host is the host's wireless interface whose radio carries it.
	Host         string
	SSID         string
	BSSID        net.HardwareAddr
	FrequencyMHz uint32
	TxPowerDBM   int
	// BeaconHead and BeaconTail are the beacon around the traffic map.
	BeaconHead, BeaconTail []byte
	BeaconInterval         uint32
	// GroupKey is for what goes to all clients, empty on an open network.
	GroupKey []byte
}

// Frame is one management frame received from a client, or, without data, word
// of a sender that is not signed on.
type Frame struct {
	Data      []byte
	SignalDBM int
	// Stranger sent traffic without being signed on.
	Stranger net.HardwareAddr
}

// Client is what the kernel has to know of a client that joined.
type Client struct {
	MAC                        net.HardwareAddr
	ID                         uint16
	Capability, ListenInterval uint16
	Rates                      []byte
	// Waiting keeps everything but the handshake back until [Running.Trust].
	Waiting bool
}

// Link names a host interface NIAC took down. The index is part of it: an
// adapter plugged in again has a new one, and its own state.
type Link struct {
	Name  string `json:"name"`
	Index int    `json:"index"`
}

// Ledger remembers the links that are down because of NIAC, across a crash.
type Ledger interface {
	Lowered(link Link) error
	Raised(link Link) error
}

// wireless is one interface of a radio, as the kernel lists it.
type wireless struct {
	Link

	radio       uint32
	monitor     bool
	accessPoint bool
	up          bool
	// network is set while the interface is joined to, or serving, a network.
	network bool
	// address is one the host is reachable at, empty without one.
	address string
}

// kernel is what the package asks of the operating system, so the order of the
// steps can be tested without a radio.
type kernel interface {
	interfaces(ctx context.Context) ([]wireless, error)
	setUp(link Link, up bool) error
	// serve adds an interface to the radio and starts the access point on it.
	serve(ctx context.Context, radio uint32, ap AccessPoint) (serving, error)
	// powerPerInterface reports whether the radio's driver can limit the power
	// of one interface and leave the others alone.
	powerPerInterface(ctx context.Context, radio uint32) (bool, error)
}

// carrier is the way of the joined clients' traffic, as Ethernet frames.
type carrier interface {
	receiveTraffic(buffer []byte) (int, error)
	sendTraffic(frame []byte) error
}

// hold is on the interface NIAC added, and keeps it apart from the host.
type hold interface {
	link() Link
	apart(ctx context.Context) error
	disturbed() error
	remove(ctx context.Context) error
}

// serving is a started access point and the interface NIAC added for it.
type serving interface {
	carrier
	hold
	limitPower(ctx context.Context, dBm int) error
	receive() (Frame, error)
	send(ctx context.Context, frame []byte, once bool) error
	admit(ctx context.Context, client Client) error
	trust(ctx context.Context, mac net.HardwareAddr, key []byte) error
	dismiss(ctx context.Context, mac net.HardwareAddr) error
	ask(ctx context.Context, mac net.HardwareAddr) error
	silent(ctx context.Context) (map[string]time.Duration, error)
}

// Running is an access point on air.
type Running struct {
	kernel  kernel
	serving serving
	// takeDown runs once and answers the same afterwards.
	takeDown func() error
}

// Check reports why host cannot carry an access point, or nil when it can.
func Check(ctx context.Context, host string) error {
	return check(ctx, newKernel(), host)
}

// Start puts ap on air. When it fails the radio is as it was.
func Start(ctx context.Context, ap AccessPoint, ledger Ledger) (*Running, error) {
	return start(ctx, newKernel(), ap, ledger)
}

// Raise brings a link back up that an earlier run took down and never raised.
// One that is gone or up already needs nothing.
func Raise(ctx context.Context, link Link) error {
	return raise(ctx, newKernel(), link)
}

// Boot identifies the running system start, empty where there is none to tell.
// A link lowered before a reboot is not NIAC's to raise after it.
func Boot() string {
	id, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(id))
}

// Kept fails with [ErrTakenOver] when the access point is gone from its
// interface. A network manager that sees the new interface as one more client
// adapter does that within a moment, and the kernel tells nobody. It fails with
// [ErrNotApart] when the host and the clients can reach each other. With any
// other error neither is known.
func (r *Running) Kept(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, commandWait)
	defer cancel()
	present, err := r.kernel.interfaces(ctx)
	if err != nil {
		return err
	}
	for _, candidate := range present {
		if candidate.Link == r.serving.link() && candidate.accessPoint && candidate.network {
			return r.serving.apart(ctx)
		}
	}
	return ErrTakenOver
}

// Disturbed waits until a program changes the queues or filters of the access
// point, a moment before the change is made. It fails once that is closed.
func (r *Running) Disturbed() error { return r.serving.disturbed() }

// Receive waits for the next frame. It fails once the access point is closed.
func (r *Running) Receive() (Frame, error) { return r.serving.receive() }

// Send sends a frame to a client, again until it is acknowledged.
func (r *Running) Send(frame []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	return r.serving.send(ctx, frame, false)
}

// SendOnce sends a frame that nobody has to acknowledge.
func (r *Running) SendOnce(frame []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	return r.serving.send(ctx, frame, true)
}

// ReceiveTraffic waits for the next Ethernet frame of a joined client. It fails
// once the access point is closed, unplugged or taken over.
func (r *Running) ReceiveTraffic(buffer []byte) (int, error) { return r.serving.receiveTraffic(buffer) }

// SendTraffic sends an Ethernet frame to the joined clients, to one or, with a
// group address, to all. One nobody has room for is lost, as on any network.
func (r *Running) SendTraffic(frame []byte) error { return r.serving.sendTraffic(frame) }

// Admit makes the kernel accept a client as joined, and carry its traffic.
func (r *Running) Admit(client Client) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	return r.serving.admit(ctx, client)
}

// Trust gives the kernel the key of a client that proved it knows the
// passphrase, and lets its traffic through.
func (r *Running) Trust(mac net.HardwareAddr, key []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	return r.serving.trust(ctx, mac, key)
}

// Dismiss makes the kernel forget a client. One it does not know is no error.
func (r *Running) Dismiss(mac net.HardwareAddr) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	return r.serving.dismiss(ctx, mac)
}

// Ask sends a client an empty frame. One that is there acknowledges it, asleep
// or not, and [Running.Silent] counts that as heard.
func (r *Running) Ask(mac net.HardwareAddr) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	return r.serving.ask(ctx, mac)
}

// Silent is how long ago each joined client was last heard, by its address.
func (r *Running) Silent() (map[string]time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	return r.serving.silent(ctx)
}

// Close takes the access point off the air and gives the radio back. Closing
// it again does nothing.
func (r *Running) Close() error { return r.takeDown() }

func start(ctx context.Context, k kernel, ap AccessPoint, ledger Ledger) (*Running, error) {
	ctx, cancel := context.WithTimeout(ctx, commandWait)
	defer cancel()
	host, err := usable(ctx, k, ap.Host)
	if err != nil {
		return nil, err
	}
	if host.up {
		// The note goes first: a crash between the two must leave a link that is
		// noted and up, never one that is down and forgotten.
		if err = ledger.Lowered(host.Link); err != nil {
			return nil, fmt.Errorf("remember the state of %s: %w", host.Name, err)
		}
		if err = k.setUp(host.Link, false); err != nil {
			return nil, errors.Join(fmt.Errorf("take %s down: %w", host.Name, err), giveBack(k, ledger, host))
		}
	}
	onAir, err := k.serve(ctx, host.radio, ap)
	if err != nil {
		return nil, errors.Join(err, giveBack(k, ledger, host))
	}
	limitPower(ctx, k, onAir, host, ap.TxPowerDBM)
	return &Running{kernel: k, serving: onAir, takeDown: sync.OnceValue(func() error {
		closing, done := context.WithTimeout(context.Background(), commandWait)
		defer done()
		return errors.Join(onAir.remove(closing), giveBack(k, ledger, host))
	})}, nil
}

// limitPower sets the authored transmit power where that touches NIAC's own
// interface only. Elsewhere the limit would fall on the whole radio and stay
// after the access point is gone, so the radio keeps its own power.
func limitPower(ctx context.Context, k kernel, onAir serving, host wireless, dBm int) {
	alone, err := k.powerPerInterface(ctx, host.radio)
	switch {
	case err != nil:
	case !alone:
		err = errors.New("its driver sets the power of the whole radio only")
	default:
		err = onAir.limitPower(ctx, dBm)
	}
	if err != nil {
		logging.Warningf("%s sends at its own power, not at the authored %d dBm: %v", host.Name, dBm, err)
	}
}

func check(ctx context.Context, k kernel, host string) error {
	ctx, cancel := context.WithTimeout(ctx, commandWait)
	defer cancel()
	_, err := usable(ctx, k, host)
	return err
}

// giveBack raises a link that was up before, and forgets it only once it is.
// A radio switched off meanwhile would be down without NIAC too.
func giveBack(k kernel, ledger Ledger, host wireless) error {
	if !host.up {
		return nil
	}
	if err := k.setUp(host.Link, true); err != nil && !errors.Is(err, ErrSwitchedOff) {
		return fmt.Errorf("bring %s up again: %w", host.Name, err)
	}
	return ledger.Raised(host.Link)
}

func raise(ctx context.Context, k kernel, link Link) error {
	ctx, cancel := context.WithTimeout(ctx, commandWait)
	defer cancel()
	present, err := k.interfaces(ctx)
	if err != nil {
		return err
	}
	for _, candidate := range present {
		if candidate.Link == link && !candidate.up {
			if err = k.setUp(link, true); errors.Is(err, ErrSwitchedOff) {
				return nil
			}
			return err
		}
	}
	return nil
}

// usable finds the host's interface and makes sure nothing would be cut off:
// neither it nor another interface of the same radio may be in use.
func usable(ctx context.Context, k kernel, name string) (wireless, error) {
	present, err := k.interfaces(ctx)
	if err != nil {
		return wireless{}, err
	}
	var host *wireless
	for index := range present {
		if present[index].Name == name {
			host = &present[index]
		}
	}
	if host == nil {
		return wireless{}, ErrNotWireless
	}
	for _, other := range present {
		if other.radio != host.radio {
			continue
		}
		switch {
		case other.network:
			return wireless{}, fmt.Errorf("%w: %s is connected to a network", ErrInUse, other.Name)
		case other.address != "":
			return wireless{}, fmt.Errorf("%w: %s has the address %s", ErrInUse, other.Name, other.address)
		case other.monitor && other.up:
			return wireless{}, fmt.Errorf("%w: %s is listening on it", ErrInUse, other.Name)
		case other.up && other.Name != name:
			return wireless{}, fmt.Errorf("%w: %s is up on it", ErrInUse, other.Name)
		}
	}
	return *host, nil
}
