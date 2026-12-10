package protocols

import (
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const ftpTestBanner = "220 JD FTP Server Ready"

func ftpTestServer() *config.FTPConfig {
	return &config.FTPConfig{Enabled: true, WelcomeBanner: ftpTestBanner, SystemType: "UNIX Type: L8"}
}

// ftpTestKey is a control connection from the test client to the device.
func ftpTestKey(port uint16) streamKey {
	return streamKey{
		client: netip.MustParseAddrPort(serviceClientAddress + ":" + strconv.Itoa(int(port))),
		server: netip.MustParseAddrPort("10.20.30.45:21"),
	}
}

func ftpTestRoute(cfg *config.FTPConfig) tcpRoute {
	return tcpRoute{
		device: ftpTestNode(cfg), client: net.ParseIP(serviceClientAddress).To4(),
		server: net.IPv4(10, 20, 30, 45).To4(),
	}
}

// ftpTestSession is a control connection to a server, its client's next
// sequence number and the server's.
type ftpTestSession struct {
	t          *testing.T
	server     *ftpServer
	key        streamKey
	route      tcpRoute
	clientNext uint32
	serverNext uint32
	now        time.Time
}

func newFTPTestSession(t *testing.T, cfg *config.FTPConfig) *ftpTestSession {
	t.Helper()
	server := newFTPServer()
	isn := uint32(5000)
	server.isn = func() uint32 { isn += 1000; return isn }

	return &ftpTestSession{
		t: t, server: server, key: ftpTestKey(40000), route: ftpTestRoute(cfg),
		clientNext: 101, serverNext: 1, now: time.Unix(1_700_000_000, 0),
	}
}

// command sends lines on the control connection and returns the reply and
// what the server sent on data connections.
func (c *ftpTestSession) command(lines string) (string, []ftpSend) {
	c.t.Helper()
	segment := &layers.TCP{Seq: c.clientNext, Ack: c.serverNext, ACK: true}
	segment.Payload = []byte(lines)
	reply, consumed, _, sends := c.server.answer(c.key, c.route, segment, []byte(lines), c.now)
	if consumed != len(lines) {
		c.t.Fatalf("%q: consumed %d of %d bytes", lines, consumed, len(lines))
	}
	c.clientNext += uint32(len(lines))
	c.serverNext += uint32(len(reply))

	return string(reply), sends
}

func (c *ftpTestSession) login() {
	c.t.Helper()
	if reply, _ := c.command(
		"USER anonymous\r\nPASS guest@\r\n",
	); !strings.HasSuffix(
		reply,
		"230 User logged in, proceed.\r\n",
	) {
		c.t.Fatalf("anonymous login answered %q", reply)
	}
}

func ftpAnonymousServer() *config.FTPConfig {
	cfg := ftpTestServer()
	cfg.AllowAnonymous = true

	return cfg
}

func TestFTPAnswer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		stream   string
		want     string
		consumed int
		ended    bool
	}{
		{name: "user", stream: "USER anonymous\r\n", want: "331 User name okay, need password.\r\n", consumed: 16},
		{name: "lower case and bare LF", stream: "syst\n", want: "215 UNIX Type: L8\r\n", consumed: 5},
		{
			name:     "two commands in one segment",
			stream:   "USER anonymous\r\nPASS guest@\r\n",
			want:     "331 User name okay, need password.\r\n230 User logged in, proceed.\r\n",
			consumed: 29,
		},
		{name: "missing argument", stream: "USER\r\n", want: ftpSyntaxErrorResponse, consumed: 6},
		{name: "login first", stream: "PWD\r\n", want: ftpNotLoggedInResponse, consumed: 5},
		{
			name:     "unknown command",
			stream:   "SITE CHMOD 777 x\r\n",
			want:     ftpNotLoggedInResponse,
			consumed: 18,
		},
		{name: "empty line is skipped", stream: "\r\nNOOP\r\n", want: "200 NOOP ok.\r\n", consumed: 8},
		{name: "partial line waits", stream: "USER anon"},
		{
			name:     "quit ends the conversation",
			stream:   "QUIT\r\nNOOP\r\n",
			want:     "221 Goodbye.\r\n",
			consumed: 6,
			ended:    true,
		},
		{
			name:     "overlong line ends the conversation",
			stream:   strings.Repeat("A", ftpMaxCommandLine+1),
			want:     "500 Command line too long.\r\n",
			consumed: ftpMaxCommandLine + 1,
			ended:    true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := newFTPServer()
			segment := &layers.TCP{Seq: 101, Ack: 1, ACK: true}
			answer, consumed, ended, _ := server.answer(
				ftpTestKey(40000), ftpTestRoute(ftpAnonymousServer()), segment, []byte(test.stream), time.Now(),
			)
			if string(answer) != test.want || consumed != test.consumed || ended != test.ended {
				t.Errorf("answer(%q) = %q, %d, %v; want %q, %d, %v",
					test.stream, answer, consumed, ended, test.want, test.consumed, test.ended)
			}
		})
	}
}

// Logged in, the session answers the commands a client sends before its
// first transfer.
func TestFTPAnswerLoggedIn(t *testing.T) {
	t.Parallel()

	tests := []struct{ command, want string }{
		{"RETR\r\n", ftpSyntaxErrorResponse},
		{"PASV\r\n", "227 Entering Passive Mode (10,20,30,45,78,32).\r\n"},
		{"EPSV\r\n", "229 Entering Extended Passive Mode (|||20000|).\r\n"},
		{"SIZE pub/10MB.bin\r\n", "213 10485760\r\n"},
		{"SIZE readme.txt\r\n", "213 1048576\r\n"},
		{"RETR 1MB.bin\r\n", "425 Use PORT or PASV first.\r\n"},
		{"PORT 192,0,2,9,156,64\r\n", "200 PORT command successful.\r\n"},
		{"PORT 198,51,100,7,156,64\r\n", "500 Illegal PORT command.\r\n"},
		{"PORT 192,0,2,9,156\r\n", ftpSyntaxErrorResponse},
		{"EPRT |1|192.0.2.9|40000|\r\n", "200 PORT command successful.\r\n"},
		{"EPRT |1|198.51.100.7|40000|\r\n", "500 Illegal PORT command.\r\n"},
		{"EPRT |2|2001:db8::9|40000|\r\n", ftpSyntaxErrorResponse},
		{"DELE upload.bin\r\n", "550 upload.bin: No such file or directory.\r\n"},
		{"SITE CHMOD 777 x\r\n", "502 Command not implemented.\r\n"},
	}
	for _, test := range tests {
		t.Run(strings.TrimSpace(test.command), func(t *testing.T) {
			t.Parallel()
			session := newFTPTestSession(t, ftpAnonymousServer())
			session.login()
			if reply, _ := session.command(test.command); reply != test.want {
				t.Errorf("%q answered %q, want %q", strings.TrimSpace(test.command), reply, test.want)
			}
		})
	}
}

// PASS logs in only the account the device authors, or the anonymous one
// when it allows anonymous login.
func TestFTPLogin(t *testing.T) {
	t.Parallel()

	accounts := &config.FTPConfig{
		Enabled: true, SystemType: "UNIX Type: L8",
		Users: []config.FTPUser{{Username: "tester", Password: "netally"}},
	}
	tests := []struct {
		name  string
		cfg   *config.FTPConfig
		login string
		want  string
	}{
		{"authored account", accounts, "USER tester\r\nPASS netally\r\n", "230 User logged in, proceed.\r\n"},
		{"wrong password", accounts, "USER tester\r\nPASS guess\r\n", "530 Login incorrect.\r\n"},
		{"unknown account", accounts, "USER root\r\nPASS netally\r\n", "530 Login incorrect.\r\n"},
		{"anonymous refused", accounts, "USER anonymous\r\nPASS guest@\r\n", "530 Login incorrect.\r\n"},
		{"anonymous allowed", ftpAnonymousServer(), "USER ftp\r\nPASS x\r\n", "230 User logged in, proceed.\r\n"},
		{"pass before user", accounts, "PASS netally\r\n", "503 Login with USER first.\r\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			session := newFTPTestSession(t, test.cfg)
			reply, _ := session.command(test.login)
			if !strings.HasSuffix(reply, test.want) {
				t.Fatalf("%q answered %q, want it to end %q", test.login, reply, test.want)
			}
			listing, _ := session.command("LIST\r\n")
			if loggedIn := test.want[:3] == "230"; loggedIn == (listing == ftpNotLoggedInResponse) {
				t.Errorf("after %q, LIST answered %q", test.login, listing)
			}
		})
	}
}

func TestFTPFileSize(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]uint32{
		"1MB.bin": 1 << 20, "/pub/10MB.bin": 10 << 20, "500KB": 500 << 10, "1g.dat": 1 << 30, "2g.dat": ftpDefaultFile,
		"3000B": 3000, "4096": 4096, "readme.txt": ftpDefaultFile, "8GB.bin": ftpDefaultFile, "MB": ftpDefaultFile,
	} {
		if got := ftpFileSize(name); got != want {
			t.Errorf("ftpFileSize(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestFTPListing(t *testing.T) {
	t.Parallel()

	if got, want := string(ftpListing(true)), "1MB.bin\r\n10MB.bin\r\n100MB.bin\r\n"; got != want {
		t.Errorf("NLST = %q, want %q", got, want)
	}
	list := string(ftpListing(false))
	if !strings.Contains(list, "    10485760 Jan 01 00:00 10MB.bin\r\n") || strings.Count(list, "\r\n") != 3 {
		t.Errorf("LIST = %q, want a line per file with its size", list)
	}
}

// ftpTestDataKey is the data connection a client opens from port to the
// server's port.
func ftpTestDataKey(clientPort, serverPort uint16) streamKey {
	return streamKey{
		client: netip.MustParseAddrPort(serviceClientAddress + ":" + strconv.Itoa(int(clientPort))),
		server: netip.MustParseAddrPort("10.20.30.45:" + strconv.Itoa(int(serverPort))),
	}
}

// ftpSegments flattens sends to the segments on the connection from server
// port to client port.
func ftpSegments(sends []ftpSend, serverPort, clientPort uint16) []tcpSegment {
	var out []tcpSegment
	for _, send := range sends {
		for _, segment := range send.segments {
			if segment.tcp.SrcPort == layers.TCPPort(serverPort) && segment.tcp.DstPort == layers.TCPPort(clientPort) {
				out = append(out, segment)
			}
		}
	}

	return out
}

// ftpMSS is a SYN's MSS option.
func ftpMSS(mss uint16) []layers.TCPOption {
	return []layers.TCPOption{{
		OptionType: layers.TCPOptionKindMSS, OptionLength: 4, OptionData: []byte{byte(mss >> 8), byte(mss)},
	}}
}

// A passive download: the client connects to the PASV port, RETR sends the
// generated file within the client's window with the FIN on its last
// segment, and once the client has every byte 226 follows the 150 on the
// control connection.
func TestFTPPassiveDownload(t *testing.T) {
	t.Parallel()

	for _, connectFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "connect then RETR", false: "RETR then connect"}[connectFirst], func(t *testing.T) {
			t.Parallel()
			testFTPPassiveDownload(t, connectFirst)
		})
	}
}

func testFTPPassiveDownload(t *testing.T, connectFirst bool) {
	t.Helper()
	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	session.command("TYPE I\r\n")
	session.command("PASV\r\n")
	dataKey := ftpTestDataKey(41000, ftpPassivePortBase)
	if connectFirst {
		if early := session.connectPassive(dataKey); len(early) != 0 {
			t.Fatalf("an idle data connection sent %+v", early)
		}
	}
	reply, sends := session.command("RETR 2500B.bin\r\n")
	if reply != "150 Opening BINARY mode data connection for 2500B.bin (2500 bytes).\r\n" {
		t.Fatalf("RETR answered %q", reply)
	}
	if !connectFirst {
		if len(sends) != 0 {
			t.Fatalf("RETR sent %+v before the client connected", sends)
		}
		sends = session.connectPassive(dataKey)
	}
	session.assertDownload(dataKey, ftpSegments(sends, ftpPassivePortBase, 41000))
	if again, _ := session.command("RETR 1MB.bin\r\n"); again != "425 Use PORT or PASV first.\r\n" {
		t.Errorf("a second RETR on the same PASV answered %q", again)
	}
}

// connectPassive opens the data connection from client sequence 7000 with
// a 1000-byte MSS and a 2500-byte window, and returns what the handshake's ACK sent.
func (c *ftpTestSession) connectPassive(key streamKey) []ftpSend {
	const window = 2500
	c.t.Helper()
	synACK := ftpSegments(c.dataSegment(key, &layers.TCP{
		SYN: true, Seq: 7000, Window: window, Options: ftpMSS(1000),
	}), ftpPassivePortBase, key.client.Port())
	if len(synACK) != 1 || !synACK[0].tcp.SYN || synACK[0].tcp.Ack != 7001 {
		c.t.Fatalf("data SYN answered %+v, want a SYN-ACK", synACK)
	}

	return c.dataSegment(key, &layers.TCP{ACK: true, Seq: 7001, Ack: synACK[0].tcp.Seq + 1, Window: window})
}

// assertDownload follows a 2500-byte download through a 2500-byte window
// from its first segments, sent, to the 226 and the client's close.
func (c *ftpTestSession) assertDownload(key streamKey, sent []tcpSegment) {
	t := c.t
	t.Helper()
	// A 2500-byte window holds two 1000-byte segments.
	if len(sent) != 2 || len(sent[0].payload) != 1000 || sent[1].tcp.Seq != sent[0].tcp.Seq+1000 {
		t.Fatalf("the download opened with %d segments, want two of 1000 bytes", len(sent))
	}
	first := sent[0].tcp.Seq
	last := ftpSegments(c.dataSegment(key, &layers.TCP{ACK: true, Seq: 7001, Ack: first + 2000, Window: 2500}),
		ftpPassivePortBase, key.client.Port())
	if len(last) != 1 || len(last[0].payload) != 500 || !last[0].tcp.FIN {
		t.Fatalf("the window's ACK sent %+v, want the last 500 bytes with the FIN", last)
	}
	control := ftpSegments(c.dataSegment(key, &layers.TCP{ACK: true, Seq: 7001, Ack: first + 2501, Window: 2500}),
		21, 40000)
	if len(control) != 1 || string(control[0].payload) != "226 Transfer complete.\r\n" ||
		control[0].tcp.Seq != c.serverNext || control[0].tcp.Ack != c.clientNext {
		t.Fatalf("the last ACK sent %+v, want 226 at %d acknowledging %d", control, c.serverNext, c.clientNext)
	}
	closed := ftpSegments(c.dataSegment(key, &layers.TCP{ACK: true, FIN: true, Seq: 7001, Ack: first + 2501}),
		ftpPassivePortBase, key.client.Port())
	if len(closed) != 1 || closed[0].tcp.Ack != 7002 || closed[0].tcp.FIN {
		t.Errorf("the client's FIN answered %+v, want its ACK", closed)
	}
}

// dataSegment hands the server a client segment on a data connection.
func (c *ftpTestSession) dataSegment(key streamKey, segment *layers.TCP) []ftpSend {
	c.t.Helper()
	segment.SrcPort, segment.DstPort = layers.TCPPort(key.client.Port()), layers.TCPPort(key.server.Port())
	route := c.route
	sends, reset := c.server.receiveData(key, segment, len(segment.Payload), route, c.now)
	if reset {
		c.t.Fatalf("segment %+v was reset", segment)
	}

	return sends
}

// LIST over an active connection: the server connects from port 20 to the
// client's PORT, retrying its SYN, and sends the listing once connected.
func TestFTPActiveList(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	session.command("PORT 192,0,2,9,160,40\r\n") // 41000
	reply, sends := session.command("LIST\r\n")
	if reply != "150 Here comes the directory listing.\r\n" {
		t.Fatalf("LIST answered %q", reply)
	}
	syn := ftpSegments(sends, TCPPortFTPData, 41000)
	if len(syn) != 1 || !syn[0].tcp.SYN || syn[0].tcp.ACK {
		t.Fatalf("LIST sent %+v, want a SYN from port 20", syn)
	}
	retried, open := session.server.tick(session.now.Add(ftpSYNTimeout + time.Millisecond))
	if again := ftpSegments(
		retried,
		TCPPortFTPData,
		41000,
	); !open || len(again) != 1 ||
		again[0].tcp.Seq != syn[0].tcp.Seq {
		t.Fatalf("an unanswered SYN was followed by %+v, want it again", again)
	}
	dataKey := ftpTestDataKey(41000, TCPPortFTPData)
	sent := ftpSegments(session.dataSegment(dataKey, &layers.TCP{
		SYN: true, ACK: true, Seq: 9000, Ack: syn[0].tcp.Seq + 1, Window: 65535, Options: ftpMSS(1460),
	}), TCPPortFTPData, 41000)
	listing := ftpListing(false)
	if len(sent) != 2 || sent[0].tcp.Ack != 9001 || len(sent[0].payload) != 0 ||
		string(sent[1].payload) != string(listing) || !sent[1].tcp.FIN {
		t.Fatalf("the SYN-ACK answered %+v, want an ACK then the listing with the FIN", sent)
	}
	done := session.dataSegment(
		dataKey,
		&layers.TCP{ACK: true, Seq: 9001, Ack: sent[1].tcp.Seq + uint32(len(listing)) + 1},
	)
	if control := ftpSegments(
		done,
		21,
		40000,
	); len(control) != 1 ||
		string(control[0].payload) != "226 Transfer complete.\r\n" {
		t.Errorf("the listing's ACK sent %+v, want 226", control)
	}
}

// An active connection the client never answers fails the transfer.
func TestFTPActiveConnectFails(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	session.command("EPRT |1|192.0.2.9|41000|\r\n")
	session.command("RETR 1MB.bin\r\n")
	var control []tcpSegment
	for attempt := 1; attempt <= ftpSYNAttempts; attempt++ {
		sends, _ := session.server.tick(session.now.Add(time.Duration(attempt) * (ftpSYNTimeout + time.Millisecond)))
		control = append(control, ftpSegments(sends, 21, 40000)...)
	}
	if len(control) != 1 || string(control[0].payload) != "425 Can't open data connection.\r\n" {
		t.Fatalf("an unanswered active connection sent %+v on the control connection, want 425", control)
	}
	if _, open := session.server.tick(session.now.Add(time.Hour)); open {
		t.Error("the failed data connection is still open")
	}
}

// An upload is acknowledged as it arrives, counted by the IP header when
// the capture cut a superframe short, and the client's FIN completes it.
func TestFTPUpload(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	session.command("EPSV\r\n")
	dataKey := ftpTestDataKey(41000, ftpPassivePortBase)
	synACK := ftpSegments(session.dataSegment(dataKey, &layers.TCP{SYN: true, Seq: 100}), ftpPassivePortBase, 41000)
	session.dataSegment(dataKey, &layers.TCP{ACK: true, Seq: 101, Ack: synACK[0].tcp.Seq + 1})
	if reply, _ := session.command("STOR results.bin\r\n"); reply != "150 Ok to send data.\r\n" {
		t.Fatalf("STOR answered %q", reply)
	}
	segment := &layers.TCP{ACK: true, PSH: true, Seq: 101, Ack: synACK[0].tcp.Seq + 1}
	segment.Payload = make([]byte, 1000)
	segment.SrcPort, segment.DstPort = 41000, ftpPassivePortBase
	sends, _ := session.server.receiveData(dataKey, segment, 3000, session.route, session.now)
	if ack := ftpSegments(sends, ftpPassivePortBase, 41000); len(ack) != 1 || ack[0].tcp.Ack != 3101 {
		t.Fatalf("3000 bytes answered %+v, want an ACK of 3101", ack)
	}
	gap := &layers.TCP{ACK: true, Seq: 9999, Ack: synACK[0].tcp.Seq + 1}
	gap.Payload = []byte("late")
	if out := ftpSegments(
		session.dataSegment(dataKey, gap),
		ftpPassivePortBase,
		41000,
	); len(out) != 1 ||
		out[0].tcp.Ack != 3101 {
		t.Error("a segment out of order went unanswered, want a duplicate ACK")
	}
	finished := session.dataSegment(dataKey, &layers.TCP{ACK: true, FIN: true, Seq: 3101, Ack: synACK[0].tcp.Seq + 1})
	if fin := ftpSegments(
		finished,
		ftpPassivePortBase,
		41000,
	); len(fin) != 1 || !fin[0].tcp.FIN ||
		fin[0].tcp.Ack != 3102 {
		t.Errorf("the client's FIN answered %+v, want our FIN acknowledging 3102", fin)
	}
	if control := ftpSegments(
		finished,
		21,
		40000,
	); len(control) != 1 ||
		string(control[0].payload) != "226 Transfer complete.\r\n" {
		t.Errorf("the upload's end sent %+v on the control connection, want 226", control)
	}
}

// A data connection the client resets mid-download fails the transfer with
// 426, and a lost segment is sent again from the first byte the client lacks.
func TestFTPDownloadLossAndReset(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	session.command("PASV\r\n")
	dataKey := ftpTestDataKey(41000, ftpPassivePortBase)
	synACK := ftpSegments(
		session.dataSegment(dataKey, &layers.TCP{SYN: true, Seq: 100, Window: 4000, Options: ftpMSS(1000)}),
		ftpPassivePortBase,
		41000,
	)
	session.dataSegment(dataKey, &layers.TCP{ACK: true, Seq: 101, Ack: synACK[0].tcp.Seq + 1, Window: 4000})
	_, sends := session.command("RETR 1MB.bin\r\n")
	sent := ftpSegments(sends, ftpPassivePortBase, 41000)
	if len(sent) != 4 {
		t.Fatalf("RETR sent %d segments into a 4000-byte window, want 4", len(sent))
	}
	resent, _ := session.server.tick(session.now.Add(tcpRetransmitTimeout + time.Millisecond))
	if again := ftpSegments(resent, ftpPassivePortBase, 41000); len(again) == 0 || again[0].tcp.Seq != sent[0].tcp.Seq {
		t.Fatalf("after the retransmission timeout the server sent %+v, want the first segment again", again)
	}
	lost := session.dataSegment(dataKey, &layers.TCP{RST: true, Seq: 101})
	if control := ftpSegments(lost, 21, 40000); len(control) != 1 ||
		string(control[0].payload) != "426 Connection closed; transfer aborted.\r\n" {
		t.Errorf("the reset sent %+v on the control connection, want 426", control)
	}
}

// A passive port takes one connection, from the session's own client.
func TestFTPPassivePortRefusesOthers(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	session.command("PASV\r\n")
	stranger := streamKey{
		client: netip.MustParseAddrPort("198.51.100.7:41000"), server: ftpTestDataKey(0, ftpPassivePortBase).server,
	}
	segment := &layers.TCP{SYN: true, Seq: 100, SrcPort: 41000, DstPort: ftpPassivePortBase}
	sends, _ := session.server.receiveData(stranger, segment, 0, session.route, session.now)
	if reply := ftpSegments(sends, ftpPassivePortBase, 41000); len(reply) != 1 || !reply[0].tcp.RST {
		t.Errorf("another host's SYN answered %+v, want RST", reply)
	}
	segment = &layers.TCP{ACK: true, Seq: 100, SrcPort: 41000, DstPort: ftpPassivePortBase}
	segment.Payload = []byte("x")
	if _, reset := session.server.receiveData(stranger, segment, 1, session.route, session.now); !reset {
		t.Error("data on no connection was not reset")
	}
	session.server.closeSession(session.key)
	if _, ok := session.server.servesData(ftpTestDataKey(41000, ftpPassivePortBase)); ok {
		t.Error("the passive port outlived its session")
	}
}

func TestFTPGreeting(t *testing.T) {
	t.Parallel()

	for _, banner := range []string{ftpTestBanner, ftpTestBanner + "\r\n"} {
		if got := ftpGreeting(banner); got != ftpTestBanner+"\r\n" {
			t.Errorf("ftpGreeting(%q) = %q, want one CRLF", banner, got)
		}
	}
}

func ftpTestNode(ftp *config.FTPConfig) *config.Device {
	return &config.Device{
		Name:        "NTH-PRN-B01-F01-05",
		MACAddress:  net.HardwareAddr{0x00, 0x00, 0xbc, 0x00, 0x00, 0x07},
		IPAddresses: []net.IP{net.ParseIP("10.20.30.45")},
		FTPConfig:   ftp,
	}
}

// The server speaks first: the ACK that completes the handshake gets the
// authored greeting, once, and each command line after it is answered.
func TestTCPHandlerServesFTP(t *testing.T) {
	conversation := newServiceConversation(t, ftpTestNode(ftpTestServer()), TCPPortFTP)
	synACK := conversation.reply(&layers.TCP{SYN: true, Seq: 100})
	if synACK == nil || !synACK.SYN || !synACK.ACK || synACK.Ack != 101 {
		t.Fatalf("SYN answered with %+v, want a SYN-ACK acknowledging 101", synACK)
	}
	greeting := conversation.reply(&layers.TCP{ACK: true, Seq: 101, Ack: synACK.Seq + 1})
	if greeting == nil || string(greeting.Payload) != ftpTestBanner+"\r\n" || greeting.Seq != synACK.Seq+1 {
		t.Fatalf("handshake ACK answered with %+v, want %q", greeting, ftpTestBanner)
	}
	next := synACK.Seq + 1 + uint32(len(greeting.Payload))
	if again := conversation.reply(&layers.TCP{ACK: true, Seq: 101, Ack: next}); again != nil {
		t.Errorf("a second bare ACK answered with %+v, want nothing", again)
	}
	user := conversation.reply(
		&layers.TCP{ACK: true, PSH: true, Seq: 101, Ack: next, Payload: []byte("USER anonymous\r\n")},
	)
	if user == nil || string(user.Payload) != "331 User name okay, need password.\r\n" ||
		user.Seq != next || user.Ack != 117 {
		t.Errorf("USER answered with %+v, want 331 at %d acknowledging 117", user, next)
	}
}

// A device without FTP keeps the closed-port RST, as does one whose FTP is
// switched off.
func TestTCPHandlerFTPClosedWithoutIt(t *testing.T) {
	for _, ftp := range []*config.FTPConfig{nil, {WelcomeBanner: ftpTestBanner}} {
		device := ftpTestNode(ftp)
		if reply := serviceReply(t, device, TCPPortFTP, &layers.TCP{SYN: true, Seq: 500}); reply == nil ||
			!reply.RST {
			t.Errorf("FTP %+v: SYN answered with %+v, want RST", ftp, reply)
		}
	}
}

// A session holds no more data connections than its transfer needs: a new
// PASV replaces a connection the client opened and never used.
func TestFTPDataConnectionsBoundedPerSession(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	for attempt := range 50 {
		session.command("PASV\r\n")
		key := ftpTestDataKey(uint16(41000+attempt), ftpPassivePortBase)
		session.dataSegment(key, &layers.TCP{SYN: true, Seq: 100})
	}
	if open := len(session.server.data); open != 1 {
		t.Errorf("50 unused passive connections left %d open, want 1", open)
	}
	// The last one carries the next transfer.
	if reply, _ := session.command("LIST\r\n"); reply != "150 Here comes the directory listing.\r\n" {
		t.Errorf("LIST answered %q", reply)
	}
}

// A data connection the client closed unused is not the next transfer's.
func TestFTPClosedDataConnectionIsNotReused(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	session.command("PASV\r\n")
	first := ftpTestDataKey(41000, ftpPassivePortBase)
	session.connectPassive(first)
	session.dataSegment(first, &layers.TCP{ACK: true, FIN: true, Seq: 7001})
	if session.server.sessions[session.key].accepted != nil {
		t.Fatal("the closed connection is still the session's accepted one")
	}
	session.command("PASV\r\n")
	if reply, _ := session.command("RETR 2500B.bin\r\n"); !strings.HasPrefix(reply, "150 ") {
		t.Fatalf("RETR answered %q", reply)
	}
	second := ftpTestDataKey(41001, ftpPassivePortBase)
	session.assertDownload(second, ftpSegments(session.connectPassive(second), ftpPassivePortBase, 41001))
}

// Past ftpMaxDataConns a new data connection is refused, whatever the
// session count.
func TestFTPDataConnectionsBoundedGlobally(t *testing.T) {
	t.Parallel()

	session := newFTPTestSession(t, ftpAnonymousServer())
	session.login()
	busy := &ftpTransfer{}
	for index := range ftpMaxDataConns {
		key := ftpTestDataKey(uint16(50000+index), ftpPassivePortBase+1)
		session.server.data[key] = &ftpData{
			key: key, session: session.server.sessions[session.key],
			transfer: busy, lastSeen: session.now,
		}
	}
	session.command("PASV\r\n")
	segment := &layers.TCP{SYN: true, Seq: 100, SrcPort: 41000, DstPort: ftpPassivePortBase}
	sends, _ := session.server.receiveData(
		ftpTestDataKey(41000, ftpPassivePortBase),
		segment,
		0,
		session.route,
		session.now,
	)
	if reply := ftpSegments(sends, ftpPassivePortBase, 41000); len(reply) != 1 || !reply[0].tcp.RST {
		t.Errorf("a data connection past the cap answered %+v, want RST", reply)
	}
	if open := len(session.server.data); open != ftpMaxDataConns {
		t.Errorf("%d data connections open, want the cap %d", open, ftpMaxDataConns)
	}
}
