package protocols

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"golang.org/x/crypto/ssh"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

func TestSSHAuthenticatesAndRunsCLIThroughVirtualPacketStack(t *testing.T) {
	t.Setenv("NIAC_SSH_TEST_PASSWORD", "test-password")
	deviceMAC := mustForwardingMAC(t, "02:00:00:00:00:01")
	clientMAC := mustForwardingMAC(t, "02:00:00:00:00:fe")
	cfg := &config.Config{Devices: []config.Device{{
		Name: "edge-1", Type: "router", MACAddress: deviceMAC,
		IPAddresses: []net.IP{net.ParseIP("10.0.0.1")},
		SSHConfig: &config.SSHConfig{
			Enabled: true, Username: "admin", PasswordEnv: "NIAC_SSH_TEST_PASSWORD",
		},
	}}}
	stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
	useTemporarySSHHostKeys(t, stack)
	stream := newPacketTCPClient(t, stack, clientMAC, deviceMAC, "10.0.0.1:22")
	connection, channels, requests, err := ssh.NewClientConn(stream, "10.0.0.1:22", &ssh.ClientConfig{
		User: "admin", Auth: []ssh.AuthMethod{ssh.Password("test-password")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatalf("NewClientConn() error = %v", err)
	}
	client := ssh.NewClient(connection, channels, requests)
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}
	input, err := session.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe() error = %v", err)
	}
	output, err := session.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe() error = %v", err)
	}
	if err = session.Shell(); err != nil {
		t.Fatalf("Shell() error = %v", err)
	}
	reader := bufio.NewReader(output)
	readThroughPrompt(t, reader, "edge-1>")
	if _, err = input.Write([]byte("enable\n")); err != nil {
		t.Fatalf("Write(enable) error = %v", err)
	}
	readThroughPrompt(t, reader, "edge-1#")
}

func TestSSHWithoutAccountRefusesLoginThroughVirtualPacketStack(t *testing.T) {
	deviceMAC := mustForwardingMAC(t, "02:00:00:00:00:01")
	clientMAC := mustForwardingMAC(t, "02:00:00:00:00:fe")
	cfg := &config.Config{Devices: []config.Device{{
		Name: "edge-1", Type: "router", MACAddress: deviceMAC,
		IPAddresses:         []net.IP{net.ParseIP("10.0.0.1")},
		SSHConfig:           &config.SSHConfig{Enabled: true},
		OSFingerprintConfig: &config.OSFingerprintConfig{SSHBanner: "SSH-2.0-Cisco-1.25"},
	}}}
	if err := config.ValidateRuntimeRequirements(cfg); err != nil {
		t.Fatalf("ValidateRuntimeRequirements() error = %v, want none without a secret", err)
	}
	stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
	useTemporarySSHHostKeys(t, stack)
	stream := &recordingConn{packetTCPClient: newPacketTCPClient(t, stack, clientMAC, deviceMAC, "10.0.0.1:22")}
	_, _, _, err := ssh.NewClientConn(stream, "10.0.0.1:22", &ssh.ClientConfig{
		User: "admin", Auth: []ssh.AuthMethod{ssh.Password("admin")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err == nil || !strings.Contains(err.Error(), "unable to authenticate") {
		t.Fatalf("NewClientConn() error = %v, want an authentication refusal", err)
	}
	version, _, _ := strings.Cut(stream.String(), "\r\n")
	if version != "SSH-2.0-Cisco-1.25" {
		t.Fatalf("server version = %q, want the authored banner", version)
	}
}

// recordingConn keeps every byte the device sent. The client's read loop
// outlives a failed handshake, hence the lock.
type recordingConn struct {
	*packetTCPClient

	recordMu sync.Mutex
	received bytes.Buffer
}

func (c *recordingConn) Read(destination []byte) (int, error) {
	count, err := c.packetTCPClient.Read(destination)
	c.recordMu.Lock()
	c.received.Write(destination[:count])
	c.recordMu.Unlock()
	return count, err
}

func (c *recordingConn) String() string {
	c.recordMu.Lock()
	defer c.recordMu.Unlock()
	return c.received.String()
}

type packetTCPClient struct {
	stack                  *Stack
	clientMAC, deviceMAC   net.HardwareAddr
	client, server         netip.AddrPort
	window                 atomic.Uint32
	clientNext, serverNext uint32
	mu                     sync.Mutex
	pending                []byte
	done                   chan struct{}
}

func newPacketTCPClient(
	t *testing.T,
	stack *Stack,
	clientMAC, deviceMAC net.HardwareAddr,
	server string,
) *packetTCPClient {
	t.Helper()
	return newPacketTCPClientFrom(t, stack, clientMAC, deviceMAC, 40000, server)
}

func newPacketTCPClientFrom(
	t *testing.T,
	stack *Stack,
	clientMAC, deviceMAC net.HardwareAddr,
	port uint16,
	server string,
) *packetTCPClient {
	t.Helper()
	client := &packetTCPClient{
		stack: stack, clientMAC: clientMAC, deviceMAC: deviceMAC,
		client: netip.AddrPortFrom(netip.MustParseAddr("10.0.0.10"), port), server: netip.MustParseAddrPort(server),
		clientNext: 101, done: make(chan struct{}),
	}
	client.window.Store(tcpWindowSize)
	if client.server.Addr().Is6() {
		client.client = netip.AddrPortFrom(netip.MustParseAddr("2001:db8::10"), port)
	}
	client.send(t, 100, 0, true, false, nil)
	reply := client.receive(t)
	if !reply.SYN || !reply.ACK || reply.Ack != client.clientNext {
		t.Fatalf("SYN-ACK = %#v", reply)
	}
	client.serverNext = reply.Seq + 1
	client.send(t, client.clientNext, client.serverNext, false, true, nil)
	return client
}

func (c *packetTCPClient) Read(destination []byte) (int, error) {
	for len(c.pending) == 0 {
		select {
		case packet := <-c.stack.sendQueue:
			decoded := gopacket.NewPacket(packet.Buffer, layers.LayerTypeEthernet, gopacket.Default)
			tcp, ok := decoded.Layer(layers.LayerTypeTCP).(*layers.TCP)
			if !ok || !c.owns(tcp) {
				continue
			}
			if tcp.FIN {
				return 0, io.EOF
			}
			if len(tcp.Payload) == 0 {
				continue
			}
			c.mu.Lock()
			if tcp.Seq == c.serverNext {
				c.serverNext += uint32(len(tcp.Payload))
				c.pending = append(c.pending, tcp.Payload...)
			}
			sequence, acknowledgment := c.clientNext, c.serverNext
			c.mu.Unlock()
			c.sendPacket(sequence, acknowledgment, false, true, nil)
		case <-c.done:
			return 0, io.EOF
		}
	}
	count := copy(destination, c.pending)
	c.pending = c.pending[count:]
	return count, nil
}

func (c *packetTCPClient) Write(payload []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	written := 0
	for len(payload) > 0 {
		length := min(len(payload), tcpSessionSegmentLimit)
		c.sendPacket(c.clientNext, c.serverNext, false, true, payload[:length])
		c.clientNext += uint32(length)
		written += length
		payload = payload[length:]
	}
	return written, nil
}

func (c *packetTCPClient) Close() error {
	select {
	case <-c.done:
	default:
		close(c.done)
	}
	return nil
}

func (c *packetTCPClient) LocalAddr() net.Addr { return net.TCPAddrFromAddrPort(c.client) }

func (c *packetTCPClient) RemoteAddr() net.Addr             { return net.TCPAddrFromAddrPort(c.server) }
func (c *packetTCPClient) SetDeadline(time.Time) error      { return nil }
func (c *packetTCPClient) SetReadDeadline(time.Time) error  { return nil }
func (c *packetTCPClient) SetWriteDeadline(time.Time) error { return nil }

func (c *packetTCPClient) send(
	t *testing.T,
	sequence, acknowledgment uint32,
	syn, ack bool,
	payload []byte,
) {
	t.Helper()
	if err := c.sendPacket(sequence, acknowledgment, syn, ack, payload); err != nil {
		t.Fatalf("sendPacket() error = %v", err)
	}
}

func (c *packetTCPClient) sendPacket(
	sequence, acknowledgment uint32,
	syn, ack bool,
	payload []byte,
) error {
	tcp := &layers.TCP{
		SrcPort: layers.TCPPort(c.client.Port()), DstPort: layers.TCPPort(c.server.Port()),
		Seq: sequence, Ack: acknowledgment,
		SYN: syn, ACK: ack, PSH: len(payload) > 0, Window: uint16(c.window.Load()),
	}
	frame, err := tcpFrame(&config.Device{}, replyEthernetIdentity{source: c.clientMAC, destination: c.deviceMAC},
		c.client.Addr().AsSlice(), c.server.Addr().AsSlice(), tcp, payload)
	if err != nil {
		return err
	}
	packet, err := ParsePacket(frame, 1)
	if err != nil {
		return err
	}
	if c.server.Addr().Is6() {
		c.stack.ipv6Handler.HandlePacket(packet)
		return nil
	}
	c.stack.ipHandler.HandlePacket(packet)
	return nil
}

func (c *packetTCPClient) receive(t *testing.T) *layers.TCP {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case packet := <-c.stack.sendQueue:
			decoded := gopacket.NewPacket(packet.Buffer, layers.LayerTypeEthernet, gopacket.Default)
			tcp, ok := decoded.Layer(layers.LayerTypeTCP).(*layers.TCP)
			if !ok {
				t.Fatal("reply has no TCP layer")
			}
			if c.owns(tcp) {
				return tcp
			}
		case <-timeout:
			t.Fatal("timed out waiting for TCP reply")
			return nil
		}
	}
}

// owns tells the packets of this connection from those that an earlier one left
// in the queue: its last acknowledgment can come after its end.
func (c *packetTCPClient) owns(tcp *layers.TCP) bool {
	return uint16(tcp.SrcPort) == c.server.Port() && uint16(tcp.DstPort) == c.client.Port()
}

func readThroughPrompt(t *testing.T, reader *bufio.Reader, suffix string) {
	t.Helper()
	buffer := make([]byte, 0, len(suffix))
	for len(buffer) < len(suffix) || string(buffer[len(buffer)-len(suffix):]) != suffix {
		value, err := reader.ReadByte()
		if err != nil {
			t.Fatalf("ReadByte() error = %v", err)
		}
		buffer = append(buffer, value)
	}
}
