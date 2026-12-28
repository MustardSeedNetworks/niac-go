package protocols

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// The connection phase of the MySQL client/server protocol, up to the refusal.
const (
	mysqlProtocol   = 10
	mysqlVersion    = "8.0.40"
	mysqlPlugin     = "caching_sha2_password"
	mysqlCharset    = 0xFF // MySQL 8.0's default collation
	mysqlAutocommit = 0x0002
	mysqlSaltSize   = 20
	mysqlSaltFirst  = 8  // the part of the salt before the capabilities
	mysqlReserved   = 10 // zero bytes after them

	mysqlClientTLS = 0x0800
	// Protocol 4.1 with TLS, a database name, plugins, transactions, several
	// statements and results, attributes and session tracking.
	mysqlCapabilitiesLow  = 0xAA0F
	mysqlCapabilitiesHigh = 0x01FF

	mysqlHeaderSize   = 4
	mysqlTLSRequest   = 32 // the size of a TLS request, and where a login's user name starts
	mysqlMaxUser      = 128
	mysqlError        = 0xFF
	mysqlAccessDenied = 1045
)

var errMySQLNoUser = errors.New("the login has no user")

// refuseMySQLLogin greets a client, goes on over TLS if the client asks for
// that, and refuses its login.
func refuseMySQLLogin(connection *bufferedConn, secure *tls.Config, number uint32) error {
	greeting, err := mysqlGreeting(number)
	if err != nil {
		return err
	}
	if err = writeMySQL(connection, 0, greeting); err != nil {
		return err
	}
	var client io.ReadWriter = connection
	sequence, login, err := readMySQL(client)
	if err == nil && len(login) == mysqlTLSRequest && binary.LittleEndian.Uint32(login)&mysqlClientTLS != 0 {
		client = tls.Server(connection, secure)
		sequence, login, err = readMySQL(client)
	}
	if err != nil {
		return err
	}
	user, password, err := mysqlLogin(login)
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(connection.RemoteAddr().String())
	if err != nil {
		return err
	}
	using := "NO"
	if password {
		using = "YES"
	}
	refusal := binary.LittleEndian.AppendUint16([]byte{mysqlError}, mysqlAccessDenied)
	refusal = fmt.Appendf(refusal, "#28000Access denied for user '%s'@'%s' (using password: %s)", user, host, using)
	return writeMySQL(client, sequence+1, refusal)
}

func mysqlGreeting(number uint32) ([]byte, error) {
	salt := make([]byte, mysqlSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	for index := range salt {
		salt[index] |= 1 // a zero byte would end it early
	}
	greeting := append([]byte{mysqlProtocol}, mysqlVersion+"\x00"...)
	greeting = binary.LittleEndian.AppendUint32(greeting, number)
	greeting = append(append(greeting, salt[:mysqlSaltFirst]...), 0)
	greeting = binary.LittleEndian.AppendUint16(greeting, mysqlCapabilitiesLow)
	greeting = append(greeting, mysqlCharset)
	greeting = binary.LittleEndian.AppendUint16(greeting, mysqlAutocommit)
	greeting = binary.LittleEndian.AppendUint16(greeting, mysqlCapabilitiesHigh)
	greeting = append(greeting, mysqlSaltSize+1)
	greeting = append(greeting, make([]byte, mysqlReserved)...)
	greeting = append(append(greeting, salt[mysqlSaltFirst:]...), 0)
	return append(greeting, mysqlPlugin+"\x00"...), nil
}

// mysqlLogin returns the user of a login and whether a password came with it.
func mysqlLogin(login []byte) (string, bool, error) {
	if len(login) < mysqlTLSRequest {
		return "", false, errLoginCutOff
	}
	user, rest, found := bytes.Cut(login[mysqlTLSRequest:], []byte{0})
	if !found || len(user) > mysqlMaxUser {
		return "", false, errMySQLNoUser
	}
	return string(user), len(rest) > 0 && rest[0] != 0, nil
}

func readMySQL(reader io.Reader) (byte, []byte, error) {
	header := make([]byte, mysqlHeaderSize)
	if _, err := io.ReadFull(reader, header); err != nil {
		return 0, nil, err
	}
	sequence := header[3]
	header[3] = 0 // the length has three bytes
	size := binary.LittleEndian.Uint32(header)
	if size > loginMaxRequest {
		return 0, nil, errLoginTooLong
	}
	payload := make([]byte, size)
	_, err := io.ReadFull(reader, payload)
	return sequence, payload, err
}

func writeMySQL(writer io.Writer, sequence byte, payload []byte) error {
	header := binary.LittleEndian.AppendUint32(nil, safeconv.Uint32(len(payload)))
	header[3] = sequence
	_, err := writer.Write(append(header, payload...))
	return err
}
