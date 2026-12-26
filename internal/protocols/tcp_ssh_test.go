package protocols

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/virtualtcp"
)

func TestSSHTCPHandlerBoundsConcurrentSessions(t *testing.T) {
	handler := &tcpSessionTable{
		sessions: make(map[string]*tcpSession),
		now:      time.Now,
	}
	for index := range tcpMaxSessions {
		reserved, _ := handler.reserveSession(string(rune(index)))
		if !reserved {
			t.Fatalf("reserveSession(%d) rejected before limit", index)
		}
	}
	reserved, atCapacity := handler.reserveSession("overflow")
	if reserved || !atCapacity {
		t.Fatal("reserveSession() accepted a session beyond the limit")
	}
}

func TestSSHTCPHandlerRejectsDuplicateReservationWithoutReportingCapacity(t *testing.T) {
	handler := &tcpSessionTable{sessions: make(map[string]*tcpSession), now: time.Now}
	reserved, _ := handler.reserveSession("client")
	if !reserved {
		t.Fatal("initial reservation was rejected")
	}
	reserved, atCapacity := handler.reserveSession("client")
	if reserved || atCapacity {
		t.Fatalf("duplicate reservation = (%v, %v), want (false, false)", reserved, atCapacity)
	}
}

func TestSSHTCPHandlerExpiresIdleSessionsBeforeApplyingLimit(t *testing.T) {
	now := time.Date(2026, time.July, 22, 12, 0, 0, 0, time.UTC)
	connection := virtualtcp.NewPacketConn(
		"10.0.0.1:22", "10.0.0.2:40000",
		func(context.Context, []byte) error { return nil },
	)
	handler := &tcpSessionTable{
		sessions: map[string]*tcpSession{
			"stale": {connection: connection, lastActivity: now.Add(-tcpSessionIdleTimeout)},
		},
		now: func() time.Time { return now },
	}

	reserved, _ := handler.reserveSession("replacement")
	if !reserved {
		t.Fatal("reserveSession() rejected after stale-session cleanup")
	}
	if _, exists := handler.sessions["stale"]; exists {
		t.Fatal("stale session was not removed")
	}
	if _, err := connection.Write([]byte("closed")); err == nil {
		t.Fatal("stale connection remained open")
	}
}

func TestSSHTCPHandlerReplacesIdleSessionForReusedSYN(t *testing.T) {
	now := time.Date(2026, time.July, 22, 12, 0, 0, 0, time.UTC)
	connection := virtualtcp.NewPacketConn(
		"10.0.0.1:22", "10.0.0.2:40000",
		func(context.Context, []byte) error { return nil },
	)
	handler := &tcpSessionTable{
		sessions: map[string]*tcpSession{
			"client": {connection: connection, lastActivity: now.Add(-tcpSessionIdleTimeout)},
		},
		now: func() time.Time { return now },
	}

	if session := handler.retransmittableSession("client", 0); session != nil {
		t.Fatal("retransmittableSession() returned an idle session")
	}
	if _, exists := handler.sessions["client"]; exists {
		t.Fatal("idle session remained registered")
	}
	if _, err := connection.Write([]byte("closed")); err == nil {
		t.Fatal("idle connection remained open")
	}
	if reserved, _ := handler.reserveSession("client"); !reserved {
		t.Fatal("reused tuple could not reserve a fresh session")
	}
}

func TestSSHTCPHandlerExpiresIdleSessionBeforeEstablishedTraffic(t *testing.T) {
	now := time.Date(2026, time.July, 24, 12, 0, 0, 0, time.UTC)
	ip := &layers.IPv4{SrcIP: net.ParseIP("10.0.0.2"), DstIP: net.ParseIP("10.0.0.1")}
	tcp := &layers.TCP{SrcPort: 40000, DstPort: TCPPortSSH, ACK: true, Seq: 100, Ack: 200}
	key := tcpSessionKey(tcpFlow{client: ip.SrcIP, server: ip.DstIP}, tcp, 0)
	connection := virtualtcp.NewPacketConn(
		"10.0.0.1:22", "10.0.0.2:40000",
		func(context.Context, []byte) error { return nil },
	)
	stack := newTestStackInternal(t)
	handler := &sshTCPHandler{tcpSessionTable: &tcpSessionTable{
		stack: stack,
		sessions: map[string]*tcpSession{
			key: {
				key: key, connection: connection, established: true,
				lastActivity: now.Add(-tcpSessionIdleTimeout),
			},
		},
		now: func() time.Time { return now },
	}}

	handler.HandlePacket(
		&Packet{},
		ip,
		tcp,
		[]*config.Device{{SSHConfig: &config.SSHConfig{Enabled: true}}},
	)

	if _, exists := handler.sessions[key]; exists {
		t.Fatal("idle session remained after established ACK traffic")
	}
	if _, err := connection.Write([]byte("closed")); err == nil {
		t.Fatal("idle connection remained open")
	}
}

func TestSSHTCPHandlerCleanupExpiresAbandonedSessions(t *testing.T) {
	now := time.Date(2026, time.July, 24, 12, 0, 0, 0, time.UTC)
	connection := virtualtcp.NewPacketConn(
		"10.0.0.1:22", "10.0.0.2:40000",
		func(context.Context, []byte) error { return nil },
	)
	handler := &tcpSessionTable{
		sessions: map[string]*tcpSession{
			"abandoned": {connection: connection, lastActivity: now.Add(-tcpSessionIdleTimeout)},
		},
		now: func() time.Time { return now },
	}

	handler.cleanupExpired()

	if _, exists := handler.sessions["abandoned"]; exists {
		t.Fatal("periodic cleanup retained an abandoned session")
	}
	if _, err := connection.Write([]byte("closed")); err == nil {
		t.Fatal("abandoned connection remained open")
	}
}

func TestSSHTCPHandlerAcknowledgesRetransmissionWithoutRedelivery(t *testing.T) {
	stack := &Stack{sendQueue: make(chan *Packet, 2)}
	handler := &tcpSessionTable{stack: stack, now: time.Now}
	connection := virtualtcp.NewPacketConn(
		"10.0.0.1:22", "10.0.0.2:40000",
		func(context.Context, []byte) error { return nil },
	)
	session := &tcpSession{
		connection: connection, established: true, clientNext: 100, serverNext: 200,
		sourceIP: net.ParseIP("10.0.0.1"), destinationIP: net.ParseIP("10.0.0.2"),
		identity: replyEthernetIdentity{
			source: net.HardwareAddr{0x02, 0, 0, 0, 0, 1}, destination: net.HardwareAddr{0x02, 0, 0, 0, 0, 2},
		},
		sourcePort: TCPPortSSH, destinationPort: 40000,
	}
	segment := &layers.TCP{Seq: 100, Payload: []byte("payload")}
	handler.acceptSegment(session, segment)
	handler.acceptSegment(session, segment)

	buffer := make([]byte, len(segment.Payload))
	if _, err := io.ReadFull(connection, buffer); err != nil || string(buffer) != "payload" {
		t.Fatalf("first ReadFull() = %q, %v", buffer, err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := connection.Read(buffer)
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("duplicate payload became readable: %v", err)
	case <-time.After(10 * time.Millisecond):
		_ = connection.Close()
	}
	if err := <-result; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("second Read() after close = %v, want net.ErrClosed", err)
	}
}

func TestSSHTCPHandlerIgnoresOutOfWindowFIN(t *testing.T) {
	stack := &Stack{sendQueue: make(chan *Packet, 1)}
	handler := &tcpSessionTable{stack: stack, sessions: make(map[string]*tcpSession), now: time.Now}
	session := &tcpSession{
		key: "client", established: true, clientNext: 100, serverNext: 200,
		connection: virtualtcp.NewPacketConn(
			"10.0.0.1:22", "10.0.0.2:40000", func(context.Context, []byte) error { return nil },
		),
		sourceIP: net.ParseIP("10.0.0.1"), destinationIP: net.ParseIP("10.0.0.2"),
		identity: replyEthernetIdentity{
			source: net.HardwareAddr{0x02, 0, 0, 0, 0, 1}, destination: net.HardwareAddr{0x02, 0, 0, 0, 0, 2},
		},
		sourcePort: TCPPortSSH, destinationPort: 40000,
	}
	handler.sessions[session.key] = session
	defer handler.closeSession(session.key)

	handler.acceptSegment(session, &layers.TCP{Seq: 99, FIN: true})

	if handler.session(session.key) == nil {
		t.Fatal("out-of-window FIN closed the SSH session")
	}
	if session.clientNext != 100 {
		t.Fatalf("clientNext = %d, want 100", session.clientNext)
	}
	response := <-stack.sendQueue
	packet := gopacket.NewPacket(response.Buffer, layers.LayerTypeEthernet, gopacket.Default)
	tcp, ok := packet.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if !ok {
		t.Fatal("response did not contain TCP")
	}
	if !tcp.ACK || tcp.FIN || tcp.Ack != 100 {
		t.Fatalf("response flags ACK=%v FIN=%v ack=%d, want plain ACK 100", tcp.ACK, tcp.FIN, tcp.Ack)
	}
}

func TestSSHTCPHandlerDrainsPayloadAcceptedWithFIN(t *testing.T) {
	stack := &Stack{sendQueue: make(chan *Packet, 1)}
	handler := &tcpSessionTable{stack: stack, sessions: make(map[string]*tcpSession), now: time.Now}
	connection := virtualtcp.NewPacketConn(
		"10.0.0.1:22", "10.0.0.2:40000", func(context.Context, []byte) error { return nil },
	)
	session := &tcpSession{
		key: "client", established: true, clientNext: 100, serverNext: 200, connection: connection,
		sourceIP: net.ParseIP("10.0.0.1"), destinationIP: net.ParseIP("10.0.0.2"),
		identity: replyEthernetIdentity{
			source: net.HardwareAddr{0x02, 0, 0, 0, 0, 1}, destination: net.HardwareAddr{0x02, 0, 0, 0, 0, 2},
		},
		sourcePort: TCPPortSSH, destinationPort: 40000,
	}
	handler.sessions[session.key] = session
	defer handler.closeSession(session.key)

	handler.acceptSegment(session, &layers.TCP{
		Seq: 100, FIN: true, Payload: []byte("final-command"),
	})

	buffer := make([]byte, len("final-command"))
	if _, err := io.ReadFull(connection, buffer); err != nil || string(buffer) != "final-command" {
		t.Fatalf("ReadFull() = %q, %v", buffer, err)
	}
	if _, err := connection.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("Read() after final payload = %v, want EOF", err)
	}
	if handler.session(session.key) == nil {
		t.Fatal("client FIN closed the session before the server finished")
	}
	response := <-stack.sendQueue
	packet := gopacket.NewPacket(response.Buffer, layers.LayerTypeEthernet, gopacket.Default)
	tcp, _ := packet.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if tcp == nil || !tcp.ACK || tcp.FIN || tcp.Ack != 114 {
		t.Fatalf("response TCP = %#v, want ACK 114 without FIN", tcp)
	}
}

func TestSSHTCPHandlerWaitsForPeerFINAfterServerFINIsAcknowledged(t *testing.T) {
	stack := &Stack{sendQueue: make(chan *Packet, 2)}
	handler := &tcpSessionTable{stack: stack, sessions: make(map[string]*tcpSession), now: time.Now}
	session := &tcpSession{
		key: "client", established: true, clientNext: 100, serverNext: 200,
		connection: virtualtcp.NewPacketConn(
			"10.0.0.1:22", "10.0.0.2:40000", func(context.Context, []byte) error { return nil },
		),
		sourceIP: net.ParseIP("10.0.0.1"), destinationIP: net.ParseIP("10.0.0.2"),
		identity: replyEthernetIdentity{
			source: net.HardwareAddr{0x02, 0, 0, 0, 0, 1}, destination: net.HardwareAddr{0x02, 0, 0, 0, 0, 2},
		},
		sourcePort: TCPPortSSH, destinationPort: 40000,
	}
	handler.sessions[session.key] = session
	defer handler.closeSession(session.key)

	handler.finishServer(session)
	<-stack.sendQueue
	handler.acceptSegment(session, &layers.TCP{Seq: 100, Ack: 201, ACK: true})
	if handler.session(session.key) == nil {
		t.Fatal("ACK of server FIN removed session before peer FIN")
	}

	handler.acceptSegment(session, &layers.TCP{Seq: 100, Ack: 201, ACK: true, FIN: true})
	if handler.session(session.key) != nil {
		t.Fatal("session remained after both FINs were acknowledged")
	}
	response := <-stack.sendQueue
	packet := gopacket.NewPacket(response.Buffer, layers.LayerTypeEthernet, gopacket.Default)
	tcp, _ := packet.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if tcp == nil || !tcp.ACK || tcp.FIN || tcp.Ack != 101 {
		t.Fatalf("peer FIN response = %#v, want final ACK 101", tcp)
	}
}

func TestSSHTCPHandlerRetransmitsUnacknowledgedServerSegment(t *testing.T) {
	stack := &Stack{sendQueue: make(chan *Packet, 2)}
	handler := &tcpSessionTable{stack: stack, sessions: make(map[string]*tcpSession), now: time.Now}
	session := &tcpSession{
		key: "client", connection: virtualtcp.NewPacketConn(
			"server", "client", func(context.Context, []byte) error { return nil },
		),
		sourceIP: net.ParseIP("10.0.0.1"), destinationIP: net.ParseIP("10.0.0.2"),
		identity: replyEthernetIdentity{
			source: net.HardwareAddr{0x02, 0, 0, 0, 0, 1}, destination: net.HardwareAddr{0x02, 0, 0, 0, 0, 2},
		},
		sourcePort: TCPPortSSH, destinationPort: 40000, serverNext: 200,
	}
	handler.sessions[session.key] = session
	defer handler.closeSession(session.key)
	if err := handler.sendSegment(session, []byte("server-data"), false, false); err != nil {
		t.Fatalf("sendSegment() error = %v", err)
	}
	first := <-stack.sendQueue
	handler.retransmit(session)
	second := <-stack.sendQueue
	if !bytes.Equal(first.Buffer, second.Buffer) {
		t.Fatal("retransmission changed the TCP segment")
	}
	handler.acknowledge(session, 211, tcpWindowSize)
	session.mu.Lock()
	defer session.mu.Unlock()
	if len(session.unacknowledged) != 0 || session.retransmitTimer != nil {
		t.Fatal("acknowledged segment remained pending")
	}
}

func TestSSHTCPHandlerServeCompletionReleasesCurrentSession(t *testing.T) {
	connection := virtualtcp.NewPacketConn(
		"server", "client", func(context.Context, []byte) error { return nil },
	)
	handler := &tcpSessionTable{sessions: make(map[string]*tcpSession)}
	session := &tcpSession{key: "client", connection: connection}
	handler.sessions[session.key] = session
	handler.closeSessionIfCurrent(session.key, session)
	if handler.session(session.key) != nil {
		t.Fatal("completed SSH session retained its slot")
	}
	if _, err := connection.Write([]byte("closed")); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("connection Write() error = %v, want net.ErrClosed", err)
	}
}
