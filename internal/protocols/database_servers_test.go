package protocols

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

func databaseStack(t *testing.T) *Stack {
	t.Helper()
	stack := NewStack(nil, &config.Config{Devices: []config.Device{{
		Name: "db-1", MACAddress: mustForwardingMAC(t, "02:00:00:00:00:01"),
		IPAddresses: []net.IP{net.ParseIP("10.0.0.1"), net.ParseIP("2001:db8::1")},
		Services:    []string{converter.ServiceMySQL, converter.ServicePostgreSQL, converter.ServiceMSSQL},
	}}}, logging.NewDebugConfig(DebugLevelVerbose))
	directory := t.TempDir()
	stack.tcpHandler.databases.certificate = func(device *config.Device) (tls.Certificate, error) {
		return loadOrCreateDeviceCertificateIn(directory, device)
	}
	return stack
}

// testLog collects what the test logs.
type testLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *testLog) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(line)
}

func (l *testLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// captureLog collects both kinds of log at every level.
func captureLog(t *testing.T) *testLog {
	t.Helper()
	log := &testLog{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	logging.SetOutput(log)
	logging.SetErrorOutput(log)
	t.Cleanup(func() {
		slog.SetDefault(previous)
		logging.SetOutput(nil)
		logging.SetErrorOutput(nil)
	})
	return log
}

func mysqlLoginMessage(user, password string) []byte {
	login := binary.LittleEndian.AppendUint32(nil, mysqlCapabilitiesLow)
	login = append(login, make([]byte, mysqlTLSRequest-len(login))...)
	login = append(append(login, user...), 0, safeconv.Byte(len(password)))
	return append(login, password...)
}

func TestMySQLRefusesEveryLogin(t *testing.T) {
	log := captureLog(t)
	for _, tt := range []struct {
		server, password, want string
		secure                 bool
	}{
		{"10.0.0.1:3306", "", "Access denied for user 'root'@'10.0.0.10' (using password: NO)", false},
		{"10.0.0.1:3306", "geheim", "Access denied for user 'root'@'10.0.0.10' (using password: YES)", true},
		{"[2001:db8::1]:3306", "geheim", "(using password: YES)", true},
	} {
		var client io.ReadWriter = webClient(t, databaseStack(t), tt.server)
		_, greeting, err := readMySQL(client)
		if err != nil || greeting[0] != mysqlProtocol || !bytes.Contains(greeting, []byte(mysqlVersion+"\x00")) {
			t.Fatalf("%s: greeting %q, %v", tt.server, greeting, err)
		}
		sequence := byte(1)
		if tt.secure {
			request := binary.LittleEndian.AppendUint32(nil, mysqlClientTLS)
			request = append(request, make([]byte, mysqlTLSRequest-len(request))...)
			if err = writeMySQL(client, sequence, request); err != nil {
				t.Fatal(err)
			}
			client = tls.Client(client.(net.Conn), &tls.Config{InsecureSkipVerify: true})
			sequence++
		}
		if err = writeMySQL(client, sequence, mysqlLoginMessage("root", tt.password)); err != nil {
			t.Fatal(err)
		}
		number, refusal, err := readMySQL(client)
		if err != nil || number != sequence+1 {
			t.Fatalf("%s: message %d, %v", tt.server, number, err)
		}
		if !bytes.HasPrefix(refusal, []byte("\xFF\x15\x04#28000")) || !strings.HasSuffix(string(refusal), tt.want) {
			t.Errorf("%s: refusal %q, want %q", tt.server, refusal, tt.want)
		}
	}
	wantNoLogin(t, log, "root")
}

func postgresStart(version uint32, parameters string) []byte {
	start := binary.BigEndian.AppendUint32(nil, safeconv.Uint32(postgresHeaderSize+len(parameters)))
	return append(binary.BigEndian.AppendUint32(start, version), parameters...)
}

// refusedPostgresLogin logs in as SCRAM wants it and returns the refusal.
func refusedPostgresLogin(t *testing.T, client io.ReadWriter, version uint32, user string) string {
	t.Helper()
	start := postgresStart(version, "database\x00shop\x00user\x00"+user+"\x00\x00")
	if _, err := client.Write(start); err != nil {
		t.Fatal(err)
	}
	if version > postgresProtocol<<postgresMajorShift {
		if got := string(readPostgresAnswer(t, client, 'v')); got != "\x00\x03\x00\x00\x00\x00\x00\x00" {
			t.Errorf("version offered: %q", got)
		}
	}
	if user == "" {
		return string(readPostgresAnswer(t, client, 'E'))
	}
	if got := string(readPostgresAnswer(t, client, 'R')); got != "\x00\x00\x00\x0aSCRAM-SHA-256\x00\x00" {
		t.Fatalf("question for the password %q", got)
	}
	first := []byte("SCRAM-SHA-256\x00\x00\x00\x00\x09n,,n=,r=abc")
	if err := writePostgres(client, postgresPassword, first); err != nil {
		t.Fatal(err)
	}
	challenge := string(readPostgresAnswer(t, client, 'R'))
	if !strings.HasPrefix(challenge, "\x00\x00\x00\x0br=abc") || !strings.HasSuffix(challenge, ",i=4096") {
		t.Fatalf("challenge %q", challenge)
	}
	if err := writePostgres(client, postgresPassword, []byte("c=biws,r=abc,p=geheim")); err != nil {
		t.Fatal(err)
	}
	return string(readPostgresAnswer(t, client, 'E'))
}

func TestPostgresRefusesEveryLogin(t *testing.T) {
	const want = "SFATAL\x00VFATAL\x00C28P01\x00Mpassword authentication failed for user \"root\"\x00\x00"
	const version = postgresProtocol << postgresMajorShift
	log := captureLog(t)
	for _, server := range []string{"10.0.0.1:5432", "[2001:db8::1]:5432"} {
		if got := refusedPostgresLogin(t, webClient(t, databaseStack(t), server), version, "root"); got != want {
			t.Errorf("%s: refusal %q, want %q", server, got, want)
		}
		wire := webClient(t, databaseStack(t), server)
		for _, request := range []uint32{postgresGSSRequest, postgresTLSRequest} {
			if _, err := wire.Write(postgresStart(request, "")); err != nil {
				t.Fatal(err)
			}
		}
		if got := string(readBytes(t, wire, 2)); got != "NS" {
			t.Fatalf("%s: answers to GSS and TLS: %q", server, got)
		}
		encrypted := tls.Client(wire, &tls.Config{InsecureSkipVerify: true})
		if got := refusedPostgresLogin(t, encrypted, version, "root"); got != want {
			t.Errorf("%s: refusal over TLS %q, want %q", server, got, want)
		}
	}
	wantNoLogin(t, log, "root")
}

// wantNoLogin checks that the log was on and names neither user nor password.
func wantNoLogin(t *testing.T, log *testLog, user string) {
	t.Helper()
	text := log.String()
	if !strings.Contains(text, "TCP packet") || strings.Contains(text, user) || strings.Contains(text, "geheim") {
		t.Errorf("the log is empty or has the login: %s", text)
	}
}

func TestPostgresNamesTheUserAsItCame(t *testing.T) {
	const version = postgresProtocol << postgresMajorShift
	for _, tt := range []struct {
		version    uint32
		user, want string
	}{
		{version, `se"ñor`, "C28P01\x00Mpassword authentication failed for user \"se\"ñor\""},
		{version, strings.Repeat("x", 100), `for user "` + strings.Repeat("x", 63) + `"`},
		{version, strings.Repeat("ñ", 100), `for user "` + strings.Repeat("ñ", 31) + `"`},
		{version + 2, "root", `for user "root"`},
		{version, "", "C28000\x00Mno PostgreSQL user name specified in startup packet"},
	} {
		got := refusedPostgresLogin(t, webClient(t, databaseStack(t), "10.0.0.1:5432"), tt.version, tt.user)
		if !strings.HasSuffix(got, tt.want+"\x00\x00") {
			t.Errorf("refusal %q, want %q", got, tt.want)
		}
	}
}

// A request that a real server takes once is an unknown version the next time.
func TestPostgresTakesOneRequestForGSS(t *testing.T) {
	client := webClient(t, databaseStack(t), "10.0.0.1:5432")
	for range 2 {
		if _, err := client.Write(postgresStart(postgresGSSRequest, "")); err != nil {
			t.Fatal(err)
		}
	}
	if answer := readBytes(t, client, 1); answer[0] != 'N' {
		t.Errorf("answer %q", answer)
	}
	got := string(readPostgresAnswer(t, client, 'E'))
	if !strings.Contains(got, "unsupported frontend protocol 1234.5680") {
		t.Errorf("refusal %q", got)
	}
}

func TestPostgresRefusesAnotherProtocol(t *testing.T) {
	client := webClient(t, databaseStack(t), "10.0.0.1:5432")
	if _, err := client.Write(postgresStart(2<<16, "")); err != nil {
		t.Fatal(err)
	}
	got := string(readPostgresAnswer(t, client, 'E'))
	if !strings.Contains(got, "C0A000\x00Munsupported frontend protocol 2.0:") {
		t.Errorf("refusal %q", got)
	}
}

func readPostgresAnswer(t *testing.T, client io.Reader, kind byte) []byte {
	t.Helper()
	header := readBytes(t, client, 5)
	if header[0] != kind {
		t.Fatalf("message %q, want %q", header[0], kind)
	}
	return readBytes(t, client, int(binary.BigEndian.Uint32(header[1:]))-4)
}

func readBytes(t *testing.T, client io.Reader, count int) []byte {
	t.Helper()
	data := make([]byte, count)
	if _, err := io.ReadFull(client, data); err != nil {
		t.Fatal(err)
	}
	return data
}

func tdsLoginMessage(user string) []byte {
	name := utf16.Encode([]rune(user))
	login := make([]byte, 94) // the fixed part of a login
	binary.LittleEndian.PutUint16(login[tdsUserField:], safeconv.Uint16(len(login)))
	binary.LittleEndian.PutUint16(login[tdsUserField+2:], safeconv.Uint16(len(name)))
	return appendUTF16(login, name)
}

// refusedTDSLogin logs in with the encryption asked for and returns the refusal.
func refusedTDSLogin(t *testing.T, wire net.Conn, encryption byte, user string) []byte {
	t.Helper()
	connection := &bufferedConn{Conn: wire, reader: bufio.NewReader(wire)}
	if err := writeTDS(connection, tdsPrelogin, tdsPreloginAnswer(encryption, true)); err != nil {
		t.Fatal(err)
	}
	answer, err := readTDS(connection, tdsResponse)
	if err != nil {
		t.Fatal(err)
	}
	if agreed, agreedErr := tdsEncryption(answer); agreed != encryption || agreedErr != nil {
		t.Fatalf("encryption %d, %v; want %d", agreed, agreedErr, encryption)
	}
	var login io.Writer = connection
	var refusals io.Reader = connection
	if encryption != tdsEncryptNone {
		wrapped := &tdsHandshakeConn{bufferedConn: connection}
		encrypted := tls.Client(wrapped, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS13})
		if err = encrypted.HandshakeContext(t.Context()); err != nil {
			t.Fatal(err)
		}
		// SQL Server has TLS 1.3 only from TDS 8 on, which starts without a prelogin.
		if got := encrypted.ConnectionState().Version; got != tls.VersionTLS12 {
			t.Errorf("%s for a client that offers TLS 1.3, want TLS 1.2", tls.VersionName(got))
		}
		wrapped.done, login = true, encrypted
		if encryption == tdsEncryptAll {
			refusals = encrypted
		}
	}
	if err = writeTDS(login, tdsLogin7, tdsLoginMessage(user)); err != nil {
		t.Fatal(err)
	}
	refusal, err := readTDS(refusals, tdsResponse)
	if err != nil {
		t.Fatal(err)
	}
	return refusal
}

func TestSQLServerRefusesEveryLogin(t *testing.T) {
	const user = "señor"
	log := captureLog(t)
	for _, server := range []string{"10.0.0.1:1433", "[2001:db8::1]:1433"} {
		for _, encryption := range []byte{tdsEncryptLogin, tdsEncryptAll, tdsEncryptNone} {
			refusal := refusedTDSLogin(t, webClient(t, databaseStack(t), server), encryption, user)
			if !slices.Equal(refusal, tdsRefusal(user, "db-1")) {
				t.Errorf("%s, encryption %d: refusal % x", server, encryption, refusal)
			}
		}
	}
	wantNoLogin(t, log, user)
}

func TestSQLServerNamesMARSOnlyToAClientThatDid(t *testing.T) {
	for _, asked := range []bool{true, false} {
		client := webClient(t, databaseStack(t), "10.0.0.1:1433")
		if err := writeTDS(client, tdsPrelogin, tdsPreloginAnswer(tdsEncryptLogin, asked)); err != nil {
			t.Fatal(err)
		}
		answer, err := readTDS(client, tdsResponse)
		if err != nil {
			t.Fatal(err)
		}
		version, _ := tdsOption(answer, tdsOptionVersion)
		if _, named := tdsOption(answer, tdsOptionMARS); named != asked || !slices.Equal(version, tdsVersion()) {
			t.Errorf("version % d, MARS named %v, want %v", version, named, asked)
		}
	}
}

func TestTDSMessagesInSeveralPackets(t *testing.T) {
	message := bytes.Repeat([]byte("0123456789"), 1000)
	var wire bytes.Buffer
	if err := writeTDS(&wire, tdsLogin7, message); err != nil {
		t.Fatal(err)
	}
	if packets := wire.Len() - len(message); packets != 3*tdsHeaderSize {
		t.Errorf("%d bytes of headers", packets)
	}
	if got, err := readTDS(&wire, tdsLogin7); err != nil || !bytes.Equal(got, message) {
		t.Errorf("read %d bytes, %v", len(got), err)
	}
}

func TestLoginsThatAreTooLong(t *testing.T) {
	if _, _, err := readMySQL(strings.NewReader("\xff\xff\xff\x00")); !errors.Is(err, errLoginTooLong) {
		t.Errorf("MySQL: %v", err)
	}
	packet := append([]byte{tdsLogin7, 0, 0xFF, 0xFF, 0, 0, 0, 0}, make([]byte, 0xFFFF-tdsHeaderSize)...)
	if _, err := readTDS(bytes.NewReader(slices.Repeat(packet, 2)), tdsLogin7); !errors.Is(err, errLoginTooLong) {
		t.Errorf("SQL Server: %v", err)
	}
}

// scriptedConn is a client that has sent everything already.
type scriptedConn struct {
	io.Reader
}

func (scriptedConn) Write(data []byte) (int, error) { return len(data), nil }
func (scriptedConn) Close() error                   { return nil }
func (scriptedConn) LocalAddr() net.Addr            { return &net.TCPAddr{IP: net.IPv4(10, 0, 0, 1)} }

func (scriptedConn) RemoteAddr() net.Addr             { return &net.TCPAddr{IP: net.IPv4(10, 0, 0, 2)} }
func (scriptedConn) SetDeadline(time.Time) error      { return nil }
func (scriptedConn) SetReadDeadline(time.Time) error  { return nil }
func (scriptedConn) SetWriteDeadline(time.Time) error { return nil }

func FuzzDatabaseLogin(f *testing.F) {
	var mysql, tds bytes.Buffer
	if err := writeMySQL(&mysql, 1, mysqlLoginMessage("root", "x")); err != nil {
		f.Fatal(err)
	}
	for _, message := range []struct {
		kind byte
		data []byte
	}{{tdsPrelogin, tdsPreloginAnswer(tdsEncryptNone, false)}, {tdsLogin7, tdsLoginMessage("sa")}} {
		if err := writeTDS(&tds, message.kind, message.data); err != nil {
			f.Fatal(err)
		}
	}
	f.Add(0, mysql.Bytes())
	f.Add(1, tds.Bytes())
	f.Add(2, slices.Concat(postgresStart(postgresProtocol<<postgresMajorShift, "user\x00root\x00\x00"),
		[]byte("p\x00\x00\x00\x0cx,,r=abc"), []byte("p\x00\x00\x00\x05x")))
	f.Fuzz(func(_ *testing.T, protocol int, sent []byte) {
		connection := scriptedConn{bytes.NewReader(sent)}
		client := &bufferedConn{Conn: connection, reader: bufio.NewReader(connection)}
		secure := &tls.Config{MinVersion: tls.VersionTLS12}
		switch protocol {
		case 0:
			_ = refuseMySQLLogin(client, secure, 1)
		case 1:
			_ = refuseTDSLogin(client, secure, "db-1")
		default:
			_ = refusePostgresLogin(client, secure)
		}
	})
}
