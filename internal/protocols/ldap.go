package protocols

import (
	"bufio"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"slices"
	"strings"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// A directory server (RFC 4511) that holds no entries: it lets a client in
// without a name, says what it is, and refuses every login and change.
const (
	berInteger    = 0x02
	berOctets     = 0x04
	berEnumerated = 0x0A
	berSequence   = 0x30
	berSet        = 0x31

	ldapBind          = 0x60
	ldapUnbind        = 0x42
	ldapSearch        = 0x63
	ldapModify        = 0x66
	ldapAdd           = 0x68
	ldapDelete        = 0x4A
	ldapRename        = 0x6C
	ldapCompare       = 0x6E
	ldapAbandon       = 0x50
	ldapExtended      = 0x77
	ldapSearchEntry   = 0x64
	ldapSearchDone    = 0x65
	ldapDeleteAnswer  = 0x6B
	ldapSimpleBind    = 0x80
	ldapExtendedName  = 0x80
	ldapExtendedValue = 0x8B

	ldapSuccess         = 0
	ldapProtocolError   = 2
	ldapNoAuthMethod    = 7
	ldapStrongerAuth    = 8
	ldapNoSuchObject    = 32
	ldapWrongPassword   = 49
	ldapUnwilling       = 53
	ldapVersion         = 3
	ldapBaseObject      = 0
	ldapStartTLSRequest = "1.3.6.1.4.1.1466.20037"
	ldapWhoAmI          = "1.3.6.1.4.1.4203.1.11.3"
)

var errLDAPMessage = errors.New("not an LDAP message")

// newDirectoryServer serves ldap and ldaps.
func newDirectoryServer(stack *Stack, certificate deviceCertificates) *connectionServer {
	return &connectionServer{
		tcpSessionTable: newTCPSessionTable(stack),
		answer: func(client net.Conn, more func(), port layers.TCPPort, device *config.Device) error {
			secure := certificate.serverConfig(device)
			if port == TCPPortLDAPS {
				client, secure = tls.Server(client, secure), nil
			}
			return serveLDAP(client, more, secure)
		},
	}
}

// serveLDAP answers requests until the client leaves. secure is what StartTLS
// changes to; it is nil on a connection that is encrypted already.
func serveLDAP(client net.Conn, more func(), secure *tls.Config) error {
	stream := &bufferedConn{Conn: client, reader: bufio.NewReader(client)}
	for {
		id, operation, request, err := readLDAP(stream)
		if err != nil {
			return err
		}
		if operation == ldapUnbind {
			return nil
		}
		if operation == ldapAbandon {
			continue // without an answer, and without more time
		}
		more()
		answer, startTLS, err := ldapAnswer(id, operation, request, secure != nil)
		if err != nil {
			return err
		}
		if _, err = stream.Write(answer); err != nil {
			return err
		}
		if startTLS {
			encrypted := tls.Server(stream, secure)
			stream, secure = &bufferedConn{Conn: encrypted, reader: bufio.NewReader(encrypted)}, nil
		}
	}
}

// ldapAnswer returns the answer to one request, and whether TLS starts after it.
func ldapAnswer(id []byte, operation byte, request berReader, canStartTLS bool) ([]byte, bool, error) {
	switch operation {
	case ldapBind:
		return ldapResult(id, operation+1, ldapBindCode(request)), false, nil
	case ldapSearch:
		entry, code := ldapRoot(request)
		var answer []byte
		if entry != nil {
			answer = ldapMessage(id, berAppend(nil, ldapSearchEntry, entry))
		}
		return append(answer, ldapResult(id, ldapSearchDone, code)...), false, nil
	case ldapAdd, ldapModify, ldapRename:
		return ldapResult(id, operation+1, ldapStrongerAuth), false, nil
	case ldapDelete:
		return ldapResult(id, ldapDeleteAnswer, ldapStrongerAuth), false, nil
	case ldapCompare:
		return ldapResult(id, operation+1, ldapNoSuchObject), false, nil
	case ldapExtended:
		switch name, _ := request.next(ldapExtendedName); string(name) {
		case ldapStartTLSRequest:
			if canStartTLS {
				return ldapResult(id, operation+1, ldapSuccess), true, nil
			}
		case ldapWhoAmI: // nobody: no login succeeds
			return ldapResult(id, operation+1, ldapSuccess, ldapExtendedValue), false, nil
		}
		return ldapResult(id, operation+1, ldapProtocolError), false, nil
	default:
		return nil, false, errLDAPMessage
	}
}

// ldapBindCode lets a client in that gives neither a name nor a password.
func ldapBindCode(request berReader) byte {
	version, _ := request.next(berInteger)
	name, ok := request.next(berOctets)
	if !ok || len(version) != 1 || version[0] != ldapVersion {
		return ldapProtocolError
	}
	password, simple := request.next(ldapSimpleBind)
	switch {
	case !simple:
		return ldapNoAuthMethod
	case len(password) > 0:
		return ldapWrongPassword
	case len(name) > 0:
		return ldapUnwilling
	default:
		return ldapSuccess
	}
}

// ldapRoot returns what a search finds: the server's own entry, the root DSE,
// for a search at the empty name, and otherwise nothing.
func ldapRoot(request berReader) ([]byte, byte) {
	base, ok := request.next(berOctets)
	scope, scopeOK := request.next(berEnumerated)
	if !ok || !scopeOK || len(scope) != 1 {
		return nil, ldapProtocolError
	}
	if len(base) > 0 || scope[0] != ldapBaseObject {
		return nil, ldapNoSuchObject
	}
	const aliases, limits, typesOnly = berEnumerated, 2, 0x01
	_, _ = request.next(aliases)
	for range limits {
		_, _ = request.next(berInteger)
	}
	names, _ := request.next(typesOnly)
	_, _ = request.any() // the filter: the entry has an object class, for which clients ask
	wanted, ok := request.next(berSequence)
	if !ok {
		return nil, ldapProtocolError
	}
	var asked []string
	for list := berReader(wanted); ; {
		name, more := list.next(berOctets)
		if !more {
			break
		}
		asked = append(asked, strings.ToLower(string(name)))
	}
	onlyNames := len(names) == 1 && names[0] != 0
	return berAppend(berAppend(nil, berOctets, nil), berSequence, ldapRootAttributes(asked, onlyNames)), ldapSuccess
}

func ldapRootAttributes(asked []string, onlyNames bool) []byte {
	var list []byte
	for _, attribute := range []struct {
		name, group string // the group's sign, or "" for an attribute sent without being asked for
		values      []string
	}{
		{"objectClass", "*", []string{"top"}},
		{"supportedExtension", "+", []string{ldapStartTLSRequest, ldapWhoAmI}},
		{"supportedLDAPVersion", "+", []string{"3"}},
	} {
		if !slices.Contains(asked, strings.ToLower(attribute.name)) && !slices.Contains(asked, attribute.group) &&
			(len(asked) > 0 || attribute.group != "*") {
			continue
		}
		var values []byte
		if !onlyNames {
			for _, value := range attribute.values {
				values = berAppend(values, berOctets, []byte(value))
			}
		}
		list = berAppend(
			list,
			berSequence,
			berAppend(berAppend(nil, berOctets, []byte(attribute.name)), berSet, values),
		)
	}
	return list
}

func ldapMessage(id, operation []byte) []byte {
	return berAppend(nil, berSequence, append(berAppend(nil, berInteger, id), operation...))
}

// ldapResult is a result without a name or a message, and with an empty field
// for each of extra.
func ldapResult(id []byte, kind, code byte, extra ...byte) []byte {
	result := berAppend(nil, berEnumerated, []byte{code})
	result = berAppend(berAppend(result, berOctets, nil), berOctets, nil)
	for _, field := range extra {
		result = berAppend(result, field, nil)
	}
	return ldapMessage(id, berAppend(nil, kind, result))
}

// readLDAP reads one message and returns its number, the kind of its request
// and the request.
func readLDAP(reader io.Reader) ([]byte, byte, berReader, error) {
	const shortHeader, longLength, longest = 2, 0x80, 4
	header := make([]byte, shortHeader+longest)
	if _, err := io.ReadFull(reader, header[:shortHeader]); err != nil {
		return nil, 0, nil, err
	}
	size := uint32(header[1])
	if size > longLength {
		count := int(size - longLength)
		if count > longest {
			return nil, 0, nil, errRequestTooLong
		}
		if _, err := io.ReadFull(reader, header[shortHeader+longest-count:]); err != nil {
			return nil, 0, nil, err
		}
		size = binary.BigEndian.Uint32(header[shortHeader:])
	}
	if header[0] != berSequence || header[1] == longLength {
		return nil, 0, nil, errLDAPMessage
	}
	if size > maxServiceRequest {
		return nil, 0, nil, errRequestTooLong
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, 0, nil, err
	}
	message := berReader(body)
	id, ok := message.next(berInteger)
	operation, request, more := message.element()
	if !ok || !more || len(id) == 0 || len(id) > longest {
		return nil, 0, nil, errLDAPMessage
	}
	return id, operation, request, nil
}

// berReader reads the elements of BER data (X.690) one after another. Clients
// write lengths in more bytes than they need, which the DER of encoding/asn1
// does not allow.
type berReader []byte

// element returns the next element. Only definite lengths are used in LDAP.
func (r *berReader) element() (byte, []byte, bool) {
	const header, longLength, longest, bits = 2, 0x80, 4, 8
	data := *r
	if len(data) < header {
		return 0, nil, false
	}
	tag, size, start := data[0], int(data[1]), header
	if size >= longLength {
		count := size - longLength
		if count == 0 || count > longest || len(data) < header+count {
			return 0, nil, false
		}
		size, start = 0, header+count
		for _, part := range data[header:start] {
			size = size<<bits | int(part)
		}
	}
	if size > len(data)-start {
		return 0, nil, false
	}
	*r = data[start+size:]
	return tag, data[start : start+size], true
}

// next returns the next element if it has the tag, and otherwise leaves it.
func (r *berReader) next(tag byte) ([]byte, bool) {
	rest := *r
	got, value, ok := rest.element()
	if !ok || got != tag {
		return nil, false
	}
	*r = rest
	return value, true
}

func (r *berReader) any() ([]byte, bool) {
	_, value, ok := r.element()
	return value, ok
}

func berAppend(data []byte, tag byte, value []byte) []byte {
	const shortest, twoBytes = 0x80, 0x82
	data = append(data, tag)
	if len(value) < shortest {
		data = append(data, safeconv.Byte(len(value)))
	} else {
		data = binary.BigEndian.AppendUint16(append(data, twoBytes), safeconv.Uint16(len(value)))
	}
	return append(data, value...)
}
