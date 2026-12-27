package protocols

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
	"github.com/MustardSeedNetworks/niac-go/internal/virtualtcp"
)

const (
	tcpSessionSegmentLimit   = 1200
	tcpMaxSessions           = 256
	tcpSessionIdleTimeout    = 5 * time.Minute
	tcpSessionFinishTimeout  = 10 * time.Second
	tcpSessionCleanup        = time.Minute
	tcpSessionRetransmitTime = 500 * time.Millisecond
	tcpSessionMaxRetransmits = 4

	// The segment size of a client that names none (RFC 9293 section 3.7.1).
	tcpDefaultMSSv4 = 536
	tcpDefaultMSSv6 = 1220
)

// tcpService answers one connection and returns when it is done with it.
type tcpService func(net.Conn)

// tcpSessionTable carries byte streams between clients on the wire and services
// written against net.Conn, over IPv4 and IPv6. Each table has its own places,
// so the clients of one service cannot take those of another.
type tcpSessionTable struct {
	stack    *Stack
	mu       sync.Mutex
	sessions map[string]*tcpSession
	now      func() time.Time
}

type tcpSession struct {
	mu                          sync.Mutex
	key                         string
	device                      *config.Device
	serve                       tcpService
	connection                  *virtualtcp.PacketConn
	sourceIP, destinationIP     net.IP
	identity                    replyEthernetIdentity
	sourcePort, destinationPort layers.TCPPort
	clientISN                   uint32
	clientNext, serverNext      uint32
	// segmentLimit is the most one segment to the client carries. The client
	// takes clientWindow bytes after serverAcknowledged; windowMoved is signaled
	// when either changes.
	segmentLimit          int
	serverAcknowledged    uint32
	clientWindow          uint32
	windowMoved           chan struct{}
	established           bool
	lastActivity          time.Time
	unacknowledged        []tcpOutboundSegment
	retransmitTimer       *time.Timer
	serverFINPending      bool
	serverFIN             bool
	serverFINAt           time.Time
	serverFINAcknowledged bool
	clientFIN             bool
	closed                bool
}

type tcpOutboundSegment struct {
	frame   []byte
	end     uint32
	retries int
}

func newTCPSessionTable(stack *Stack) *tcpSessionTable {
	return &tcpSessionTable{stack: stack, sessions: make(map[string]*tcpSession), now: time.Now}
}

// handle takes one segment to a port that device serves. service is asked for
// the server when a connection opens; an error refuses the connection.
func (t *tcpSessionTable) handle(
	packet *Packet, flow tcpFlow, tcp *layers.TCP, device *config.Device, service func() (tcpService, error),
) {
	key := tcpSessionKey(flow, tcp, packet.VLAN)
	if tcp.SYN && !tcp.ACK {
		t.openSession(key, packet, flow, tcp, device, service)
		return
	}
	session := t.session(key)
	switch {
	case session == nil:
		t.stack.reset(packet, flow, tcp, device)
	case tcp.RST:
		t.closeSession(key)
	default:
		t.acceptSegment(session, tcp)
	}
}

func (t *tcpSessionTable) openSession(
	key string,
	packet *Packet,
	flow tcpFlow,
	tcp *layers.TCP,
	device *config.Device,
	service func() (tcpService, error),
) {
	if existing := t.retransmittableSession(key, tcp.Seq); existing != nil {
		t.retransmitOldest(existing)
		return
	}
	reserved, atCapacity := t.reserveSession(key)
	if !reserved {
		if atCapacity {
			t.stack.reset(packet, flow, tcp, device)
		}
		return
	}
	serve, err := service()
	if err != nil {
		slog.Error("TCP service could not start", "device", device.Name, "port", int(tcp.DstPort), "error", err)
		t.releaseReservation(key)
		t.stack.reset(packet, flow, tcp, device)
		return
	}
	identity, ok := t.stack.replyEthernet(packet, device)
	if !ok {
		t.releaseReservation(key)
		return
	}
	identity.source, identity.destination = cloneMAC(identity.source), cloneMAC(identity.destination)
	session := &tcpSession{
		key: key, device: device, serve: serve, identity: identity,
		sourceIP: append(net.IP(nil), flow.server...), destinationIP: append(net.IP(nil), flow.client...),
		sourcePort: tcp.DstPort, destinationPort: tcp.SrcPort,
		clientISN: tcp.Seq, clientNext: tcp.Seq + 1, serverNext: tcpInitialSeq,
		segmentLimit: min(clientMSS(flow, tcp), tcpSessionSegmentLimit), serverAcknowledged: tcpInitialSeq,
		clientWindow: uint32(tcp.Window), windowMoved: make(chan struct{}, 1), lastActivity: t.now(),
	}
	session.connection = virtualtcp.NewPacketConn(
		net.JoinHostPort(flow.server.String(), strconv.Itoa(int(tcp.DstPort))),
		net.JoinHostPort(flow.client.String(), strconv.Itoa(int(tcp.SrcPort))),
		func(ctx context.Context, payload []byte) error { return t.emitPayload(ctx, session, payload) },
	)
	t.mu.Lock()
	t.sessions[key] = session
	t.mu.Unlock()
	_ = t.sendSegment(session, nil, true, false)
}

// clientMSS is the segment size the client's SYN asks for.
func clientMSS(flow tcpFlow, tcp *layers.TCP) int {
	for _, option := range tcp.Options {
		if option.OptionType == layers.TCPOptionKindMSS && len(option.OptionData) == 2 {
			if size := int(binary.BigEndian.Uint16(option.OptionData)); size > 0 {
				return size
			}
		}
	}
	if flow.client.To4() == nil {
		return tcpDefaultMSSv6
	}
	return tcpDefaultMSSv4
}

// retransmittableSession is the live session that a repeated SYN belongs to. A
// SYN that opens another connection on the same ports ends the earlier one,
// whose client is gone.
func (t *tcpSessionTable) retransmittableSession(key string, clientISN uint32) *tcpSession {
	t.mu.Lock()
	session := t.sessions[key]
	if session == nil {
		t.mu.Unlock()
		return nil
	}
	session.mu.Lock()
	current := session.clientISN == clientISN && !session.expired(t.now())
	session.mu.Unlock()
	if current {
		t.mu.Unlock()
		return session
	}
	delete(t.sessions, key)
	t.mu.Unlock()
	t.close(session)
	return nil
}

func (t *tcpSessionTable) acceptSegment(session *tcpSession, tcp *layers.TCP) {
	if tcp.ACK {
		if t.acknowledge(session, tcp.Ack, tcp.Window) {
			t.closeSessionIfCurrent(session.key, session)
			return
		}
	}
	session.mu.Lock()
	session.lastActivity = t.now()
	startServer := !session.established && tcp.ACK && tcp.Ack == session.serverNext
	if startServer {
		session.established = true
	}
	expectedSequence := session.clientNext
	payloadAccepted := len(tcp.Payload) > 0 && tcp.Seq == session.clientNext
	var deliverErr error
	if payloadAccepted {
		// What finds no room is not acknowledged, so the client sends it again.
		deliverErr = session.connection.Deliver(tcp.Payload)
		payloadAccepted = deliverErr == nil
	}
	if payloadAccepted {
		session.clientNext += safeconv.Uint32(len(tcp.Payload))
	}
	finAccepted := tcp.FIN && (payloadAccepted || len(tcp.Payload) == 0 && tcp.Seq == expectedSequence)
	if finAccepted {
		session.clientNext++
		session.clientFIN = true
	}
	session.mu.Unlock()
	if startServer {
		go t.serve(session)
	}
	if deliverErr != nil && !errors.Is(deliverErr, virtualtcp.ErrReceiveBufferFull) {
		t.closeSession(session.key)
		return
	}
	if len(tcp.Payload) > 0 || tcp.FIN {
		_ = t.sendSegment(session, nil, false, false)
	}
	if finAccepted {
		session.connection.FinishInbound()
		if t.sessionFinished(session) {
			t.closeSessionIfCurrent(session.key, session)
		}
	}
}

// serve runs the service of one connection. A panic in it ends that connection
// alone, as one in the packet path costs that packet alone.
func (t *tcpSessionTable) serve(session *tcpSession) {
	defer t.finishServer(session)
	defer func() {
		if cause := recover(); cause != nil {
			slog.Error("TCP service failed; its connection is closed", "device", session.device.Name,
				"port", int(session.sourcePort), "cause", cause, "stack", string(debug.Stack()))
		}
	}()
	session.serve(session.connection)
}

func (t *tcpSessionTable) sessionFinished(session *tcpSession) bool {
	session.mu.Lock()
	defer session.mu.Unlock()
	return session.clientFIN && session.serverFINAcknowledged
}

func (t *tcpSessionTable) finishServer(session *tcpSession) {
	session.mu.Lock()
	if session.closed || session.serverFIN || session.serverFINPending {
		session.mu.Unlock()
		return
	}
	session.serverFINPending = true
	session.mu.Unlock()
	err := t.sendSegment(session, nil, false, true)
	session.mu.Lock()
	session.serverFINPending = false
	session.serverFIN, session.serverFINAt = err == nil, t.now()
	if session.serverFIN && len(session.unacknowledged) == 0 {
		session.serverFINAcknowledged = true
	}
	finished := session.clientFIN && session.serverFINAcknowledged
	session.mu.Unlock()
	if err != nil || finished {
		t.closeSessionIfCurrent(session.key, session)
	}
}

func (t *tcpSessionTable) reserveSession(key string) (bool, bool) {
	t.mu.Lock()
	expired := t.removeExpiredLocked(t.now())
	if _, exists := t.sessions[key]; exists {
		t.mu.Unlock()
		t.closeAll(expired)
		return false, false
	}
	if len(t.sessions) >= tcpMaxSessions {
		t.mu.Unlock()
		t.closeAll(expired)
		return false, true
	}
	t.sessions[key] = nil
	t.mu.Unlock()
	t.closeAll(expired)
	return true, false
}

func (t *tcpSessionTable) releaseReservation(key string) {
	t.mu.Lock()
	if t.sessions[key] == nil {
		delete(t.sessions, key)
	}
	t.mu.Unlock()
}

func (t *tcpSessionTable) emitPayload(ctx context.Context, session *tcpSession, payload []byte) error {
	for len(payload) > 0 {
		length, err := session.awaitWindow(ctx, len(payload))
		if err != nil {
			return err
		}
		if err = t.sendSegment(session, payload[:length], false, false); err != nil {
			return err
		}
		payload = payload[length:]
	}
	return nil
}

// awaitWindow waits until the client takes another segment and returns how much
// of the pending bytes fit in it. There is no probe of a closed window: if the
// client's update after it is lost, the service's time limit ends the answer.
func (s *tcpSession) awaitWindow(ctx context.Context, pending int) (int, error) {
	length := min(pending, s.segmentLimit)
	for {
		s.mu.Lock()
		inFlight := s.serverNext - s.serverAcknowledged
		window := s.clientWindow
		s.mu.Unlock()
		if room := int64(window) - int64(inFlight); room >= int64(length) {
			return length, nil
		}
		if inFlight == 0 && window > 0 {
			return int(window), nil
		}
		select {
		case <-s.windowMoved:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

func (t *tcpSessionTable) sendSegment(
	session *tcpSession,
	payload []byte,
	syn, fin bool,
) error {
	session.mu.Lock()
	sequence := session.serverNext
	acknowledgment := session.clientNext
	session.serverNext += safeconv.Uint32(len(payload))
	if syn || fin {
		session.serverNext++
	}
	endSequence := session.serverNext
	session.mu.Unlock()

	frame, err := tcpFrame(session.device, session.identity, session.sourceIP, session.destinationIP, &layers.TCP{
		SrcPort: session.sourcePort, DstPort: session.destinationPort,
		Seq: sequence, Ack: acknowledgment, SYN: syn, FIN: fin, ACK: true,
		PSH: len(payload) > 0, Window: tcpWindowSize,
	}, payload)
	if err != nil {
		return fmt.Errorf("build TCP segment: %w", err)
	}
	if len(payload) > 0 || syn || fin {
		session.mu.Lock()
		session.unacknowledged = append(session.unacknowledged, tcpOutboundSegment{
			frame: append([]byte(nil), frame...), end: endSequence,
		})
		t.scheduleRetransmitLocked(session)
		session.mu.Unlock()
	}
	t.stack.sendTCPFrame(session.device, session.identity.vlan, frame)
	return nil
}

// acknowledge takes the client's acknowledgment and window, and reports whether
// both sides are done with the connection.
func (t *tcpSessionTable) acknowledge(session *tcpSession, acknowledgment uint32, window uint16) bool {
	session.mu.Lock()
	defer session.mu.Unlock()
	if sequenceAfter(acknowledgment, session.serverNext) {
		return false // it acknowledges what was never sent
	}
	if !sequenceAfter(session.serverAcknowledged, acknowledgment) {
		session.serverAcknowledged, session.clientWindow = acknowledgment, uint32(window)
		select {
		case session.windowMoved <- struct{}{}:
		default:
		}
	}
	removed := false
	for len(session.unacknowledged) > 0 && !sequenceAfter(session.unacknowledged[0].end, acknowledgment) {
		session.unacknowledged = session.unacknowledged[1:]
		removed = true
	}
	if removed && session.retransmitTimer != nil {
		session.retransmitTimer.Stop()
		session.retransmitTimer = nil
	}
	t.scheduleRetransmitLocked(session)
	if session.serverFIN && len(session.unacknowledged) == 0 {
		session.serverFINAcknowledged = true
	}
	return session.clientFIN && session.serverFINAcknowledged
}

// sequenceAfter compares sequence numbers, which start again at zero after
// 4 GiB.
func sequenceAfter(a, b uint32) bool {
	return a != b && a-b < 1<<31
}

func (t *tcpSessionTable) scheduleRetransmitLocked(session *tcpSession) {
	if session.closed || session.retransmitTimer != nil || len(session.unacknowledged) == 0 {
		return
	}
	session.retransmitTimer = time.AfterFunc(tcpSessionRetransmitTime, func() { t.retransmit(session) })
}

func (t *tcpSessionTable) retransmit(session *tcpSession) {
	session.mu.Lock()
	session.retransmitTimer = nil
	if session.closed || len(session.unacknowledged) == 0 {
		session.mu.Unlock()
		return
	}
	segment := &session.unacknowledged[0]
	if segment.retries >= tcpSessionMaxRetransmits {
		session.mu.Unlock()
		t.closeSessionIfCurrent(session.key, session)
		return
	}
	segment.retries++
	frame := append([]byte(nil), segment.frame...)
	t.scheduleRetransmitLocked(session)
	session.mu.Unlock()
	t.stack.sendTCPFrame(session.device, session.identity.vlan, frame)
}

func (t *tcpSessionTable) retransmitOldest(session *tcpSession) {
	session.mu.Lock()
	if session.closed || len(session.unacknowledged) == 0 {
		session.mu.Unlock()
		return
	}
	frame := append([]byte(nil), session.unacknowledged[0].frame...)
	session.mu.Unlock()
	t.stack.sendTCPFrame(session.device, session.identity.vlan, frame)
}

func (t *tcpSessionTable) session(key string) *tcpSession {
	t.mu.Lock()
	session := t.sessions[key]
	if session == nil {
		t.mu.Unlock()
		return nil
	}
	session.mu.Lock()
	expired := session.expired(t.now())
	session.mu.Unlock()
	if expired {
		delete(t.sessions, key)
	}
	t.mu.Unlock()
	if expired {
		t.close(session)
		return nil
	}
	return session
}

// expired reports whether the client is gone: it has been silent for long, or
// has not closed its side after the server closed its own. The caller holds mu.
func (s *tcpSession) expired(now time.Time) bool {
	return now.Sub(s.lastActivity) >= tcpSessionIdleTimeout ||
		s.serverFIN && now.Sub(s.serverFINAt) >= tcpSessionFinishTimeout
}

func (t *tcpSessionTable) cleanupExpired() {
	t.mu.Lock()
	expired := t.removeExpiredLocked(t.now())
	t.mu.Unlock()
	t.closeAll(expired)
}

func (t *tcpSessionTable) removeExpiredLocked(now time.Time) []*tcpSession {
	var expired []*tcpSession
	for key, session := range t.sessions {
		if session == nil {
			continue
		}
		session.mu.Lock()
		stale := session.expired(now)
		session.mu.Unlock()
		if stale {
			delete(t.sessions, key)
			expired = append(expired, session)
		}
	}
	return expired
}

func (t *tcpSessionTable) closeAll(sessions []*tcpSession) {
	for _, session := range sessions {
		t.close(session)
	}
}

func (t *tcpSessionTable) closeSession(key string) {
	t.mu.Lock()
	session := t.sessions[key]
	delete(t.sessions, key)
	t.mu.Unlock()
	if session != nil {
		t.close(session)
	}
}

func (t *tcpSessionTable) closeSessionIfCurrent(key string, expected *tcpSession) {
	t.mu.Lock()
	if t.sessions[key] == expected {
		delete(t.sessions, key)
	} else {
		expected = nil
	}
	t.mu.Unlock()
	if expected != nil {
		t.close(expected)
	}
}

func (t *tcpSessionTable) close(session *tcpSession) {
	session.mu.Lock()
	session.closed = true
	if session.retransmitTimer != nil {
		session.retransmitTimer.Stop()
		session.retransmitTimer = nil
	}
	session.mu.Unlock()
	_ = session.connection.Close()
}

// Reset ends every session.
func (t *tcpSessionTable) Reset() {
	t.mu.Lock()
	sessions := t.sessions
	t.sessions = make(map[string]*tcpSession)
	t.mu.Unlock()
	for _, session := range sessions {
		if session != nil {
			t.close(session)
		}
	}
}

func tcpSessionKey(flow tcpFlow, tcp *layers.TCP, vlan int) string {
	return fmt.Sprintf("%s:%d>%s:%d@%d", flow.client, tcp.SrcPort, flow.server, tcp.DstPort, vlan)
}
