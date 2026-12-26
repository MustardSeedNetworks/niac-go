package protocols

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	webServerV4 = "10.0.0.1:80"
	webServerV6 = "[2001:db8::1]:80"
)

// webStack runs one device whose page /long has size bytes.
func webStack(t testing.TB, size int) *Stack {
	t.Helper()
	return NewStack(nil, &config.Config{Devices: []config.Device{{
		Name: "web-1", Type: "server", MACAddress: net.HardwareAddr{2, 0, 0, 0, 0, 1},
		IPAddresses: []net.IP{net.ParseIP("10.0.0.1"), net.ParseIP("2001:db8::1")},
		HTTPConfig: &config.HTTPConfig{Enabled: true, ServerName: "nginx", Endpoints: []config.HTTPEndpoint{
			{Path: "/long", Body: strings.Repeat("x", size)},
			{Path: "/cgi", Body: "first"},
			{Path: "/cgi?page=2", Body: "second"},
			{Path: "/cgi?page=3", Body: "third"},
			{Path: "/login", Method: http.MethodPost, StatusCode: http.StatusForbidden, Body: "no"},
		}},
	}}}, logging.NewDebugConfig(0))
}

func webClient(t *testing.T, stack *Stack, server string) *packetTCPClient {
	t.Helper()
	return newPacketTCPClient(t, stack, mustForwardingMAC(t, "02:00:00:00:00:fe"),
		mustForwardingMAC(t, "02:00:00:00:00:01"), server)
}

func ask(t *testing.T, client io.ReadWriter, request string) (*http.Response, string) {
	t.Helper()
	if _, err := io.WriteString(client, request); err != nil {
		t.Fatal(err)
	}
	method, _, _ := strings.Cut(request, " ")
	response, err := http.ReadResponse(bufio.NewReader(client), &http.Request{Method: method})
	if err != nil {
		t.Fatalf("ReadResponse: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return response, string(body)
}

func TestWebPageIsServedOverBothFamilies(t *testing.T) {
	for _, server := range []string{webServerV4, webServerV6} {
		t.Run(server, func(t *testing.T) {
			for _, tt := range []struct {
				request string
				status  int
				body    string
			}{
				{"GET / HTTP/1.1\r\nHost: web-1\r\n\r\n", http.StatusOK, "web-1"},
				{"GET /cgi?page=2 HTTP/1.1\r\nHost: web-1\r\n\r\n", http.StatusOK, "second"},
				{"GET /?q=1 HTTP/1.0\r\n\r\n", http.StatusOK, "web-1"},
				{"POST /login HTTP/1.1\r\nHost: web-1\r\nContent-Length: 4\r\n\r\nuser", http.StatusForbidden, "no"},
				{"GET /missing HTTP/1.1\r\nHost: web-1\r\n\r\n", http.StatusNotFound, "/missing"},
				{"\x16\x03\x01 hello\r\n\r\n", http.StatusBadRequest, "Bad Request"},
			} {
				response, body := ask(t, webClient(t, webStack(t, 0), server), tt.request)
				if response.StatusCode != tt.status || !strings.Contains(body, tt.body) ||
					response.Header.Get("Server") != "nginx" {
					t.Errorf("%q = %d %v %q", tt.request, response.StatusCode, response.Header, body)
				}
			}
		})
	}
}

func TestWebAnswersHeadWithoutABody(t *testing.T) {
	response, body := ask(t, webClient(t, webStack(t, 5000), webServerV4), "HEAD /long HTTP/1.1\r\nHost: x\r\n\r\n")
	if response.StatusCode != http.StatusOK || response.ContentLength != 5000 || body != "" {
		t.Errorf("HEAD = %d, length %d, body %q", response.StatusCode, response.ContentLength, body)
	}
}

// takeQueuedPayload empties the send queue and counts the payload in it.
func takeQueuedPayload(t *testing.T, stack *Stack) ([]*Packet, int) {
	t.Helper()
	var held []*Packet
	size := 0
	for len(stack.sendQueue) > 0 {
		packet := <-stack.sendQueue
		held = append(held, packet)
		decoded := gopacket.NewPacket(packet.Buffer, layers.LayerTypeEthernet, gopacket.Default)
		if tcp, _ := decoded.Layer(layers.LayerTypeTCP).(*layers.TCP); tcp != nil {
			if len(tcp.Payload) > tcpDefaultMSSv4 {
				t.Errorf("a segment of %d bytes to a client that named no size", len(tcp.Payload))
			}
			size += len(tcp.Payload)
		}
	}
	return held, size
}

// A page longer than one frame arrives whole, in segments the client takes.
func TestLongWebPageRespectsTheClientsWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const size, window = 200_000, 3000
		stack := webStack(t, size)
		client := webClient(t, stack, webServerV4)
		client.window.Store(window)
		if _, err := io.WriteString(client, "GET /long HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		// Nothing is acknowledged yet, so no more than the window may be on its way.
		synctest.Wait()
		held, inFlight := takeQueuedPayload(t, stack)
		if inFlight == 0 || inFlight > window {
			t.Errorf("%d bytes are on their way, want at most %d", inFlight, window)
		}
		for _, packet := range held {
			stack.sendQueue <- packet
		}
		response, err := http.ReadResponse(bufio.NewReader(client), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if body, readErr := io.ReadAll(response.Body); readErr != nil || len(body) != size {
			t.Fatalf("read %d bytes, %v; want %d", len(body), readErr, size)
		}
		stack.tcpHandler.web.Reset()
	})
}

// The exact query wins over the path alone, wherever each stands in the list.
func TestWebEndpointForTheExactQueryWins(t *testing.T) {
	stack := webStack(t, 0)
	device := &stack.config.Devices[0]
	for range 2 {
		for target, want := range map[string]string{
			"/cgi": "first", "/cgi?page=1": "first", "/cgi?page=2": "second", "/cgi?page=3": "third",
		} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				request := &HTTPRequest{Method: method, Path: "/cgi", Target: target}
				if got := findCustomEndpoint(device, request); got == nil || got.Body != want {
					t.Errorf("%s %s = %+v, want %q", method, target, got, want)
				}
			}
		}
		slices.Reverse(device.HTTPConfig.Endpoints)
	}
}

// A fault in the code behind one connection ends that connection alone.
func TestFailingServiceEndsItsConnectionAlone(t *testing.T) {
	stack := webStack(t, 0)
	pages := stack.httpHandler
	stack.httpHandler = nil
	client := webClient(t, stack, webServerV4)
	if _, err := io.WriteString(client, "GET / HTTP/1.0\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	if answer, err := io.ReadAll(client); err != nil || len(answer) != 0 {
		t.Fatalf("a failing service answered %q, %v", answer, err)
	}
	stack.httpHandler = pages
	response, _ := ask(t, newPacketTCPClientFrom(t, stack, mustForwardingMAC(t, "02:00:00:00:00:fe"),
		mustForwardingMAC(t, "02:00:00:00:00:01"), 40001, webServerV4), "GET / HTTP/1.0\r\n\r\n")
	if response.StatusCode != http.StatusOK {
		t.Errorf("the next client got status %d", response.StatusCode)
	}
}

// Clients that connect and ask nothing, as a port scan does, give their places
// back, so the next request is answered.
func TestIdleClientsGiveTheirPlacesBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack := webStack(t, 0)
		for index := range tcpMaxSessions {
			newPacketTCPClientFrom(t, stack, mustForwardingMAC(t, "02:00:00:00:00:fe"),
				mustForwardingMAC(t, "02:00:00:00:00:01"), uint16(41000+index), webServerV4)
		}
		synctest.Wait()
		for len(stack.sendQueue) > 0 {
			<-stack.sendQueue
		}
		time.Sleep(httpRequestTimeout + tcpSessionFinishTimeout + time.Second)
		synctest.Wait()
		for len(stack.sendQueue) > 0 {
			<-stack.sendQueue
		}
		response, _ := ask(t, webClient(t, stack, webServerV4), "GET / HTTP/1.0\r\n\r\n")
		if response.StatusCode != http.StatusOK {
			t.Errorf("status = %d", response.StatusCode)
		}
		stack.tcpHandler.web.Reset()
	})
}

// The https service has the pages of the http block, whether or not port 80 is
// open, under the device's own certificate.
func TestWebPageIsServedOverTLS(t *testing.T) {
	for _, server := range []string{"10.0.0.1:443", "[2001:db8::1]:443"} {
		for _, port80 := range []bool{true, false} {
			stack := webStack(t, 100_000)
			device := &stack.config.Devices[0]
			device.HTTPConfig.Enabled, device.Services = port80, []string{converter.ServiceHTTPS}
			directory := t.TempDir()
			stack.tcpHandler.web.certificate = func(device *config.Device) (tls.Certificate, error) {
				return loadOrCreateDeviceCertificateIn(directory, device)
			}
			client := tls.Client(webClient(t, stack, server), &tls.Config{InsecureSkipVerify: true})
			response, body := ask(t, client, "GET /long HTTP/1.1\r\nHost: x\r\n\r\n")
			if response.StatusCode != http.StatusOK || len(body) != 100_000 {
				t.Errorf("%s: status %d, %d bytes", server, response.StatusCode, len(body))
			}
			if got := client.ConnectionState().Version; got != tls.VersionTLS13 {
				t.Errorf("%s: %s, want TLS 1.3", server, tls.VersionName(got))
			}
			if got := client.ConnectionState().PeerCertificates[0].Subject.CommonName; got != "web-1" {
				t.Errorf("%s: certificate of %q", server, got)
			}
		}
	}
}

// Any bytes get a well-formed answer or none.
func FuzzWebRequest(f *testing.F) {
	for _, seed := range []string{
		"GET / HTTP/1.1\r\nHost: x\r\n\r\n", "HEAD /long HTTP/1.0\r\n\r\n",
		"POST /login HTTP/1.1\r\nHost: x\r\nContent-Length: 3\r\n\r\na=b",
		"POST / HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\n\r\n1\r\na\r\n0\r\n\r\n",
		"GET /%0d%0aSet-Cookie:%20a=b HTTP/1.1\r\nHost: x\r\n\r\n",
	} {
		f.Add([]byte(seed))
	}
	stack := webStack(f, 10)
	device := &stack.config.Devices[0]
	f.Fuzz(func(t *testing.T, data []byte) {
		request, err := readHTTPRequest(bufio.NewReader(bytes.NewReader(data)), io.Discard)
		if err != nil {
			return
		}
		reader := bufio.NewReader(bytes.NewReader(stack.httpHandler.respond(request, TCPPortHTTP, device)))
		response, err := http.ReadResponse(reader, &http.Request{Method: request.Method})
		if err != nil {
			t.Fatalf("answer to %q: %v", data, err)
		}
		defer response.Body.Close()
		if _, err = io.Copy(io.Discard, response.Body); err != nil {
			t.Fatalf("body for %q: %v", data, err)
		}
		if reader.Buffered() > 0 || response.Header.Get("Set-Cookie") != "" {
			t.Fatalf("answer to %q has more than one page", data)
		}
	})
}
