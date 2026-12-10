package protocols

import (
	"encoding/binary"
	"net/netip"
	"sync"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// FTP data connections. A transfer command answers 150 on the control
// connection, moves its bytes on a data connection the client opened to the
// session's passive port or the server opened to the client's PORT, and
// answers 226 on the control connection once the client has every byte, or
// 426 when the data connection is lost first. Downloads are a listing or a
// generated file; uploads are received and dropped.
const (
	// TCPPortFTPData is the port an active-mode data connection comes from.
	TCPPortFTPData = 20
	// ftpPassivePortBase..+ftpPassivePorts are the passive data ports.
	ftpPassivePortBase = 20000
	ftpPassivePorts    = 1000

	ftpMaxSessions = 256
	// ftpMaxDataConns bounds the data connections open at once: a session
	// holds at most its transfer's and one accepted for the next.
	ftpMaxDataConns = 2 * ftpMaxSessions
	ftpIdleTimeout  = 5 * time.Minute
	ftpSYNTimeout   = time.Second
	ftpSYNAttempts  = 3
	ftpSendInterval = 10 * time.Millisecond
)

type ftpServer struct {
	mu        sync.Mutex
	sessions  map[streamKey]*ftpSession
	listeners map[netip.AddrPort]*ftpSession
	data      map[streamKey]*ftpData
	isn       func() uint32
	filler    []byte
}

type ftpSession struct {
	control  streamKey
	route    tcpRoute
	cfg      *config.FTPConfig
	user     string
	loggedIn bool
	listen   netip.AddrPort // the passive port, when one is open
	port     netip.AddrPort // the client's PORT, when one was named
	accepted *ftpData       // the connection the client opened to listen
	transfer *ftpTransfer
	lastSeen time.Time
}

type ftpTransfer struct {
	upload  bool
	content []byte // a listing; nil sends a generated file of size bytes
	size    uint32
	data    *ftpData
	// announced is set once the 150 is sent; the completion reply goes on
	// the control connection at controlSeq, acknowledging controlAck.
	announced              bool
	controlSeq, controlAck uint32
}

type ftpData struct {
	tcpSender

	key         streamKey
	session     *ftpSession
	route       tcpRoute
	isn         uint32
	clientNext  uint32
	established bool
	active      bool // the server opened it
	synSent     time.Time
	synAttempts int
	transfer    *ftpTransfer
	lastSeen    time.Time
}

// ftpSend is what one call sends, once the server's lock is released.
type ftpSend struct {
	route    tcpRoute
	segments []tcpSegment
}

func newFTPServer() *ftpServer {
	return &ftpServer{
		sessions: make(map[streamKey]*ftpSession), listeners: make(map[netip.AddrPort]*ftpSession),
		data: make(map[streamKey]*ftpData), isn: iperf3RandomISN, filler: make([]byte, statelessMaxSegment),
	}
}

// session is the control connection's session, started on its first command.
func (s *ftpServer) session(key streamKey, route tcpRoute, now time.Time) *ftpSession {
	session := s.sessions[key]
	if session == nil {
		s.expire(now)
		if len(s.sessions) >= ftpMaxSessions {
			s.evictOldest()
		}
		session = &ftpSession{control: key}
		s.sessions[key] = session
	}
	session.route, session.cfg, session.lastSeen = route, route.device.FTPConfig, now

	return session
}

func (s *ftpServer) closeSession(key streamKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session := s.sessions[key]; session != nil {
		s.dropSession(session)
	}
}

// dropSession forgets a session with its passive port and data connections.
func (s *ftpServer) dropSession(session *ftpSession) {
	s.closeListener(session)
	for key, conn := range s.data {
		if conn.session == session {
			delete(s.data, key)
		}
	}
	delete(s.sessions, session.control)
}

func (s *ftpServer) closeListener(session *ftpSession) {
	if session.listen.IsValid() {
		delete(s.listeners, session.listen)
		session.listen = netip.AddrPort{}
	}
}

func (s *ftpServer) evictOldest() {
	var oldest *ftpSession
	for _, session := range s.sessions {
		if oldest == nil || session.lastSeen.Before(oldest.lastSeen) {
			oldest = session
		}
	}
	s.dropSession(oldest)
}

// expire forgets sessions, and data connections carrying no transfer, idle
// for ftpIdleTimeout. A transfer keeps its session fresh while the control
// connection is quiet.
func (s *ftpServer) expire(now time.Time) {
	for _, conn := range s.data {
		if conn.transfer == nil && now.Sub(conn.lastSeen) > ftpIdleTimeout {
			s.forget(conn)
		}
	}
	for _, session := range s.sessions {
		if transfer := session.transfer; transfer != nil && transfer.data != nil &&
			transfer.data.lastSeen.After(session.lastSeen) {
			session.lastSeen = transfer.data.lastSeen
		}
		if now.Sub(session.lastSeen) > ftpIdleTimeout {
			s.dropSession(session)
		}
	}
}

// listen opens a passive port on the session's server address, replacing
// any it had open.
func (s *ftpServer) listen(session *ftpSession) (netip.AddrPort, bool) {
	s.closeListener(session)
	s.dropIdleData(session)
	session.port = netip.AddrPort{}
	server := session.control.server.Addr()
	for offset := range ftpPassivePorts {
		candidate := netip.AddrPortFrom(server, uint16(ftpPassivePortBase+offset))
		if s.listeners[candidate] == nil {
			s.listeners[candidate] = session
			session.listen = candidate
			return candidate, true
		}
	}

	return netip.AddrPort{}, false
}

// dropIdleData forgets the session's data connections that carry no
// transfer: one accepted for a transfer the client never started, and
// finished downloads the client has not closed. A new PASV or PORT replaces
// them.
func (s *ftpServer) dropIdleData(session *ftpSession) {
	for key, conn := range s.data {
		if conn.session == session && conn.transfer == nil {
			delete(s.data, key)
		}
	}
	session.accepted = nil
}

// startTransfer queues a transfer on the session's data connection and
// returns the control reply.
func (s *ftpServer) startTransfer(
	session *ftpSession,
	content []byte,
	size uint32,
	upload bool,
	reply string,
) string {
	switch {
	case session.transfer != nil:
		return "425 A transfer is already in progress.\r\n"
	case !session.listen.IsValid() && session.accepted == nil && !session.port.IsValid():
		return "425 Use PORT or PASV first.\r\n"
	}
	if content != nil {
		size = safeconv.Uint32(len(content))
	}
	session.transfer = &ftpTransfer{upload: upload, content: content, size: size}

	return reply
}

// connect binds the session's new transfer to its data connection: the one
// the client opened to the passive port, or a new one to its PORT.
func (s *ftpServer) connect(session *ftpSession, now time.Time) []ftpSend {
	transfer := session.transfer
	if session.port.IsValid() {
		key := streamKey{
			client: session.port,
			server: netip.AddrPortFrom(session.control.server.Addr(), TCPPortFTPData),
		}
		session.port = netip.AddrPort{}
		isn := s.isn()
		conn := &ftpData{
			serverNext: isn + 1, mss: tcpDefaultMSS,
			key: key, session: session, route: session.route, isn: isn, active: true,
			transfer: transfer, lastSeen: now,
		}
		transfer.data = conn
		s.data[key] = conn
		return []ftpSend{{route: conn.route, segments: []tcpSegment{conn.syn(now)}}}
	}
	conn := session.accepted
	if conn == nil {
		return nil // the client has not connected yet
	}
	session.accepted, conn.transfer, transfer.data = nil, transfer, conn
	if !conn.established {
		return nil
	}

	return s.begin(conn, now)
}

// syn opens an active-mode data connection.
func (c *ftpData) syn(now time.Time) tcpSegment {
	c.synSent = now
	c.synAttempts++

	return tcpSegment{tcp: &layers.TCP{
		SrcPort: layers.TCPPort(c.key.server.Port()), DstPort: layers.TCPPort(c.key.client.Port()),
		Seq: c.isn, SYN: true, Window: tcpWindowSize, Options: ftpMSSOption(),
	}}
}

func ftpMSSOption() []layers.TCPOption {
	return []layers.TCPOption{{
		OptionType: layers.TCPOptionKindMSS, OptionLength: tcpOptionMSSLen,
		OptionData: binary.BigEndian.AppendUint16(nil, statelessMaxSegment),
	}}
}

// begin starts an established connection's transfer: a download sends
// what the client's window allows, an upload waits for the client's bytes.
func (s *ftpServer) begin(conn *ftpData, now time.Time) []ftpSend {
	conn.start(now)
	if conn.transfer.upload {
		return nil
	}

	return s.pump(conn, now)
}

// servesData reports whether a segment belongs to an FTP data connection or
// opens one on a passive port.
func (s *ftpServer) servesData(key streamKey) (*config.Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if conn := s.data[key]; conn != nil {
		return conn.route.device, true
	}
	if session := s.listeners[key.server]; session != nil {
		return session.route.device, true
	}

	return nil, false
}

// receiveData takes one client segment carrying length bytes on a data
// connection, which reached the server by route. reset reports a segment
// that belongs to no connection and must be reset.
func (s *ftpServer) receiveData(
	key streamKey,
	tcp *layers.TCP,
	length int,
	route tcpRoute,
	now time.Time,
) ([]ftpSend, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conn := s.data[key]
	switch {
	case tcp.SYN && !tcp.ACK:
		return s.accept(key, tcp, route, now), false
	case conn == nil:
		return nil, !tcp.RST && (length > 0 || tcp.FIN)
	case tcp.RST:
		if !conn.established || tcp.Seq == conn.clientNext {
			return s.lose(conn), false
		}
		return nil, false
	}
	conn.lastSeen = now
	conn.window = uint32(tcp.Window)
	switch {
	case !conn.established:
		return s.establish(conn, tcp, now), false
	case tcp.SYN:
		return nil, false // a repeated SYN-ACK our ACK already answered
	default:
		return s.segment(conn, tcp, length, now), false
	}
}

// segment takes a segment carrying length bytes on an established data
// connection: an ACK of a download, upload bytes, or the client's FIN.
func (s *ftpServer) segment(conn *ftpData, tcp *layers.TCP, length int, now time.Time) []ftpSend {
	var sends []ftpSend
	conn.acknowledge(tcp, length, now)
	download := conn.transfer != nil && !conn.transfer.upload
	if download && conn.unacked == conn.first+conn.transfer.size+1 {
		sends, download = s.complete(conn), false
	}
	if length == 0 && !tcp.FIN {
		if download {
			sends = append(sends, s.pump(conn, now)...)
		}
		return sends
	}
	if tcp.Seq != conn.clientNext {
		return append(sends, ftpSend{route: conn.route, segments: []tcpSegment{conn.ack(false)}})
	}
	conn.clientNext += safeconv.Uint32(length)
	if !tcp.FIN {
		return append(sends, ftpSend{route: conn.route, segments: []tcpSegment{conn.ack(false)}})
	}
	conn.clientNext++
	s.forget(conn)
	switch {
	case conn.transfer == nil:
		// a finished download's close, or a connection no command used
		return append(sends, ftpSend{route: conn.route, segments: []tcpSegment{conn.ack(false)}})
	case conn.transfer.upload:
		sends = append(sends, ftpSend{route: conn.route, segments: []tcpSegment{conn.ack(true)}})
		return append(sends, s.finish(conn.session, "226 Transfer complete.\r\n"))
	default:
		// The client closed before it had the whole download: stop sending.
		sends = append(sends, ftpSend{route: conn.route, segments: []tcpSegment{{tcp: &layers.TCP{
			SrcPort: layers.TCPPort(conn.key.server.Port()), DstPort: layers.TCPPort(conn.key.client.Port()),
			Seq: conn.serverNext, RST: true,
		}}}})
		return append(sends, s.finish(conn.session, "426 Connection closed; transfer aborted.\r\n"))
	}
}

// accept answers a SYN to a session's passive port from the session's own
// client, the one connection that port takes.
func (s *ftpServer) accept(key streamKey, tcp *layers.TCP, route tcpRoute, now time.Time) []ftpSend {
	session := s.listeners[key.server]
	if session == nil || session.control.client.Addr() != key.client.Addr() {
		if old := s.data[key]; old != nil && !old.established && !old.active {
			// the client sent its SYN again: answer it again
			return []ftpSend{{route: old.route, segments: []tcpSegment{old.synACK(tcp)}}}
		}
		return []ftpSend{{route: route, segments: []tcpSegment{{tcp: &layers.TCP{
			SrcPort: tcp.DstPort, DstPort: tcp.SrcPort, Ack: tcp.Seq + 1, RST: true, ACK: true,
		}}}}}
	}
	s.closeListener(session)
	if len(s.data) >= ftpMaxDataConns {
		s.expire(now)
	}
	if len(s.data) >= ftpMaxDataConns {
		return []ftpSend{{route: route, segments: []tcpSegment{{tcp: &layers.TCP{
			SrcPort: tcp.DstPort, DstPort: tcp.SrcPort, Ack: tcp.Seq + 1, RST: true, ACK: true,
		}}}}}
	}
	isn := s.isn()
	conn := &ftpData{
		serverNext: isn + 1, mss: ftpPeerMSS(tcp), window: uint32(tcp.Window),
		key: key, session: session, route: route, isn: isn, clientNext: tcp.Seq + 1, lastSeen: now,
	}
	s.data[key] = conn
	if transfer := session.transfer; transfer != nil && transfer.data == nil {
		conn.transfer, transfer.data = transfer, conn
	} else {
		session.accepted = conn
	}

	return []ftpSend{{route: route, segments: []tcpSegment{conn.synACK(tcp)}}}
}

func (c *ftpData) synACK(tcp *layers.TCP) tcpSegment {
	return tcpSegment{tcp: &layers.TCP{
		SrcPort: tcp.DstPort, DstPort: tcp.SrcPort, Seq: c.isn, Ack: tcp.Seq + 1,
		SYN: true, ACK: true, Window: tcpWindowSize, Options: ftpMSSOption(),
	}}
}

// ftpPeerMSS is the segment size the peer's SYN accepts, within what every
// host accepts and what one Ethernet frame carries.
func ftpPeerMSS(tcp *layers.TCP) uint32 {
	mss := uint32(tcpDefaultMSS)
	for _, option := range tcp.Options {
		if option.OptionType == layers.TCPOptionKindMSS && len(option.OptionData) == 2 {
			mss = uint32(binary.BigEndian.Uint16(option.OptionData))
		}
	}

	return min(max(mss, tcpDefaultMSS), statelessMaxSegment)
}

// establish completes the handshake: the client's ACK of our SYN-ACK, or
// its SYN-ACK of our SYN, which we acknowledge.
func (s *ftpServer) establish(conn *ftpData, tcp *layers.TCP, now time.Time) []ftpSend {
	if !tcp.ACK || tcp.Ack != conn.isn+1 || conn.active != tcp.SYN {
		return nil
	}
	conn.established = true
	var sends []ftpSend
	if conn.active {
		conn.clientNext = tcp.Seq + 1
		conn.mss = ftpPeerMSS(tcp)
		sends = append(sends, ftpSend{route: conn.route, segments: []tcpSegment{conn.ack(false)}})
	}
	if conn.transfer == nil {
		return sends
	}

	return append(sends, s.begin(conn, now)...)
}

// ack is our next segment on conn without data, closing our side when fin
// is set.
func (c *ftpData) ack(fin bool) tcpSegment {
	segment := tcpSegment{tcp: &layers.TCP{
		SrcPort: layers.TCPPort(c.key.server.Port()), DstPort: layers.TCPPort(c.key.client.Port()),
		Seq: c.serverNext, Ack: c.clientNext, ACK: true, FIN: fin, Window: tcpWindowSize,
	}}
	if fin {
		c.serverNext++
	}

	return segment
}

// pump sends what the client's window allows of a download, its FIN
// included once the last byte is out.
func (s *ftpServer) pump(conn *ftpData, now time.Time) []ftpSend {
	transfer := conn.transfer
	conn.expire(now)
	end := conn.first + transfer.size + 1 // one past the FIN
	var segments []tcpSegment
	if conn.resend {
		conn.resend = false
		conn.countResend(conn.unacked)
		segment, _ := s.segmentAt(conn, conn.unacked)
		segments = append(segments, segment)
	}
	for conn.serverNext != end && !conn.windowFull() {
		segment, length := s.segmentAt(conn, conn.serverNext)
		segments = append(segments, segment)
		conn.advance(length, now)
	}
	if len(segments) == 0 {
		return nil
	}

	return []ftpSend{{route: conn.route, segments: segments}}
}

// segmentAt is the download's segment at seq and the sequence numbers it
// takes: up to an MSS of data, with the FIN when it ends the download.
func (s *ftpServer) segmentAt(conn *ftpData, seq uint32) (tcpSegment, uint32) {
	transfer := conn.transfer
	offset := seq - conn.first
	length := min(conn.mss, transfer.size-offset)
	fin := offset+length == transfer.size
	payload := s.filler[:length]
	if transfer.content != nil {
		payload = transfer.content[offset : offset+length]
	}
	segment := tcpSegment{tcp: &layers.TCP{
		SrcPort: layers.TCPPort(conn.key.server.Port()), DstPort: layers.TCPPort(conn.key.client.Port()),
		Seq: seq, Ack: conn.clientNext, ACK: true, PSH: fin, FIN: fin, Window: tcpWindowSize,
	}, payload: payload}
	if fin {
		length++
	}

	return segment, length
}

// complete ends a download the client has every byte of. The connection
// stays until the client closes its side.
func (s *ftpServer) complete(conn *ftpData) []ftpSend {
	session := conn.session
	conn.transfer = nil

	return []ftpSend{s.finish(session, "226 Transfer complete.\r\n")}
}

// forget drops a data connection.
func (s *ftpServer) forget(conn *ftpData) {
	delete(s.data, conn.key)
	if conn.session.accepted == conn {
		conn.session.accepted = nil
	}
}

// lose ends a data connection the client reset, failing its transfer.
func (s *ftpServer) lose(conn *ftpData) []ftpSend {
	s.forget(conn)
	if conn.transfer == nil {
		return nil
	}

	return []ftpSend{s.finish(conn.session, "426 Connection closed; transfer aborted.\r\n")}
}

// finish sends the session's transfer reply on the control connection and
// ends the transfer.
func (s *ftpServer) finish(session *ftpSession, reply string) ftpSend {
	transfer := session.transfer
	session.transfer = nil
	key := session.control

	return ftpSend{route: session.route, segments: []tcpSegment{{tcp: &layers.TCP{
		SrcPort: layers.TCPPort(key.server.Port()), DstPort: layers.TCPPort(key.client.Port()),
		Seq: transfer.controlSeq, Ack: transfer.controlAck, ACK: true, PSH: true, Window: tcpWindowSize,
	}, payload: []byte(reply)}}}
}

// tick resends what timed out and continues downloads, and reports whether
// any data connection is still open.
func (s *ftpServer) tick(now time.Time) ([]ftpSend, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sends []ftpSend
	for key, conn := range s.data {
		switch {
		case conn.active && !conn.established && now.Sub(conn.synSent) > ftpSYNTimeout:
			if conn.synAttempts < ftpSYNAttempts {
				sends = append(sends, ftpSend{route: conn.route, segments: []tcpSegment{conn.syn(now)}})
				continue
			}
			delete(s.data, key)
			sends = append(sends, s.finish(conn.session, "425 Can't open data connection.\r\n"))
		case now.Sub(conn.lastSeen) > ftpIdleTimeout:
			sends = append(sends, s.lose(conn)...)
		case conn.established && conn.transfer != nil && !conn.transfer.upload:
			sends = append(sends, s.pump(conn, now)...)
		}
	}

	return sends, len(s.data) > 0
}

// handleFTPData serves an FTP data connection, or resets a segment that
// belongs to none.
func (h *TCPHandler) handleFTPData(pkt *Packet, ipLayer *layers.IPv4, tcp *layers.TCP, devices []*config.Device) {
	key := newStreamKey(ipLayer, tcp)
	device, ok := h.ftp.servesData(key)
	if !ok {
		if tcp.SYN && !tcp.ACK {
			h.sendRST(pkt, ipLayer, tcp, devices)
		}
		return
	}
	identity, ok := h.stack.replyEthernet(pkt, device)
	if !ok {
		return
	}
	route := tcpRoute{device: device, identity: identity, client: ipLayer.SrcIP, server: ipLayer.DstIP}
	sends, reset := h.ftp.receiveData(key, tcp, iperf3SegmentLength(ipLayer, tcp), route, time.Now())
	if reset {
		h.sendRST(pkt, ipLayer, tcp, devices)
	}
	h.sendFTP(sends)
}

// sendFTP sends what the FTP server returned and keeps its timer running
// while a data connection is open.
func (h *TCPHandler) sendFTP(sends []ftpSend) {
	for _, send := range sends {
		h.sendSegments(0, send.route, send.segments, "FTP")
	}
	if len(sends) > 0 {
		h.runPump(&h.ftpSending, ftpSendInterval, h.pumpFTP, h.ftp.open)
	}
}

// open reports whether a data connection is open.
func (s *ftpServer) open() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.data) > 0
}

func (h *TCPHandler) pumpFTP(now time.Time) bool {
	sends, open := h.ftp.tick(now)
	for _, send := range sends {
		h.sendSegments(0, send.route, send.segments, "FTP")
	}

	return open
}
