package protocols

import (
	"bytes"
	"crypto/subtle"
	"fmt"
	"net/netip"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	ftpSyntaxErrorResponse = "501 Syntax error in parameters or arguments.\r\n"
	ftpNotLoggedInResponse = "530 Please login with USER and PASS.\r\n"
	ftpHelpResponse        = "214-The following commands are recognized:\r\n" +
		" USER PASS SYST PWD TYPE PASV EPSV PORT EPRT LIST NLST RETR SIZE STOR\r\n" +
		" CWD CDUP DELE MKD RMD NOOP QUIT HELP\r\n214 Help OK.\r\n"

	// ftpMaxCommandLine bounds what a client can make the server hold while
	// it waits for the end of a command line.
	ftpMaxCommandLine = 4096

	ftpPortByteMultiply = 256
	// ftpPortFields is PORT's h1,h2,h3,h4,p1,p2.
	ftpPortFields = 6
)

// handleFTP serves TCP 21 on a device with FTP enabled. Every other device
// keeps the closed-port RST. FTP speaks first: the greeting goes out on the
// ACK that completes the handshake, and every command line after it is
// answered in order. A command that starts a transfer may also send on its
// data connection.
func (h *TCPHandler) handleFTP(
	pkt *Packet,
	ipLayer *layers.IPv4,
	tcp *layers.TCP,
	devices []*config.Device,
) {
	device := h.serviceDevice(devices, ipLayer.DstIP, servesFTP)
	key := newStreamKey(ipLayer, tcp)
	if device != nil && tcp.ACK && !tcp.SYN && !tcp.FIN && !tcp.RST && len(tcp.Payload) == 0 {
		if h.ftpStreams.greet(key) {
			h.sendStatelessSegment(
				pkt,
				ipLayer,
				tcp,
				device,
				[]byte(ftpGreeting(device.FTPConfig.WelcomeBanner)),
				"FTP",
			)
		}
		return
	}
	var sends []ftpSend
	h.serveStream(pkt, ipLayer, tcp, devices, device, h.ftpStreams, func(stream []byte) ([]byte, int, bool) {
		identity, _ := h.stack.replyEthernet(pkt, device)
		route := tcpRoute{device: device, identity: identity, client: ipLayer.SrcIP, server: ipLayer.DstIP}
		var (
			answer   []byte
			consumed int
			ended    bool
		)
		answer, consumed, ended, sends = h.ftp.answer(key, route, tcp, stream, time.Now())
		return answer, consumed, ended
	}, "FTP")
	if device != nil && (tcp.RST || tcp.FIN) {
		h.ftp.closeSession(key)
	}
	h.sendFTP(sends)
}

func servesFTP(device *config.Device) bool {
	return device.FTPConfig != nil && device.FTPConfig.Enabled
}

// ftpGreeting is the authored 220 reply, ended with the CRLF every FTP reply
// line carries.
func ftpGreeting(banner string) string {
	if strings.HasSuffix(banner, "\r\n") {
		return banner
	}

	return banner + "\r\n"
}

// answer answers the complete command lines at the front of a control
// connection's stream, which arrived on tcp by route, and returns what the
// commands send on data connections. QUIT ends the conversation, and so does
// a line longer than ftpMaxCommandLine.
func (s *ftpServer) answer(
	key streamKey,
	route tcpRoute,
	tcp *layers.TCP,
	stream []byte,
	now time.Time,
) ([]byte, int, bool, []ftpSend) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.session(key, route, now)
	var answer []byte
	consumed := 0
	for {
		end := bytes.IndexByte(stream[consumed:], '\n')
		if end < 0 {
			if len(stream)-consumed > ftpMaxCommandLine {
				s.dropSession(session)
				return append(answer, "500 Command line too long.\r\n"...), len(stream), true, nil
			}
			break
		}
		line := strings.TrimSpace(string(stream[consumed : consumed+end]))
		consumed += end + 1
		if line == "" {
			continue
		}
		command, arg, _ := strings.Cut(line, " ")
		command = strings.ToUpper(command)
		answer = append(answer, s.reply(session, command, strings.TrimSpace(arg))...)
		if command == "QUIT" {
			s.dropSession(session)
			return answer, consumed, true, nil
		}
	}
	transfer := session.transfer
	if transfer == nil || transfer.announced {
		return answer, consumed, false, nil
	}
	// The completion reply follows everything this segment is answered with.
	transfer.announced = true
	transfer.controlSeq = tcp.Ack + safeconv.Uint32(len(answer))
	transfer.controlAck = tcp.Seq + safeconv.Uint32(len(tcp.Payload))

	return answer, consumed, false, s.connect(session, now)
}

// reply is the reply to one command on session. Only the commands of
// ftpOpenReply are answered before login.
func (s *ftpServer) reply(session *ftpSession, command, arg string) string {
	if reply, ok := session.openReply(command, arg); ok {
		return reply
	}
	if !session.loggedIn {
		return ftpNotLoggedInResponse
	}
	if reply, ok := s.transferReply(session, command, arg); ok {
		return reply
	}
	switch command {
	case "PWD":
		return "257 \"/\" is current directory.\r\n"
	case "TYPE":
		return handleFTPType(arg)
	case "SIZE":
		if arg == "" {
			return ftpSyntaxErrorResponse
		}
		return fmt.Sprintf("213 %d\r\n", ftpFileSize(arg))
	case "CWD":
		return handleFTPCwd(arg)
	case "CDUP":
		return "250 Directory successfully changed.\r\n"
	case "DELE":
		return handleFTPDele(arg)
	case "MKD":
		return handleFTPMkd(arg)
	case "RMD":
		return handleFTPRmd(arg)
	default:
		return "502 Command not implemented.\r\n"
	}
}

// openReply answers the commands a client may send before it logs in.
func (session *ftpSession) openReply(command, arg string) (string, bool) {
	switch command {
	case "USER":
		return session.userCommand(arg), true
	case "PASS":
		return session.pass(arg), true
	case "SYST":
		return fmt.Sprintf("215 %s\r\n", session.cfg.SystemType), true
	case "NOOP":
		return "200 NOOP ok.\r\n", true
	case "QUIT":
		return "221 Goodbye.\r\n", true
	case "HELP":
		return ftpHelpResponse, true
	default:
		return "", false
	}
}

// transferReply answers the commands that set up and start transfers.
func (s *ftpServer) transferReply(session *ftpSession, command, arg string) (string, bool) {
	switch command {
	case "PASV", "EPSV":
		return s.passive(session, command == "EPSV"), true
	case "PORT", "EPRT":
		parse := ftpParsePort
		if command == "EPRT" {
			parse = ftpParseEPRT
		}
		reply := session.active(parse(arg))
		if session.port.IsValid() {
			s.closeListener(session)
			s.dropIdleData(session)
		}
		return reply, true
	case "LIST", "NLST":
		return s.startTransfer(session, ftpListing(command == "NLST"), 0, false,
			"150 Here comes the directory listing.\r\n"), true
	case "RETR":
		if arg == "" {
			return ftpSyntaxErrorResponse, true
		}
		size := ftpFileSize(arg)
		return s.startTransfer(session, nil, size, false,
			fmt.Sprintf("150 Opening BINARY mode data connection for %s (%d bytes).\r\n", arg, size)), true
	case "STOR":
		if arg == "" {
			return ftpSyntaxErrorResponse, true
		}
		return s.startTransfer(session, nil, 0, true, "150 Ok to send data.\r\n"), true
	default:
		return "", false
	}
}

func (session *ftpSession) userCommand(arg string) string {
	if arg == "" {
		return ftpSyntaxErrorResponse
	}
	session.user, session.loggedIn = arg, false

	return "331 User name okay, need password.\r\n"
}

// pass logs the session in when the password belongs to the USER it named:
// any password for the anonymous account when the device allows it, the
// authored password for an authored account.
func (session *ftpSession) pass(password string) string {
	switch {
	case session.user == "":
		return "503 Login with USER first.\r\n"
	case session.cfg.AllowAnonymous && ftpAnonymous(session.user):
		session.loggedIn = true
	default:
		for _, user := range session.cfg.Users {
			if user.Username == session.user &&
				subtle.ConstantTimeCompare([]byte(user.Password), []byte(password)) == 1 {
				session.loggedIn = true
			}
		}
	}
	if !session.loggedIn {
		session.user = ""
		return "530 Login incorrect.\r\n"
	}

	return "230 User logged in, proceed.\r\n"
}

func ftpAnonymous(user string) bool {
	return strings.EqualFold(user, "anonymous") || strings.EqualFold(user, "ftp")
}

// passive opens a data port for the session's next transfer.
func (s *ftpServer) passive(session *ftpSession, extended bool) string {
	listen, ok := s.listen(session)
	if !ok {
		return "425 Can't open passive connection.\r\n"
	}
	port := listen.Port()
	if extended {
		return fmt.Sprintf("229 Entering Extended Passive Mode (|||%d|).\r\n", port)
	}
	address := listen.Addr().As4()

	return fmt.Sprintf("227 Entering Passive Mode (%d,%d,%d,%d,%d,%d).\r\n",
		address[0], address[1], address[2], address[3], port/ftpPortByteMultiply, port%ftpPortByteMultiply)
}

// active names the client endpoint the next transfer connects to. Only the
// client's own address is accepted, so the server cannot be bounced at a
// third host.
func (session *ftpSession) active(endpoint netip.AddrPort, ok bool) string {
	client, _ := netip.AddrFromSlice(session.route.client.To4())
	switch {
	case !ok:
		return ftpSyntaxErrorResponse
	case endpoint.Addr() != client || endpoint.Port() == 0:
		return "500 Illegal PORT command.\r\n"
	}
	session.port = endpoint

	return "200 PORT command successful.\r\n"
}

// ftpParsePort reads PORT's h1,h2,h3,h4,p1,p2.
func ftpParsePort(arg string) (netip.AddrPort, bool) {
	fields := strings.Split(arg, ",")
	if len(fields) != ftpPortFields {
		return netip.AddrPort{}, false
	}
	var values [ftpPortFields]byte
	for i, field := range fields {
		value, err := strconv.ParseUint(strings.TrimSpace(field), 10, 8)
		if err != nil {
			return netip.AddrPort{}, false
		}
		values[i] = byte(value)
	}
	address := netip.AddrFrom4([4]byte(values[:4]))

	return netip.AddrPortFrom(address, uint16(values[4])*ftpPortByteMultiply+uint16(values[5])), true
}

// ftpParseEPRT reads EPRT's |1|address|port| (RFC 2428); NIAC serves FTP
// over IPv4 only.
func ftpParseEPRT(arg string) (netip.AddrPort, bool) {
	if arg == "" {
		return netip.AddrPort{}, false
	}
	fields := strings.Split(arg, arg[:1])
	if len(fields) != 5 || fields[1] != "1" {
		return netip.AddrPort{}, false
	}
	address, err := netip.ParseAddr(fields[2])
	if err != nil || !address.Is4() {
		return netip.AddrPort{}, false
	}
	port, err := strconv.ParseUint(fields[3], 10, 16)
	if err != nil {
		return netip.AddrPort{}, false
	}

	return netip.AddrPortFrom(address, uint16(port)), true
}

const (
	ftpDefaultFile = 1 << 20
	// ftpMaxFile keeps a generated file's every byte within one 32-bit
	// sequence space.
	ftpMaxFile = 1 << 30
)

// ftpFileSize is the size of the generated file RETR serves for name: a
// name that states a size, such as 10MB.bin or 500KB, is that many bytes,
// and any other is ftpDefaultFile.
func ftpFileSize(name string) uint32 {
	base := path.Base(name)
	base = strings.ToUpper(strings.TrimSuffix(base, path.Ext(base)))
	unit := uint64(1)
	for _, suffix := range []struct {
		text  string
		bytes uint64
	}{{"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10}, {"B", 1}} {
		if trimmed, found := strings.CutSuffix(base, suffix.text); found {
			base, unit = trimmed, suffix.bytes
			break
		}
	}
	count, err := strconv.ParseUint(base, 10, 32)
	if err != nil || count*unit > ftpMaxFile {
		return ftpDefaultFile
	}

	return safeconv.Uint32FromUint64(count * unit)
}

// ftpListing is the LIST, or with names set the NLST, of the directory every
// account sees: generated files a tester downloads by name.
func ftpListing(names bool) []byte {
	var listing strings.Builder
	for _, name := range [...]string{"1MB.bin", "10MB.bin", "100MB.bin"} {
		if names {
			listing.WriteString(name + "\r\n")
			continue
		}
		fmt.Fprintf(&listing, "-rw-r--r--    1 ftp      ftp      %10d Jan 01 00:00 %s\r\n", ftpFileSize(name), name)
	}

	return []byte(listing.String())
}

func handleFTPType(arg string) string {
	if arg != "" {
		return fmt.Sprintf("200 Type set to %s.\r\n", arg)
	}

	return ftpSyntaxErrorResponse
}

func handleFTPCwd(arg string) string {
	if arg != "" {
		return "250 Directory successfully changed.\r\n"
	}

	return ftpSyntaxErrorResponse
}

// handleFTPDele finds nothing to delete: uploads are received and dropped.
func handleFTPDele(arg string) string {
	if arg != "" {
		return fmt.Sprintf("550 %s: No such file or directory.\r\n", arg)
	}

	return ftpSyntaxErrorResponse
}

func handleFTPMkd(arg string) string {
	if arg != "" {
		return "257 Directory created.\r\n"
	}

	return ftpSyntaxErrorResponse
}

func handleFTPRmd(arg string) string {
	if arg != "" {
		return "250 Directory deleted.\r\n"
	}

	return ftpSyntaxErrorResponse
}
