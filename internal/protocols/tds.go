package protocols

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"unicode/utf16"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// SQL Server's Tabular Data Stream (MS-TDS), up to the refusal of the login.
const (
	tdsResponse = 0x04
	tdsLogin7   = 0x10
	tdsPrelogin = 0x12

	tdsHeaderSize = 8
	tdsPacketSize = 4096
	tdsLastPacket = 0x01

	tdsOptionVersion    = 0x00
	tdsOptionEncryption = 0x01
	tdsOptionInstance   = 0x02
	tdsOptionThread     = 0x03
	tdsOptionMARS       = 0x04
	tdsOptionsEnd       = 0xFF
	tdsOptionSize       = 5

	// What is encrypted: the login alone, the whole connection, or nothing.
	tdsEncryptLogin = 0x00
	tdsEncryptAll   = 0x01
	tdsEncryptNone  = 0x02

	tdsUserField = 40 // where a login says where its user name is, and its length
	tdsMaxName   = 128

	tdsTokenError  = 0xAA
	tdsTokenDone   = 0xFD
	tdsDoneError   = 0x0002
	tdsDoneRest    = 10 // the command and the row count, which are zero
	tdsLoginFailed = 18456
	tdsErrorState  = 1
	tdsErrorClass  = 14
)

var (
	errTDSEncryption = errors.New("the prelogin does not say whether to encrypt")
	errTDSNoUser     = errors.New("the login has no user")
)

// tdsVersion is SQL Server 2022, 16.0.1000.
func tdsVersion() []byte { return []byte{16, 0, 0x03, 0xE8, 0, 0} }

// refuseTDSLogin answers a client's prelogin, encrypts what the client wants
// encrypted, and refuses its login.
func refuseTDSLogin(connection *bufferedConn, secure *tls.Config, server string) error {
	prelogin, err := readTDS(connection, tdsPrelogin)
	if err != nil {
		return err
	}
	encryption, err := tdsEncryption(prelogin)
	if err != nil {
		return err
	}
	_, mars := tdsOption(prelogin, tdsOptionMARS)
	if err = writeTDS(connection, tdsResponse, tdsPreloginAnswer(encryption, mars)); err != nil {
		return err
	}
	var login io.Reader = connection
	var answer io.Writer = connection
	if encryption != tdsEncryptNone {
		encrypted, handshakeErr := tdsHandshake(connection, secure)
		if handshakeErr != nil {
			return handshakeErr
		}
		// With only the login encrypted, the refusal goes out in clear. Nothing
		// may close the TLS end then: its goodbye would mix with the refusal.
		login = encrypted
		if encryption == tdsEncryptAll {
			answer = encrypted
		}
	}
	request, err := readTDS(login, tdsLogin7)
	if err != nil {
		return err
	}
	user, err := tdsUser(request)
	if err != nil {
		return err
	}
	return writeTDS(answer, tdsResponse, tdsRefusal(user, server))
}

// tdsOption returns the value of one option of a prelogin.
func tdsOption(prelogin []byte, kind byte) ([]byte, bool) {
	for list := prelogin; len(list) >= tdsOptionSize && list[0] != tdsOptionsEnd; list = list[tdsOptionSize:] {
		if list[0] != kind {
			continue
		}
		start := int(binary.BigEndian.Uint16(list[1:]))
		end := start + int(binary.BigEndian.Uint16(list[3:]))
		if end > len(prelogin) {
			return nil, false
		}
		return prelogin[start:end], true
	}
	return nil, false
}

// tdsEncryption is what both sides encrypt: what the client asks for.
func tdsEncryption(prelogin []byte) (byte, error) {
	asked, ok := tdsOption(prelogin, tdsOptionEncryption)
	if !ok || len(asked) != 1 {
		return 0, errTDSEncryption
	}
	if asked[0] == tdsEncryptLogin || asked[0] == tdsEncryptNone {
		return asked[0], nil
	}
	return tdsEncryptAll, nil
}

// tdsPreloginAnswer has the options SQL Server answers with. It names MARS,
// several requests at a time, only to a client that did.
func tdsPreloginAnswer(encryption byte, mars bool) []byte {
	type option struct {
		kind  byte
		value []byte
	}
	options := []option{
		{tdsOptionVersion, tdsVersion()},
		{tdsOptionEncryption, []byte{encryption}},
		{tdsOptionInstance, []byte{0}},
		{tdsOptionThread, nil},
	}
	if mars {
		options = append(options, option{tdsOptionMARS, []byte{0}})
	}
	var list, values []byte
	start := len(options)*tdsOptionSize + 1
	for _, option := range options {
		list = append(list, option.kind)
		list = binary.BigEndian.AppendUint16(list, safeconv.Uint16(start+len(values)))
		list = binary.BigEndian.AppendUint16(list, safeconv.Uint16(len(option.value)))
		values = append(values, option.value...)
	}
	return append(append(list, tdsOptionsEnd), values...)
}

// tdsHandshake sets up TLS the way TDS 7 does, with the handshake inside
// prelogin messages. SQL Server speaks at most TLS 1.2 this way.
func tdsHandshake(connection *bufferedConn, secure *tls.Config) (*tls.Conn, error) {
	secure = secure.Clone()
	secure.MaxVersion = tls.VersionTLS12 // #nosec G402 -- SQL Server has no TLS 1.3 inside TDS 7
	wrapped := &tdsHandshakeConn{bufferedConn: connection}
	encrypted := tls.Server(wrapped, secure)
	if err := encrypted.HandshakeContext(context.Background()); err != nil {
		return nil, err
	}
	wrapped.done = true
	return encrypted, nil
}

type tdsHandshakeConn struct {
	*bufferedConn

	pending []byte
	done    bool
}

func (c *tdsHandshakeConn) Read(destination []byte) (int, error) {
	for len(c.pending) == 0 {
		if c.done {
			return c.bufferedConn.Read(destination)
		}
		message, err := readTDS(c.bufferedConn, tdsPrelogin)
		if err != nil {
			return 0, err
		}
		c.pending = message
	}
	count := copy(destination, c.pending)
	c.pending = c.pending[count:]
	return count, nil
}

func (c *tdsHandshakeConn) Write(data []byte) (int, error) {
	if c.done {
		return c.bufferedConn.Write(data)
	}
	if err := writeTDS(c.bufferedConn, tdsPrelogin, data); err != nil {
		return 0, err
	}
	return len(data), nil
}

// tdsUser returns the user name of a Login7 message.
func tdsUser(login []byte) (string, error) {
	const characterSize = 2
	if len(login) < tdsUserField+4 {
		return "", errLoginCutOff
	}
	start := int(binary.LittleEndian.Uint16(login[tdsUserField:]))
	count := int(binary.LittleEndian.Uint16(login[tdsUserField+2:]))
	if count > tdsMaxName || start+count*characterSize > len(login) {
		return "", errTDSNoUser
	}
	characters := make([]uint16, count)
	for index := range characters {
		characters[index] = binary.LittleEndian.Uint16(login[start+index*characterSize:])
	}
	return string(utf16.Decode(characters)), nil
}

func tdsRefusal(user, server string) []byte {
	message := utf16.Encode([]rune("Login failed for user '" + user + "'."))
	name := utf16.Encode([]rune(server))
	name = name[:min(len(name), tdsMaxName)]

	body := binary.LittleEndian.AppendUint32(nil, tdsLoginFailed)
	body = append(body, tdsErrorState, tdsErrorClass)
	body = appendUTF16(binary.LittleEndian.AppendUint16(body, safeconv.Uint16(len(message))), message)
	body = appendUTF16(append(body, safeconv.Byte(len(name))), name)
	body = append(body, 0)                           // it came from no procedure
	body = binary.LittleEndian.AppendUint32(body, 1) // and from line 1

	refusal := binary.LittleEndian.AppendUint16([]byte{tdsTokenError}, safeconv.Uint16(len(body)))
	refusal = append(append(refusal, body...), tdsTokenDone)
	refusal = binary.LittleEndian.AppendUint16(refusal, tdsDoneError)
	return append(refusal, make([]byte, tdsDoneRest)...)
}

func appendUTF16(data []byte, text []uint16) []byte {
	for _, character := range text {
		data = binary.LittleEndian.AppendUint16(data, character)
	}
	return data
}

// readTDS reads one message of a kind, which may come in several packets.
func readTDS(reader io.Reader, kind byte) ([]byte, error) {
	var message bytes.Buffer
	header := make([]byte, tdsHeaderSize)
	for {
		if _, err := io.ReadFull(reader, header); err != nil {
			return nil, err
		}
		if header[0] != kind {
			return nil, fmt.Errorf("message %#x where %#x was expected", header[0], kind)
		}
		size := int(binary.BigEndian.Uint16(header[2:]))
		if size < tdsHeaderSize {
			return nil, errLoginCutOff
		}
		if message.Len()+size > loginMaxRequest {
			return nil, errLoginTooLong
		}
		if _, err := io.CopyN(&message, reader, int64(size-tdsHeaderSize)); err != nil {
			return nil, err
		}
		if header[1]&tdsLastPacket != 0 {
			return message.Bytes(), nil
		}
	}
}

func writeTDS(writer io.Writer, kind byte, message []byte) error {
	const room = tdsPacketSize - tdsHeaderSize
	var data []byte
	for number, last := byte(1), false; !last; number++ {
		part := message[:min(len(message), room)]
		message = message[len(part):]
		status := byte(0)
		if last = len(message) == 0; last {
			status = tdsLastPacket
		}
		data = binary.BigEndian.AppendUint16(append(data, kind, status), safeconv.Uint16(tdsHeaderSize+len(part)))
		data = append(append(data, 0, 0, number, 0), part...)
	}
	_, err := writer.Write(data)
	return err
}
