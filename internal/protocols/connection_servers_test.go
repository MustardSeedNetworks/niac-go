package protocols

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

func directoryStack(t *testing.T) *Stack {
	t.Helper()
	stack := NewStack(nil, &config.Config{Devices: []config.Device{{
		Name: "dir-1", MACAddress: mustForwardingMAC(t, "02:00:00:00:00:01"),
		IPAddresses: []net.IP{net.ParseIP("10.0.0.1"), net.ParseIP("2001:db8::1")},
		Services: []string{
			converter.ServiceLDAP, converter.ServiceLDAPS, converter.ServiceRTSP, converter.ServiceOPCUA,
		},
	}}}, logging.NewDebugConfig(DebugLevelVerbose))
	directory := t.TempDir()
	stack.tcpHandler.directory = newDirectoryServer(stack, func(device *config.Device) (tls.Certificate, error) {
		return loadOrCreateDeviceCertificateIn(directory, device)
	})
	return stack
}

func ldapRequest(kind byte, fields ...[]byte) []byte {
	return ldapMessage([]byte{7}, berAppend(nil, kind, slices.Concat(fields...)))
}

func ldapField(tag byte, value string) []byte { return berAppend(nil, tag, []byte(value)) }

func ldapSearchFor(base, scope string, attributes ...string) []byte {
	var asked []byte
	for _, name := range attributes {
		asked = berAppend(asked, berOctets, []byte(name))
	}
	return ldapRequest(ldapSearch, ldapField(berOctets, base), ldapField(berEnumerated, scope),
		ldapField(berEnumerated, "\x00"), ldapField(berInteger, "\x00"), ldapField(berInteger, "\x00"),
		ldapField(0x01, "\x00"), ldapField(0x87, "objectClass"), berAppend(nil, berSequence, asked))
}

// askLDAP sends a request and returns the attributes of an entry, if there is
// one, and the kind and code of the result.
func askLDAP(t *testing.T, client io.ReadWriter, request []byte) (string, byte, byte) {
	t.Helper()
	if _, err := client.Write(request); err != nil {
		t.Fatal(err)
	}
	var entry string
	for {
		id, kind, body, err := readLDAP(client)
		if err != nil || !slices.Equal(id, []byte{7}) {
			t.Fatalf("answer %v, %v", id, err)
		}
		if kind == ldapSearchEntry {
			entry = string(body)
			continue
		}
		code, ok := body.next(berEnumerated)
		if !ok || len(code) != 1 {
			t.Fatalf("result % x", body)
		}
		return entry, kind, code[0]
	}
}

func ldapBindAs(name, password string) []byte {
	return ldapRequest(ldapBind, ldapField(berInteger, "\x03"), ldapField(berOctets, name),
		ldapField(ldapSimpleBind, password))
}

func TestDirectoryAnswersEachRequest(t *testing.T) {
	log := captureLog(t)
	for _, tt := range []struct {
		name       string
		request    []byte
		kind, code byte
	}{
		{"nobody", ldapBindAs("", ""), 0x61, ldapSuccess},
		{"a name and a password", ldapBindAs("cn=root", "geheim"), 0x61, ldapWrongPassword},
		{"a name without a password", ldapBindAs("cn=root", ""), 0x61, ldapUnwilling},
		{
			"SASL", ldapRequest(ldapBind, ldapField(berInteger, "\x03"), ldapField(berOctets, ""),
				berAppend(nil, 0xA3, ldapField(berOctets, "GSSAPI"))), 0x61, ldapNoAuthMethod,
		},
		{
			"version 2", ldapRequest(ldapBind, ldapField(berInteger, "\x02"), ldapField(berOctets, ""),
				ldapField(ldapSimpleBind, "")), 0x61, ldapProtocolError,
		},
		{"an entry it does not have", ldapSearchFor("dc=example,dc=com", "\x02"), ldapSearchDone, ldapNoSuchObject},
		{"add", ldapRequest(ldapAdd, ldapField(berOctets, "cn=x")), 0x69, ldapStrongerAuth},
		{"modify", ldapRequest(ldapModify, ldapField(berOctets, "cn=x")), 0x67, ldapStrongerAuth},
		{"rename", ldapRequest(ldapRename, ldapField(berOctets, "cn=x")), 0x6D, ldapStrongerAuth},
		{"compare", ldapRequest(ldapCompare, ldapField(berOctets, "cn=x")), 0x6F, ldapNoSuchObject},
		{"delete", ldapMessage([]byte{7}, ldapField(ldapDelete, "cn=x")), 0x6B, ldapStrongerAuth},
		{"who am I", ldapRequest(ldapExtended, ldapField(ldapExtendedName, ldapWhoAmI)), 0x78, ldapSuccess},
		{"an unknown extension", ldapRequest(ldapExtended, ldapField(ldapExtendedName, "1.2.3")), 0x78, ldapProtocolError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, kind, code := askLDAP(t, webClient(t, directoryStack(t), "10.0.0.1:389"), tt.request)
			if kind != tt.kind || code != tt.code {
				t.Errorf("answer %#x with code %d, want %#x with %d", kind, code, tt.kind, tt.code)
			}
		})
	}
	wantNoLogin(t, log, "root")
}

func TestDirectoryDescribesItself(t *testing.T) {
	root := []string{"objectClass", "supportedLDAPVersion", ldapStartTLSRequest}
	for _, tt := range []struct {
		asked []string
		want  []bool
	}{
		{nil, []bool{true, false, false}},
		{[]string{"*"}, []bool{true, false, false}},
		{[]string{"+"}, []bool{false, true, true}},
		{[]string{"*", "+"}, []bool{true, true, true}},
		{[]string{"SUPPORTEDLDAPVERSION"}, []bool{false, true, false}},
		{[]string{"1.1"}, []bool{false, false, false}},
	} {
		entry, _, code := askLDAP(
			t,
			webClient(t, directoryStack(t), "[2001:db8::1]:389"),
			ldapSearchFor("", "\x00", tt.asked...),
		)
		if entry == "" || code != ldapSuccess {
			t.Fatalf("%v: entry %q, code %d", tt.asked, entry, code)
		}
		for index, name := range root {
			if strings.Contains(entry, name) != tt.want[index] {
				t.Errorf("asked for %v: entry %q; %s expected: %v", tt.asked, entry, name, tt.want[index])
			}
		}
	}
}

// One connection takes several requests, and goes on over TLS if asked to.
func TestDirectoryOverTLS(t *testing.T) {
	startTLS := ldapRequest(ldapExtended, ldapField(ldapExtendedName, ldapStartTLSRequest))
	insecure := &tls.Config{InsecureSkipVerify: true}

	wire := webClient(t, directoryStack(t), "10.0.0.1:389")
	if _, _, code := askLDAP(t, wire, startTLS); code != ldapSuccess {
		t.Fatalf("StartTLS: code %d", code)
	}
	encrypted := webClient(t, directoryStack(t), "[2001:db8::1]:636")
	for _, client := range []*tls.Conn{tls.Client(wire, insecure), tls.Client(encrypted, insecure)} {
		if _, _, code := askLDAP(t, client, ldapBindAs("", "")); code != ldapSuccess {
			t.Errorf("bind: code %d", code)
		}
		if _, _, code := askLDAP(t, client, startTLS); code != ldapProtocolError {
			t.Errorf("a second StartTLS: code %d", code)
		}
		if _, err := client.Write(ldapMessage([]byte{7}, berAppend(nil, ldapUnbind, nil))); err != nil {
			t.Fatal(err)
		}
		if rest, _ := io.ReadAll(client); len(rest) != 0 {
			t.Errorf("answer to the goodbye: % x", rest)
		}
	}
}

// Windows writes every length in four bytes.
func TestLDAPTakesLongLengths(t *testing.T) {
	message := []byte(
		"\x30\x84\x00\x00\x00\x15\x02\x01\x07\x60\x84\x00\x00\x00\x0c\x02\x01\x03\x04\x00\x80\x84\x00\x00\x00\x01x",
	)
	id, kind, body, err := readLDAP(bytes.NewReader(message))
	if err != nil || id[0] != 7 || kind != ldapBind {
		t.Fatalf("number %v, kind %#x, %v", id, kind, err)
	}
	if code := ldapBindCode(body); code != ldapWrongPassword {
		t.Errorf("code %d", code)
	}
	for _, bad := range []string{"\x30\x80\x02\x01", "\x30\x84\xff\xff\xff\xff", "\x30\x85\x00", "\x31\x03\x02\x01\x07", "\x30\x03\x02\x01\x07"} {
		if _, _, _, err = readLDAP(strings.NewReader(bad)); err == nil {
			t.Errorf("% x was read", bad)
		}
	}
}

func TestVideoServerDescribesItsStream(t *testing.T) {
	for _, server := range []string{"10.0.0.1:554", "[2001:db8::1]:554"} {
		client := webClient(t, directoryStack(t), server)
		reader := bufio.NewReader(client)
		for number, tt := range []struct{ request, status, want string }{
			{"OPTIONS * RTSP/1.0", "200 OK", "Public: OPTIONS, DESCRIBE"},
			{"DESCRIBE rtsp://cam/live RTSP/1.0", "200 OK", "a=rtpmap:96 H264/90000"},
			{"SETUP rtsp://cam/live/trackID=1 RTSP/1.0", "461 Unsupported Transport", ""},
			{"PLAY rtsp://cam/live RTSP/1.0", "454 Session Not Found", ""},
			{"RECORD rtsp://cam/live RTSP/1.0", "501 Not Implemented", ""},
			{"OPTIONS * RTSP/2.0", "505 RTSP Version Not Supported", ""},
		} {
			_, err := fmt.Fprintf(client, "%s\r\nCSeq: %d\r\nContent-Length: 2\r\n\r\nxx", tt.request, number)
			if err != nil {
				t.Fatal(err)
			}
			text := textproto.NewReader(reader)
			status, err := text.ReadLine()
			if err != nil || status != "RTSP/1.0 "+tt.status {
				t.Fatalf("%s %s: %q, %v", server, tt.request, status, err)
			}
			header, err := text.ReadMIMEHeader()
			if err != nil || header.Get("CSeq") != strconv.Itoa(number) {
				t.Fatalf("%s: header %v, %v", tt.request, header, err)
			}
			var size int
			_, _ = fmt.Sscan(header.Get("Content-Length"), &size)
			body := string(readBytes(t, reader, size))
			if !strings.Contains("Public: "+header.Get("Public")+body, tt.want) {
				t.Errorf("%s: header %v, body %q, want %q", tt.request, header, body, tt.want)
			}
		}
	}
}

func opcuaMessage(kind string) []byte {
	header := binary.LittleEndian.AppendUint32([]byte(kind+"F"), opcuaHelloSize)
	return append(header, make([]byte, opcuaHelloSize-opcuaHeaderSize)...)
}

func TestOPCUARefusesTheSecureChannel(t *testing.T) {
	for _, tt := range []struct {
		send    []string
		refusal uint32
	}{
		{[]string{"HEL", "OPN"}, opcuaPolicyRefused},
		{[]string{"HEL", "MSG"}, opcuaWrongMessage},
		{[]string{"OPN"}, opcuaWrongMessage},
	} {
		client := webClient(t, directoryStack(t), "[2001:db8::1]:4840")
		answers := ""
		var body []byte
		for _, kind := range tt.send {
			if _, err := client.Write(opcuaMessage(kind)); err != nil {
				t.Fatal(err)
			}
			answer, content, err := readOPCUA(client)
			if err != nil {
				t.Fatal(err)
			}
			answers, body = answers+answer, content
		}
		want := strings.Repeat("ACK", len(tt.send)-1) + "ERR"
		if answers != want || binary.LittleEndian.Uint32(body) != tt.refusal {
			t.Errorf("%v: %s % x, want %s with %#x", tt.send, answers, body, want, tt.refusal)
		}
	}
	var answer scriptedAnswer
	answer.Reader = strings.NewReader("HELF\xff\xff\xff\x7f")
	if err := serveOPCUA(&answer, func() {}); err != nil ||
		!bytes.HasPrefix(answer.Bytes()[opcuaHeaderSize:], []byte("\x00\x00\x80\x80")) {
		t.Errorf("a message of 2 GB: % x, %v", answer.Bytes(), err)
	}
}

func TestVideoServerRefusesBadRequests(t *testing.T) {
	const good = "RTSP/1.0 200 OK\r\nCSeq: 1\r\n"
	for request, want := range map[string]string{
		"DESCRIBE rtsp://cam/live RTSP/1.0\r\nCSeq: 1":                              good,
		"DESCRIBE rtsp://cam/live RTSP/1.0":                                         "RTSP/1.0 400 Bad Request\r\nDate: ",
		"DESCRIBE rtsp://cam/live RTSP/1.0\r\nCSeq: 1x":                             "RTSP/1.0 400 Bad Request\r\nDate: ",
		"DESCRIBE rtsp://cam/\rX:y RTSP/1.0\r\nCSeq: 1":                             "RTSP/1.0 400 Bad Request\r\nCSeq: 1\r\n",
		"DESCRIBE " + strings.Repeat("x", rtspMaxTarget) + " RTSP/1.0\r\nCSeq: 1":   good,
		"DESCRIBE " + strings.Repeat("x", rtspMaxTarget+1) + " RTSP/1.0\r\nCSeq: 1": "RTSP/1.0 400 Bad Request\r\nCSeq: 1\r\n",
	} {
		answer := &scriptedAnswer{Reader: strings.NewReader(request + "\r\n\r\n")}
		if err := serveRTSP(answer, func() {}, "cam-1", "10.0.0.1"); !errors.Is(err, io.EOF) {
			t.Errorf("%.60q: %v", request, err)
		}
		if got := answer.String(); !strings.HasPrefix(got, want) {
			t.Errorf("%.60q: answer %.80q, want %q", request, got, want)
		}
	}
}

// Neither side is asked for more than the other can take (OPC 10000-6, 7.1.2.4).
func TestOPCUAKeepsToTheClientsBuffers(t *testing.T) {
	for _, tt := range []struct{ receives, sends, wantReceive, wantSend uint32 }{
		{8192, 16384, 16384, 8192},
		{1 << 20, 1 << 20, opcuaBuffer, opcuaBuffer},
	} {
		client := webClient(t, directoryStack(t), "10.0.0.1:4840")
		hello := opcuaMessage("HEL")
		binary.LittleEndian.PutUint32(hello[opcuaHeaderSize+4:], tt.receives)
		binary.LittleEndian.PutUint32(hello[opcuaHeaderSize+8:], tt.sends)
		if _, err := client.Write(hello); err != nil {
			t.Fatal(err)
		}
		kind, body, err := readOPCUA(client)
		if err != nil || kind != "ACK" {
			t.Fatalf("%s, %v", kind, err)
		}
		receive, send := binary.LittleEndian.Uint32(body[4:]), binary.LittleEndian.Uint32(body[8:])
		if receive != tt.wantReceive || send != tt.wantSend {
			t.Errorf("receives %d and sends %d, want %d and %d", receive, send, tt.wantReceive, tt.wantSend)
		}
	}
}

// A malformed line can be a login.
func TestVideoServerLogsNoRequest(t *testing.T) {
	log := captureLog(t)
	client := webClient(t, directoryStack(t), "10.0.0.1:554")
	request := "DESCRIBE rtsp://cam/live RTSP/1.0\r\nAuthorization Basic root geheim\r\n\r\n"
	if _, err := io.WriteString(client, request); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(client); err != nil {
		t.Fatal(err)
	}
	wantNoLogin(t, log, "root")
	if !strings.Contains(log.String(), errRTSPRequest.Error()) {
		t.Errorf("no reason in the log: %s", log)
	}
}

// A client gets ten seconds for its first request and a minute for the next.
// A request without an answer gives it no more time.
func TestSilentClientsAreDisconnected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		abandon := ldapMessage([]byte{7}, ldapField(ldapAbandon, "\x01"))
		for _, tt := range []struct {
			request []byte
			allowed time.Duration
		}{
			{nil, firstRequestTimeout},
			{abandon, firstRequestTimeout},
			{ldapBindAs("", ""), firstRequestTimeout/2 + nextRequestTimeout},
		} {
			client := webClient(t, directoryStack(t), "10.0.0.1:389")
			start := time.Now()
			time.Sleep(firstRequestTimeout / 2)
			if _, err := client.Write(tt.request); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadAll(client); err != nil {
				t.Fatal(err)
			}
			if waited := time.Since(start).Round(time.Second); waited != tt.allowed {
				t.Errorf("after % x: connection ended after %v, want %v", tt.request, waited, tt.allowed)
			}
		}
	})
}

// scriptedAnswer is a client that has sent everything already, and what it got.
type scriptedAnswer struct {
	io.Reader
	bytes.Buffer
}

func (s *scriptedAnswer) Read(data []byte) (int, error) { return s.Reader.Read(data) }

func FuzzConnectionServers(f *testing.F) {
	f.Add(0, ldapBindAs("cn=root", "x"))
	f.Add(0, ldapSearchFor("", "\x00", "*", "+"))
	f.Add(1, []byte("DESCRIBE rtsp://cam/live RTSP/1.0\r\nCSeq: 1\r\nContent-Length: 2\r\n\r\nxx"))
	f.Add(2, slices.Concat(opcuaMessage("HEL"), opcuaMessage("OPN")))
	f.Add(1, []byte("DESCRIBE rtsp://cam/\rX: y RTSP/1.0\r\nCSeq: 1\rX: y\r\n\r\n"))
	f.Fuzz(func(t *testing.T, service int, sent []byte) {
		client := scriptedConn{bytes.NewReader(sent)}
		switch service {
		case 0:
			_ = serveLDAP(client, func() {}, &tls.Config{MinVersion: tls.VersionTLS12})
		case 1:
			answer := &scriptedAnswer{Reader: bytes.NewReader(sent)}
			_ = serveRTSP(answer, func() {}, "cam-1", "10.0.0.1")
			if strings.ContainsAny(strings.ReplaceAll(answer.String(), "\r\n", ""), "\r\n") {
				t.Errorf("text of the request ends a line of the answer: %q", answer)
			}
		default:
			_ = serveOPCUA(client, func() {})
		}
	})
}
