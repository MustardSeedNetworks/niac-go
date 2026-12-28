package protocols

import (
	"bufio"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	httpMaxRequest = 64 << 10

	// A client that opens a connection and asks nothing, or that does not take
	// the answer, gives its place back after these.
	httpRequestTimeout  = 10 * time.Second
	httpResponseTimeout = time.Minute
)

// webServer serves what the devices answer over HTTP: their web pages, in the
// clear and over TLS, and a printer's IPP port.
type webServer struct {
	*tcpSessionTable

	requestTimeout time.Duration
	started        time.Time
	certificate    func(device *config.Device) (tls.Certificate, error)
}

func newWebServer(stack *Stack) *webServer {
	return &webServer{
		tcpSessionTable: newTCPSessionTable(stack), requestTimeout: httpRequestTimeout, started: time.Now(),
		certificate: loadOrCreateDeviceCertificate,
	}
}

// HandlePacket takes one segment to a web port that device serves.
func (w *webServer) HandlePacket(packet *Packet, flow tcpFlow, tcp *layers.TCP, device *config.Device) {
	port := tcp.DstPort
	w.handle(packet, flow, tcp, device, func() (tcpService, error) {
		return func(connection net.Conn) { w.answer(connection, port, device) }, nil
	})
}

// tlsServer is the device's end of a TLS connection. The handshake runs with
// the first read, under the time limit of the request.
func (w *webServer) tlsServer(connection net.Conn, device *config.Device) net.Conn {
	return tls.Server(connection, &tls.Config{
		MinVersion: tls.VersionTLS12, SessionTicketsDisabled: true,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			certificate, err := w.certificate(device)
			if err != nil {
				slog.Error("HTTPS has no certificate", "device", device.Name, "error", err)
				return nil, err
			}
			return &certificate, nil
		},
	})
}

// answer reads one request and answers it. The answer says that the connection
// closes with it.
func (w *webServer) answer(wire net.Conn, port layers.TCPPort, device *config.Device) {
	timeout := time.AfterFunc(w.requestTimeout, func() { _ = wire.Close() })
	defer timeout.Stop()
	connection := wire
	if port == TCPPortHTTPS {
		connection = w.tlsServer(wire, device)
		defer func() { _ = connection.Close() }()
	}
	reader := bufio.NewReader(io.LimitReader(connection, httpMaxRequest))
	if _, err := reader.Peek(1); err != nil {
		return // a port check, or a client that asked nothing
	}
	request, err := readHTTPRequest(reader, connection)
	timeout.Reset(httpResponseTimeout)
	var response []byte
	switch {
	case err != nil:
		info := getHTTPDeviceInfo([]*config.Device{device})
		response = buildHTTPResponse(httpStatusBadRequest, info.serverName, contentTypeHTML,
			"<html><body><h1>400 Bad Request</h1></body></html>")
	case port == TCPPortIPP:
		response = w.printerAnswer(request, device, connection.LocalAddr())
	default:
		response = w.stack.httpHandler.respond(request, port, device)
	}
	if _, err = connection.Write(response); err != nil && w.stack.GetDebugLevel() >= DebugLevelInfo {
		logging.Debugf("HTTP answer from %s to %s failed: %v", device.Name, connection.RemoteAddr(), err)
	}
}

// printerAnswer answers an IPP request, which comes as the body of a POST.
func (w *webServer) printerAnswer(request *HTTPRequest, device *config.Device, server net.Addr) []byte {
	info := getHTTPDeviceInfo([]*config.Device{device})
	if request.Method != http.MethodPost || request.ContentType != ippContentType {
		return buildHTTPResponse(httpStatusNotFound, info.serverName, contentTypeHTML, notFoundPage(request.Path, info))
	}
	w.stack.reloadMu.RLock()
	defer w.stack.reloadMu.RUnlock()
	answer := ippAnswer(request.Body, request.Path, device, server, w.uptime(device))
	return buildHTTPResponse(httpStatusOK, info.serverName, ippContentType, string(answer))
}

// uptime is the seconds since device started, as its SNMP agent counts them.
func (w *webServer) uptime(device *config.Device) uint32 {
	if agents := w.stack.getSNMPAgents(device); agents != nil && agents.baseAgent != nil {
		running := time.Duration(agents.baseAgent.UptimeTicks()) * snmpCentisecond
		return safeconv.Uint32FromInt64(int64(running / time.Second))
	}
	return safeconv.Uint32FromInt64(int64(time.Since(w.started) / time.Second))
}

// readHTTPRequest reads a request with its body. A client that still sends would
// otherwise see its connection reset before the answer. One that waits to be
// asked for the body, as CUPS does, is asked over client.
func readHTTPRequest(reader *bufio.Reader, client io.Writer) (*HTTPRequest, error) {
	parsed, err := http.ReadRequest(reader)
	if err != nil {
		return nil, err
	}
	if parsed.ProtoAtLeast(1, 1) && strings.EqualFold(parsed.Header.Get("Expect"), "100-continue") {
		if _, err = io.WriteString(client, "HTTP/1.1 100 Continue"+httpHeaderEnd); err != nil {
			return nil, err
		}
	}
	body, err := io.ReadAll(parsed.Body)
	if err != nil {
		return nil, err
	}
	return &HTTPRequest{
		Method: parsed.Method, Path: parsed.URL.Path, Target: parsed.RequestURI,
		ContentType: parsed.Header.Get("Content-Type"), Body: body,
	}, nil
}

// respond answers a request outside the packet path, so it keeps the
// configuration from being replaced meanwhile.
func (h *HTTPHandler) respond(request *HTTPRequest, port layers.TCPPort, device *config.Device) []byte {
	h.stack.reloadMu.RLock()
	defer h.stack.reloadMu.RUnlock()
	response := h.generateResponse(request, port, []*config.Device{device})
	if h.stack.GetDebugLevel() >= DebugLevelInfo {
		logging.Debugf("HTTP %s %s answered by %s with %d bytes",
			request.Method, request.Path, device.Name, len(response))
	}
	return response
}
