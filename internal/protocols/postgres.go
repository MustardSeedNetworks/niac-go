package protocols

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// The start of the PostgreSQL frontend/backend protocol, up to the refusal.
const (
	postgresProtocol   = 3 // the major version, above the minor one
	postgresMajorShift = 16
	postgresMinorMask  = 0xFFFF
	postgresTLSRequest = 80877103
	postgresGSSRequest = 80877104
	postgresCancel     = 80877102
	postgresHeaderSize = 8 // the length, which counts itself, and the version

	postgresNoProtocol    = "0A000"
	postgresWrongPassword = "28P01"
	postgresNoUser        = "28000"
	postgresMaxUser       = 63 // bytes, up to a whole letter

	postgresAuthentication = 'R'
	postgresPassword       = 'p'
	postgresError          = 'E'
	postgresNegotiate      = 'v'
	postgresSASL           = 10
	postgresSASLContinue   = 11
	postgresNonceSize      = 18
	postgresSaltSize       = 16
)

var errPostgresPassword = errors.New("the client did not answer the question for its password")

// refusePostgresLogin goes on over TLS if the client asks for that, takes a
// password by SCRAM-SHA-256 and says that it is wrong, whatever it is.
func refusePostgresLogin(connection *bufferedConn, secure *tls.Config) error {
	var client io.ReadWriter = connection
	askedForGSS := false
	for {
		version, user, err := readPostgresStart(client)
		if err != nil {
			return err
		}
		switch {
		case version == postgresGSSRequest && !askedForGSS:
			askedForGSS = true
			_, err = client.Write([]byte{'N'})
		case version == postgresTLSRequest && client == connection:
			_, err = client.Write([]byte{'S'})
			client = tls.Server(connection, secure)
		case version == postgresCancel:
			return nil
		case version>>postgresMajorShift != postgresProtocol:
			return writePostgresError(client, postgresNoProtocol, fmt.Sprintf(
				"unsupported frontend protocol %d.%d: server supports 3.0 to 3.0",
				version>>postgresMajorShift, version&postgresMinorMask))
		default:
			return refusePostgresUser(client, version, user)
		}
		if err != nil {
			return err
		}
	}
}

// refusePostgresUser asks user for a password and says that it is wrong. A
// client of a later 3.x protocol learns first that this server speaks 3.0.
func refusePostgresUser(client io.ReadWriter, version uint32, user string) error {
	const version30, unknownOptions = postgresProtocol << postgresMajorShift, 0
	if version > version30 {
		answer := binary.BigEndian.AppendUint32(nil, version30)
		answer = binary.BigEndian.AppendUint32(answer, unknownOptions)
		if err := writePostgres(client, postgresNegotiate, answer); err != nil {
			return err
		}
	}
	if user == "" {
		return writePostgresError(client, postgresNoUser, "no PostgreSQL user name specified in startup packet")
	}
	if err := takePostgresPassword(client); err != nil {
		return err
	}
	if len(user) > postgresMaxUser {
		end := postgresMaxUser
		for end > 0 && !utf8.RuneStart(user[end]) {
			end--
		}
		user = user[:end]
	}
	return writePostgresError(client, postgresWrongPassword, `password authentication failed for user "`+user+`"`)
}

// takePostgresPassword leads the client through SCRAM (RFC 5802) up to its
// proof, which it does not look at.
func takePostgresPassword(client io.ReadWriter) error {
	if err := writePostgres(client, postgresAuthentication,
		append(binary.BigEndian.AppendUint32(nil, postgresSASL), "SCRAM-SHA-256\x00\x00"...)); err != nil {
		return err
	}
	first, err := readPostgresPassword(client)
	if err != nil {
		return err
	}
	_, nonce, found := strings.Cut(string(first), ",r=")
	if !found {
		return errPostgresPassword
	}
	secret := make([]byte, postgresNonceSize+postgresSaltSize)
	if _, err = rand.Read(secret); err != nil {
		return err
	}
	challenge := fmt.Appendf(binary.BigEndian.AppendUint32(nil, postgresSASLContinue), "r=%s%s,s=%s,i=4096", nonce,
		base64.StdEncoding.EncodeToString(secret[:postgresNonceSize]),
		base64.StdEncoding.EncodeToString(secret[postgresNonceSize:]))
	if err = writePostgres(client, postgresAuthentication, challenge); err != nil {
		return err
	}
	_, err = readPostgresPassword(client)
	return err
}

func readPostgresPassword(reader io.Reader) ([]byte, error) {
	const typeAndLength, lengthSize = 5, 4
	header := make([]byte, typeAndLength)
	if _, err := io.ReadFull(reader, header); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(header[1:])
	if header[0] != postgresPassword || size < lengthSize {
		return nil, errPostgresPassword
	}
	if size > loginMaxRequest {
		return nil, errLoginTooLong
	}
	message := make([]byte, size-lengthSize)
	_, err := io.ReadFull(reader, message)
	return message, err
}

// readPostgresStart reads the first message of a connection, which has no type:
// a protocol version or a request code, and for a version the user.
func readPostgresStart(reader io.Reader) (uint32, string, error) {
	header := make([]byte, postgresHeaderSize)
	if _, err := io.ReadFull(reader, header); err != nil {
		return 0, "", err
	}
	size, version := binary.BigEndian.Uint32(header), binary.BigEndian.Uint32(header[4:])
	if version>>postgresMajorShift != postgresProtocol {
		return version, "", nil
	}
	if size < postgresHeaderSize {
		return 0, "", errLoginCutOff
	}
	if size > loginMaxRequest {
		return 0, "", errLoginTooLong
	}
	body := make([]byte, size-postgresHeaderSize)
	if _, err := io.ReadFull(reader, body); err != nil {
		return 0, "", err
	}
	fields := strings.Split(string(body), "\x00")
	for index := 0; index+1 < len(fields); index += 2 {
		if fields[index] == "user" {
			return version, fields[index+1], nil
		}
	}
	return version, "", nil
}

func writePostgresError(writer io.Writer, code, message string) error {
	return writePostgres(writer, postgresError, []byte("SFATAL\x00VFATAL\x00C"+code+"\x00M"+message+"\x00\x00"))
}

func writePostgres(writer io.Writer, kind byte, message []byte) error {
	const lengthSize = 4
	data := binary.BigEndian.AppendUint32([]byte{kind}, safeconv.Uint32(lengthSize+len(message)))
	_, err := writer.Write(append(data, message...))
	return err
}
