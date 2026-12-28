package protocols

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync/atomic"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const (
	// The most a client may send before it has signed in, and how long it has.
	loginMaxRequest = 64 << 10
	loginTimeout    = 10 * time.Second
)

var (
	errLoginTooLong = errors.New("the login is longer than a server takes")
	errLoginCutOff  = errors.New("the login is cut off")
)

// databaseServers greet a client as MySQL, PostgreSQL and SQL Server do
// and refuse every login as they do. Neither the name nor the password is logged.
type databaseServers struct {
	*tcpSessionTable

	certificate deviceCertificates
	connections atomic.Uint32
}

func newDatabaseServers(stack *Stack) *databaseServers {
	return &databaseServers{tcpSessionTable: newTCPSessionTable(stack), certificate: loadOrCreateDeviceCertificate}
}

// HandlePacket takes one segment to a database port that device serves.
func (d *databaseServers) HandlePacket(packet *Packet, flow tcpFlow, tcp *layers.TCP, device *config.Device) {
	port := tcp.DstPort
	d.handle(packet, flow, tcp, device, func() (tcpService, error) {
		return func(connection net.Conn) { d.answer(connection, port, device) }, nil
	})
}

func (d *databaseServers) answer(connection net.Conn, port layers.TCPPort, device *config.Device) {
	timeout := time.AfterFunc(loginTimeout, func() { _ = connection.Close() })
	defer timeout.Stop()
	client := &bufferedConn{Conn: connection, reader: bufio.NewReader(io.LimitReader(connection, loginMaxRequest))}
	secure := d.certificate.serverConfig(device)

	var err error
	switch int(port) {
	case TCPPortMySQL:
		err = refuseMySQLLogin(client, secure, d.connections.Add(1))
	case TCPPortPostgres:
		err = refusePostgresLogin(client, secure)
	default:
		err = refuseTDSLogin(client, secure, device.Name)
	}
	if err != nil {
		slog.Debug("Database connection ended without a login", "device", device.Name, "port", int(port), "error", err)
	}
}

// bufferedConn is a connection read through one buffer, so that a protocol can
// go on over TLS without losing what was read ahead.
type bufferedConn struct {
	net.Conn

	reader *bufio.Reader
}

func (c *bufferedConn) Read(destination []byte) (int, error) { return c.reader.Read(destination) }
