// Package capture provides network packet capture and injection functionality
package capture

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcap"
)

// Capture engine constants.
const (
	snapshotLength    = 1600     // pcap snapshot length in bytes
	captureBufferSize = 16 << 20 // 16 MiB kernel ring buffer
	captureTimeoutMs  = 100      // capture timeout for responsive shutdown
	// reopenInterval spaces attempts to reopen a handle whose reads fail, so a
	// dead descriptor neither spins the reader nor floods the log.
	reopenInterval = time.Second
	// linkCheckInterval is how often the reader samples the interface's
	// state for a link that dropped and came back.
	linkCheckInterval = time.Second
	debugLevelVerbose = 3 // debug level for verbose packet logging
	macAddressSize    = 6 // MAC/hardware address size in bytes
	ipv4AddressSize   = 4 // IPv4 protocol address size in bytes
)

// ErrNoMACAddressFound is returned when an interface has no MAC address.
var ErrNoMACAddressFound = errors.New("no MAC address found for interface")

// packetHandle is the part of *pcap.Handle that Engine uses. Naming the subset
// lets the tests assert the frames Engine emits and the filter it installs
// against a substitute handle — a raw socket needs CAP_NET_RAW, which no CI
// runner grants, so without this seam none of that behaviour is covered.
type packetHandle interface {
	gopacket.PacketDataSource

	WritePacketData(data []byte) error
	SetBPFFilter(expr string) error
	LinkType() layers.LinkType
	Stats() (*pcap.Stats, error)
	Close()
}

// ErrEngineClosed is returned by Stats after the engine has been closed.
// Simulation teardown closes the engine while the stats surfaces are still
// being polled, so this is an expected outcome, not a failure.
var ErrEngineClosed = errors.New("capture engine is closed")

// Engine handles packet capture and injection.
type Engine struct {
	interfaceName string
	// handleMu guards handle, which reopen replaces when the old descriptor
	// stops working. Lock order: statsMu, then handleMu.
	handleMu sync.RWMutex
	handle   packetHandle
	// open opens a fresh handle on interfaceName. A nil value means
	// openImmediate, which is what every production path uses.
	open       func(name string) (packetHandle, error)
	lastReopen time.Time

	// The reader samples the interface once per linkCheckInterval: a link
	// that went down, or an interface that came back with a new index, gets
	// a fresh handle when it is up again (see watchLink). Only the reader
	// touches these.
	lastLinkCheck time.Time
	linkIndex     int
	linkWasDown   bool
	debugLevel    int
	activeFilter  string
	filterMu      sync.RWMutex

	// statsMu serialises Stats against Close. gopacket's pcap_stats passes
	// the raw handle pointer to C without checking it, and Close nils that
	// pointer, so a stats read racing a shutdown would call into libpcap
	// with NULL. Every read surface polls Stats, and simulation teardown
	// closes the engine while they are still live.
	statsMu sync.Mutex
	closed  bool
	// warnedDrops is the highest total loss already reported, so a polled
	// Stats warns once per increase instead of once per call.
	warnedDrops uint64

	// lookupInterface resolves interfaceName to its OS interface. A nil value
	// means net.InterfaceByName, which is what every production path uses.
	lookupInterface func(name string) (*net.Interface, error)
}

// New creates a new capture engine.
func New(interfaceName string, debugLevel int) (*Engine, error) {
	handle, err := openImmediate(interfaceName)
	if err != nil {
		return nil, err
	}

	return &Engine{
		interfaceName: interfaceName,
		handle:        handle,
		debugLevel:    debugLevel,
	}, nil
}

// openImmediate opens the interface in promiscuous, immediate mode.
//
// Immediate mode is essential for a simulator: without it, libpcap holds
// captured frames in the kernel buffer until it fills or the read timeout
// expires, adding up to captureTimeoutMs of latency to every request on a
// quiet link. That turns a 30k-OID SNMP walk into a slow, timing-out crawl.
// Immediate mode delivers each frame as it arrives while the read timeout
// still bounds shutdown responsiveness.
//
// Falls back to OpenLive if the platform's libpcap cannot honor the inactive
// handle builder, so behavior degrades to correct-but-slower rather than
// failing to start.
func openImmediate(interfaceName string) (*pcap.Handle, error) {
	inactive, err := pcap.NewInactiveHandle(interfaceName)
	if err != nil {
		return openLiveFallback(interfaceName)
	}
	defer inactive.CleanUp()

	// Any failure to configure the inactive handle degrades to the legacy
	// buffered open so the simulator still starts (correct but slower).
	configure := []func() error{
		func() error { return inactive.SetSnapLen(snapshotLength) },
		func() error { return inactive.SetPromisc(true) },
		func() error { return inactive.SetTimeout(captureTimeoutMs * time.Millisecond) },
		func() error { return inactive.SetImmediateMode(true) },
		// A CyberScope discovery walks every device concurrently — hundreds of
		// GETNEXT round-trips per big switch/router arriving in bursts. The
		// default kernel ring is small enough that a burst overflows it and
		// drops frames the reader never sees, which stalls a big-device walk
		// mid-stream (it times out with "no SNMP details") while a tiny AP's
		// short walk survives. A generous ring absorbs the burst.
		func() error { return inactive.SetBufferSize(captureBufferSize) },
	}
	for _, apply := range configure {
		if applyErr := apply(); applyErr != nil {
			return openLiveFallback(interfaceName)
		}
	}

	handle, err := inactive.Activate()
	if err != nil {
		return openLiveFallback(interfaceName)
	}

	return handle, nil
}

// openLiveFallback opens the interface with the legacy buffered API.
func openLiveFallback(interfaceName string) (*pcap.Handle, error) {
	handle, err := pcap.OpenLive(
		interfaceName,
		snapshotLength,
		true,
		captureTimeoutMs*time.Millisecond,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to open interface %s: %w", interfaceName, err)
	}

	return handle, nil
}

// Close closes the capture engine.
func (e *Engine) Close() {
	e.statsMu.Lock()
	defer e.statsMu.Unlock()

	e.closed = true

	e.handleMu.Lock()
	defer e.handleMu.Unlock()
	if e.handle != nil {
		e.handle.Close()
	}
}

// watchLink reopens the handle once the interface is up again after its link
// dropped or it was re-created. On macOS a BPF descriptor opened before a link
// drop can go on returning nothing but read timeouts after the link returns,
// so a read error alone does not catch it. It runs on the reader goroutine.
func (e *Engine) watchLink() {
	now := time.Now()
	if now.Sub(e.lastLinkCheck) < linkCheckInterval {
		return
	}
	e.lastLinkCheck = now

	lookup := e.lookupInterface
	if lookup == nil {
		lookup = net.InterfaceByName
	}
	iface, err := lookup(e.interfaceName)
	if err != nil || iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagRunning == 0 {
		if !e.linkWasDown {
			slog.Default().Warn("Capture interface link is down", "interface", e.interfaceName)
		}
		e.linkWasDown = true
		return
	}
	recreated := e.linkIndex != 0 && iface.Index != e.linkIndex
	if (e.linkWasDown || recreated) && !e.reopen() {
		return
	}
	e.linkWasDown = false
	e.linkIndex = iface.Index
}

// currentHandle is the handle in use now. Only the reader may use it outside
// the lock: reopen runs on the reader's own goroutine, so the handle cannot
// be closed under it. Every other caller goes through withHandle.
func (e *Engine) currentHandle() packetHandle {
	e.handleMu.RLock()
	defer e.handleMu.RUnlock()

	return e.handle
}

// withHandle runs use on the current handle while holding it against reopen,
// which would otherwise close it mid-call: libpcap does not survive a write
// or stats read on a closed handle.
func withHandle[T any](e *Engine, use func(packetHandle) T) T {
	e.handleMu.RLock()
	defer e.handleMu.RUnlock()

	return use(e.handle)
}

// reopen replaces a handle whose reads fail with a fresh one on the same
// interface, at most once per reopenInterval. A BPF descriptor on macOS can
// stop delivering for good when the link drops and comes back -- a tester
// renegotiating, a cable reseated, a Thunderbolt adapter waking -- while the
// interface itself returns under the same name. Without this the session
// keeps "running" and never sees another frame. It reports whether a new
// handle is in place.
func (e *Engine) reopen() bool {
	e.statsMu.Lock()
	defer e.statsMu.Unlock()
	if e.closed || time.Since(e.lastReopen) < reopenInterval {
		return false
	}
	e.lastReopen = time.Now()

	open := e.open
	if open == nil {
		open = func(name string) (packetHandle, error) { return openImmediate(name) }
	}
	fresh, err := open(e.interfaceName)
	if err != nil {
		return false
	}
	if filter := e.Filter(); filter != "" {
		if err = fresh.SetBPFFilter(filter); err != nil {
			fresh.Close()
			return false
		}
	}

	e.handleMu.Lock()
	stale := e.handle
	e.handle = fresh
	e.handleMu.Unlock()
	stale.Close()
	slog.Default().Warn("Reopened packet capture after its reads failed", "interface", e.interfaceName)

	return true
}

// SendPacket sends a raw packet on the interface.
func (e *Engine) SendPacket(packet []byte) error {
	err := withHandle(e, func(h packetHandle) error { return h.WritePacketData(packet) })
	if err != nil {
		return fmt.Errorf("failed to send packet: %w", err)
	}

	if e.debugLevel >= debugLevelVerbose {
		logger := slog.Default()
		logger.Debug("Sent packet", "bytes", len(packet))
	}

	return nil
}

// SendEthernet sends an Ethernet frame.
func (e *Engine) SendEthernet(dstMAC, srcMAC []byte, etherType uint16, payload []byte) error {
	// Build Ethernet layer
	eth := &layers.Ethernet{
		SrcMAC:       srcMAC,
		DstMAC:       dstMAC,
		EthernetType: layers.EthernetType(etherType),
	}

	// Serialize packet
	buf := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{
		FixLengths:       true,
		ComputeChecksums: true,
	}

	err := gopacket.SerializeLayers(buf, opts, eth, gopacket.Payload(payload))
	if err != nil {
		return fmt.Errorf("failed to serialize packet: %w", err)
	}

	return e.SendPacket(buf.Bytes())
}

// ReadPacket reads a single packet from the interface
// Returns the packet data or nil on timeout/error
// Timeouts are not treated as errors to allow responsive shutdown. Any other
// failure reopens the handle (see reopen) and is returned, so the caller can
// report the outage; while reopening keeps failing, each call waits out the
// reopen interval rather than spinning on a dead descriptor.
func (e *Engine) ReadPacket(buffer []byte) ([]byte, error) {
	e.watchLink()
	data, _, err := e.currentHandle().ReadPacketData()
	if err != nil {
		// Timeout is expected and allows responsive shutdown
		if errors.Is(err, pcap.NextErrorTimeoutExpired) {
			return nil, nil
		}
		if !e.reopen() {
			time.Sleep(captureTimeoutMs * time.Millisecond)
		}

		return nil, fmt.Errorf("failed to read packet data on %s: %w", e.interfaceName, err)
	}

	// Copy to provided buffer if it fits, otherwise return the data directly
	if len(data) <= len(buffer) {
		copy(buffer, data)

		return buffer[:len(data)], nil
	}

	return data, nil
}

// StartCapture starts capturing packets and calls handler for each packet.
// Blocks until the underlying handle is closed (e.g. via Engine.Close).
func (e *Engine) StartCapture(handler func(gopacket.Packet)) error {
	return e.StartCaptureContext(context.Background(), handler)
}

// StartCaptureContext is the cancellable form of StartCapture. When ctx is
// cancelled, the loop exits at the next packet boundary or after captureTimeoutMs
// of idle time (because pcap.Handle was opened with that timeout).
func (e *Engine) StartCaptureContext(ctx context.Context, handler func(gopacket.Packet)) error {
	handle := e.currentHandle()
	packetSource := gopacket.NewPacketSource(handle, handle.LinkType())

	if e.debugLevel >= 1 {
		slog.Default().InfoContext(ctx, "Started packet capture", "interface", e.interfaceName)
	}

	packets := packetSource.Packets()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case packet, ok := <-packets:
			if !ok {
				return nil
			}
			handler(packet)
		}
	}
}

// LinkType is the interface's link-layer header type, which a decoder needs:
// not every interface frames its packets as Ethernet.
func (e *Engine) LinkType() layers.LinkType {
	return withHandle(e, packetHandle.LinkType)
}

// SetFilter sets a BPF filter on the capture.
func (e *Engine) SetFilter(filter string) error {
	if err := withHandle(e, func(h packetHandle) error { return h.SetBPFFilter(filter) }); err != nil {
		return fmt.Errorf("failed to set BPF filter: %w", err)
	}

	e.filterMu.Lock()
	e.activeFilter = filter
	e.filterMu.Unlock()

	return nil
}

// Filter returns the currently active BPF filter expression.
func (e *Engine) Filter() string {
	e.filterMu.RLock()
	defer e.filterMu.RUnlock()

	return e.activeFilter
}

// Stats is a snapshot of the libpcap ring counters. The pcap types stay
// inside this package so every caller can read a drop count without linking
// cgo, and the counts are unsigned because a caller comparing them against
// delivered-packet totals should never have to reason about -1.
type Stats struct {
	PacketsReceived  uint64
	PacketsDropped   uint64
	PacketsIfDropped uint64
}

// Stats returns the link-layer capture counters. PacketsDropped is what the
// kernel ring discarded and PacketsIfDropped what the interface itself did;
// either being non-zero means the frames the product counted are an
// undercount, so Stats warns once per increase rather than letting a lossy
// capture read as complete.
func (e *Engine) Stats() (Stats, error) {
	e.statsMu.Lock()
	defer e.statsMu.Unlock()

	if e.closed {
		return Stats{}, ErrEngineClosed
	}

	e.handleMu.RLock()
	raw, err := e.handle.Stats()
	e.handleMu.RUnlock()
	if err != nil {
		return Stats{}, fmt.Errorf("failed to get stats: %w", err)
	}

	stats := Stats{
		PacketsReceived:  toCounter(raw.PacketsReceived),
		PacketsDropped:   toCounter(raw.PacketsDropped),
		PacketsIfDropped: toCounter(raw.PacketsIfDropped),
	}
	e.warnOnNewDrops(stats)

	return stats, nil
}

// toCounter widens libpcap's counters, which gopacket declares as int over an
// unsigned C u_int. The negative branch cannot come from libpcap; it is the
// conversion guard a signed-to-unsigned widening needs, and zero is the only
// honest answer for a count that cannot be represented.
func toCounter(v int) uint64 {
	if v < 0 {
		return 0
	}

	return uint64(v)
}

// warnOnNewDrops logs each time the loss grows. Stats is polled by every
// read surface, so warning unconditionally on a non-zero count would put a
// line in the log per request; warning on an increase reports each new loss
// exactly once. Called with statsMu held.
func (e *Engine) warnOnNewDrops(stats Stats) {
	total := stats.PacketsDropped + stats.PacketsIfDropped
	if total <= e.warnedDrops {
		return
	}
	e.warnedDrops = total

	slog.Default().Warn("Capture dropped packets; reported counts are an undercount",
		"interface", e.interfaceName,
		"packetsReceived", stats.PacketsReceived,
		"packetsDropped", stats.PacketsDropped,
		"packetsIfDropped", stats.PacketsIfDropped,
	)
}

// SendARP sends an ARP packet.
func (e *Engine) SendARP(srcMAC, dstMAC []byte, srcIP, dstIP string, isRequest bool) error {
	operation := uint16(layers.ARPReply)
	if isRequest {
		operation = uint16(layers.ARPRequest)
	}

	srcIPBytes := net.ParseIP(srcIP).To4()
	if srcIPBytes == nil {
		return fmt.Errorf("invalid source IP address: %s", srcIP)
	}

	dstIPBytes := net.ParseIP(dstIP).To4()
	if dstIPBytes == nil {
		return fmt.Errorf("invalid destination IP address: %s", dstIP)
	}

	arp := &layers.ARP{
		AddrType:          layers.LinkTypeEthernet,
		Protocol:          layers.EthernetTypeIPv4,
		HwAddressSize:     macAddressSize,
		ProtAddressSize:   ipv4AddressSize,
		Operation:         operation,
		SourceHwAddress:   srcMAC,
		SourceProtAddress: srcIPBytes,
		DstHwAddress:      dstMAC,
		DstProtAddress:    dstIPBytes,
	}

	eth := &layers.Ethernet{
		SrcMAC:       srcMAC,
		DstMAC:       dstMAC,
		EthernetType: layers.EthernetTypeARP,
	}

	buf := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{
		FixLengths:       true,
		ComputeChecksums: true,
	}

	err := gopacket.SerializeLayers(buf, opts, eth, arp)
	if err != nil {
		return fmt.Errorf("failed to serialize ARP packet: %w", err)
	}

	return e.SendPacket(buf.Bytes())
}

// GetInterfaceMAC returns the MAC address of the interface.
func (e *Engine) GetInterfaceMAC() ([]byte, error) {
	lookup := e.lookupInterface
	if lookup == nil {
		lookup = net.InterfaceByName
	}

	iface, err := lookup(e.interfaceName)
	if err != nil {
		return nil, fmt.Errorf("lookup interface %s: %w", e.interfaceName, err)
	}

	if len(iface.HardwareAddr) != macAddressSize {
		return nil, fmt.Errorf("%w: %s", ErrNoMACAddressFound, e.interfaceName)
	}

	return iface.HardwareAddr, nil
}

// RateLimiter controls packet sending rate.
type RateLimiter struct {
	packetsPerSecond int
	ticker           *time.Ticker
	tokens           chan struct{}
	done             chan struct{} // Signals goroutine to stop
	wg               sync.WaitGroup
	stopped          atomic.Uint32 // Atomic flag for idempotent Stop()
}

// NewRateLimiter creates a rate limiter.
// If packetsPerSecond is <= 0, it defaults to 1 to prevent panics.
func NewRateLimiter(packetsPerSecond int) *RateLimiter {
	if packetsPerSecond <= 0 {
		packetsPerSecond = 1
	}
	rl := &RateLimiter{
		packetsPerSecond: packetsPerSecond,
		tokens:           make(chan struct{}, packetsPerSecond),
		done:             make(chan struct{}),
	}

	// Fill token bucket initially
	for range packetsPerSecond {
		rl.tokens <- struct{}{}
	}

	// Refill tokens periodically with proper cleanup
	rl.ticker = time.NewTicker(time.Second / time.Duration(packetsPerSecond))
	rl.wg.Go(func() {
		for {
			select {
			case <-rl.ticker.C:
				select {
				case rl.tokens <- struct{}{}:
				default:
					// Bucket full
				}
			case <-rl.done:
				return // Clean exit
			}
		}
	})

	return rl
}

// Wait blocks until a token is available.
func (rl *RateLimiter) Wait() {
	<-rl.tokens
}

// Stop stops the rate limiter and cleans up goroutine
// This method is idempotent and safe to call multiple times.
func (rl *RateLimiter) Stop() {
	if rl.stopped.CompareAndSwap(0, 1) {
		rl.ticker.Stop()
		close(rl.done)
		rl.wg.Wait() // Wait for goroutine to fully exit
	}
}
