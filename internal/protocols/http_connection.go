package protocols

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	httpMaxRequest = 64 << 10

	// A client that opens a connection and asks nothing, or that does not take
	// the answer, gives its place back after these.
	httpRequestTimeout  = 10 * time.Second
	httpResponseTimeout = time.Minute
)

// webServer serves the web pages of the devices.
type webServer struct {
	*tcpSessionTable

	requestTimeout time.Duration
}

func newWebServer(stack *Stack) *webServer {
	return &webServer{tcpSessionTable: newTCPSessionTable(stack), requestTimeout: httpRequestTimeout}
}

// HandlePacket takes one segment to a web port that device serves.
func (w *webServer) HandlePacket(packet *Packet, flow tcpFlow, tcp *layers.TCP, device *config.Device) {
	w.handle(packet, flow, tcp, device, func() (tcpService, error) {
		return func(connection net.Conn) { w.answer(connection, device) }, nil
	})
}

// answer reads one request and answers it. The answer says that the connection
// closes with it.
func (w *webServer) answer(connection net.Conn, device *config.Device) {
	timeout := time.AfterFunc(w.requestTimeout, func() { _ = connection.Close() })
	defer timeout.Stop()
	reader := bufio.NewReader(io.LimitReader(connection, httpMaxRequest))
	if _, err := reader.Peek(1); err != nil {
		return // a port check, or a client that asked nothing
	}
	request, err := readHTTPRequest(reader)
	timeout.Reset(httpResponseTimeout)
	var response []byte
	if err != nil {
		info := getHTTPDeviceInfo([]*config.Device{device})
		response = buildHTTPResponse(httpStatusBadRequest, info.serverName, contentTypeHTML,
			"<html><body><h1>400 Bad Request</h1></body></html>")
	} else {
		response = w.stack.httpHandler.respond(request, device)
	}
	if _, err = connection.Write(response); err != nil && w.stack.GetDebugLevel() >= DebugLevelInfo {
		logging.Debugf("HTTP answer from %s to %s failed: %v", device.Name, connection.RemoteAddr(), err)
	}
}

// readHTTPRequest reads a request with its body, which no page uses. A client
// that still sends would otherwise see its connection reset before the answer.
func readHTTPRequest(reader *bufio.Reader) (*HTTPRequest, error) {
	parsed, err := http.ReadRequest(reader)
	if err != nil {
		return nil, err
	}
	if _, err = io.Copy(io.Discard, parsed.Body); err != nil {
		return nil, err
	}
	return &HTTPRequest{Method: parsed.Method, Path: parsed.URL.Path, Target: parsed.RequestURI}, nil
}

// respond answers a request outside the packet path, so it keeps the
// configuration from being replaced meanwhile.
func (h *HTTPHandler) respond(request *HTTPRequest, device *config.Device) []byte {
	h.stack.reloadMu.RLock()
	defer h.stack.reloadMu.RUnlock()
	response := h.generateResponse(request, []*config.Device{device})
	if h.stack.GetDebugLevel() >= DebugLevelInfo {
		logging.Debugf("HTTP %s %s answered by %s with %d bytes",
			request.Method, request.Path, device.Name, len(response))
	}
	return response
}
