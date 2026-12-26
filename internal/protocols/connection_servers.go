package protocols

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const (
	// A client has this long for its first request, and then for each further one.
	firstRequestTimeout = 10 * time.Second
	nextRequestTimeout  = time.Minute
	// The most one request may be.
	maxServiceRequest = 64 << 10
)

var errRequestTooLong = errors.New("the request is longer than a server takes")

// connectionServer answers the clients of one service, which send one request
// after another on their connection. more is called for each request that is
// done, and gives the client time for the next.
type connectionServer struct {
	*tcpSessionTable

	answer func(client net.Conn, more func(), port layers.TCPPort, device *config.Device) error
}

// HandlePacket takes one segment to a port of the service that device serves.
func (c *connectionServer) HandlePacket(packet *Packet, flow tcpFlow, tcp *layers.TCP, device *config.Device) {
	port := tcp.DstPort
	c.handle(packet, flow, tcp, device, func() (tcpService, error) {
		return func(connection net.Conn) {
			timeout := time.AfterFunc(firstRequestTimeout, func() { _ = connection.Close() })
			defer timeout.Stop()
			err := c.answer(connection, func() { timeout.Reset(nextRequestTimeout) }, port, device)
			if err != nil && !errors.Is(err, io.EOF) {
				slog.Debug("Connection ended early", "device", device.Name, "port", int(port), "error", err)
			}
		}, nil
	})
}
