package protocols

import (
	"encoding/binary"
	"errors"
	"io"
	"net"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// The connection protocol of OPC UA (OPC 10000-6, 7.1): a client says hello,
// and the server refuses the secure channel that would follow.
const (
	opcuaHeaderSize = 8
	opcuaHelloSize  = 32 // with the length of the endpoint's address
	opcuaBuffer     = 65535

	opcuaWrongMessage  = 0x807E0000 // Bad_TcpMessageTypeInvalid
	opcuaTooLarge      = 0x80800000 // Bad_TcpMessageTooLarge
	opcuaPolicyRefused = 0x80550000 // Bad_SecurityPolicyRejected
)

var errOPCUAMessage = errors.New("not an OPC UA message")

func newOPCUAServer(stack *Stack) *connectionServer {
	return &connectionServer{
		tcpSessionTable: newTCPSessionTable(stack),
		answer: func(client net.Conn, more func(), _ layers.TCPPort, _ *config.Device) error {
			return serveOPCUA(client, more)
		},
	}
}

func serveOPCUA(client io.ReadWriter, more func()) error {
	kind, hello, err := readOPCUA(client)
	switch {
	case errors.Is(err, errRequestTooLong):
		return writeOPCUAError(client, opcuaTooLarge, "The message is too large.")
	case err != nil:
		return err
	case kind != "HEL" || len(hello) < opcuaHelloSize-opcuaHeaderSize:
		return writeOPCUAError(client, opcuaWrongMessage, "A hello was expected.")
	}
	more()
	const clientReceivesAt, clientSendsAt = 4, 8
	receive := min(opcuaBuffer, binary.LittleEndian.Uint32(hello[clientSendsAt:]))
	send := min(opcuaBuffer, binary.LittleEndian.Uint32(hello[clientReceivesAt:]))
	var limits []byte
	for _, value := range []uint32{0, receive, send, 0, 0} { // version, buffers, no other limits
		limits = binary.LittleEndian.AppendUint32(limits, value)
	}
	if err = writeOPCUA(client, "ACK", limits); err != nil {
		return err
	}
	if kind, _, err = readOPCUA(client); err != nil {
		return err
	}
	if kind != "OPN" {
		return writeOPCUAError(client, opcuaWrongMessage, "A request for a secure channel was expected.")
	}
	return writeOPCUAError(client, opcuaPolicyRefused, "The security policy is not accepted.")
}

func readOPCUA(reader io.Reader) (string, []byte, error) {
	const kindSize, sizeAt = 3, 4
	header := make([]byte, opcuaHeaderSize)
	if _, err := io.ReadFull(reader, header); err != nil {
		return "", nil, err
	}
	size := binary.LittleEndian.Uint32(header[sizeAt:])
	if size < opcuaHeaderSize {
		return "", nil, errOPCUAMessage
	}
	if size > maxServiceRequest {
		return "", nil, errRequestTooLong
	}
	body := make([]byte, size-opcuaHeaderSize)
	_, err := io.ReadFull(reader, body)
	return string(header[:kindSize]), body, err
}

func writeOPCUA(writer io.Writer, kind string, body []byte) error {
	message := binary.LittleEndian.AppendUint32([]byte(kind+"F"), safeconv.Uint32(opcuaHeaderSize+len(body)))
	_, err := writer.Write(append(message, body...))
	return err
}

func writeOPCUAError(writer io.Writer, code uint32, reason string) error {
	body := binary.LittleEndian.AppendUint32(nil, code)
	body = binary.LittleEndian.AppendUint32(body, safeconv.Uint32(len(reason)))
	return writeOPCUA(writer, "ERR", append(body, reason...))
}
