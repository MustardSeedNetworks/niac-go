package protocols

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"strings"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

var (
	errDHCPv6OptionTruncated = errors.New("a DHCPv6 option is longer than its message")
	errDHCPv6Identity        = errors.New("a DHCPv6 message needs one identifier of each kind, 1 to 130 octets long")
	errDHCPv6Association     = errors.New("a DHCPv6 identity association is too short")
	errDHCPv6TooMuch         = errors.New("a DHCPv6 message asks for too much at once")
)

// maxDHCPv6Associations is how many identity associations, and how many
// addresses in all of them, one message may carry. More would take the leases
// of many clients at once, and the answer would not fit a frame.
const maxDHCPv6Associations = 8

// dhcpv6Request is a client's message, taken apart.
type dhcpv6Request struct {
	*layers.DHCPv6

	client, server []byte
	associations   []dhcpv6Association
	refused        []dhcpv6Refusal
}

// dhcpv6Refusal is an association of a kind the server never grants: a
// temporary address or a delegated prefix.
type dhcpv6Refusal struct {
	kind layers.DHCPv6Opt
	iaid [dhcpv6IAIDLen]byte
}

type dhcpv6Association struct {
	iaid      [dhcpv6IAIDLen]byte
	addresses []netip.Addr
}

func parseDHCPv6Request(payload []byte) (dhcpv6Request, error) {
	message := &layers.DHCPv6{}
	if err := message.DecodeFromBytes(payload, gopacket.NilDecodeFeedback); err != nil {
		return dhcpv6Request{}, err
	}
	client, clientErr := dhcpv6IdentifierOf(message, layers.DHCPv6OptClientID)
	server, serverErr := dhcpv6IdentifierOf(message, layers.DHCPv6OptServerID)
	if err := errors.Join(clientErr, serverErr); err != nil {
		return dhcpv6Request{}, err
	}
	request := dhcpv6Request{DHCPv6: message, client: client, server: server}
	for _, data := range dhcpv6OptionData(message, layers.DHCPv6OptIANA) {
		association, err := parseDHCPv6Association(data)
		if err != nil {
			return dhcpv6Request{}, err
		}
		request.associations = append(request.associations, association)
	}
	for _, kind := range []layers.DHCPv6Opt{layers.DHCPv6OptIATA, layers.DHCPv6OptIAPD} {
		for _, data := range dhcpv6OptionData(message, kind) {
			if len(data) < dhcpv6IAIDLen {
				return dhcpv6Request{}, errDHCPv6Association
			}
			request.refused = append(request.refused, dhcpv6Refusal{kind: kind, iaid: [dhcpv6IAIDLen]byte(data)})
		}
	}
	addresses := 0
	for _, association := range request.associations {
		addresses += len(association.addresses)
	}
	if max(len(request.associations)+len(request.refused), addresses) > maxDHCPv6Associations {
		return dhcpv6Request{}, errDHCPv6TooMuch
	}
	return request, nil
}

// dhcpv6IdentifierOf is the client's or the server's identifier, nil when the
// message has none.
func dhcpv6IdentifierOf(message *layers.DHCPv6, kind layers.DHCPv6Opt) ([]byte, error) {
	identifiers := dhcpv6OptionData(message, kind)
	if len(identifiers) == 0 {
		return nil, nil
	}
	if len(identifiers) > 1 || len(identifiers[0]) == 0 || len(identifiers[0]) > maxDUIDSize {
		return nil, errDHCPv6Identity
	}
	return identifiers[0], nil
}

func dhcpv6OptionData(message *layers.DHCPv6, code layers.DHCPv6Opt) [][]byte {
	var found [][]byte
	for _, option := range message.Options {
		if option.Code == code {
			found = append(found, option.Data)
		}
	}
	return found
}

func parseDHCPv6Association(data []byte) (dhcpv6Association, error) {
	if len(data) < dhcpv6IAHeaderLen {
		return dhcpv6Association{}, errDHCPv6Association
	}
	association := dhcpv6Association{iaid: [dhcpv6IAIDLen]byte(data)}
	for rest := data[dhcpv6IAHeaderLen:]; len(rest) > 0; {
		if len(rest) < dhcpv6OptionHeaderLen {
			return dhcpv6Association{}, errDHCPv6OptionTruncated
		}
		code := layers.DHCPv6Opt(binary.BigEndian.Uint16(rest))
		end := dhcpv6OptionHeaderLen + int(binary.BigEndian.Uint16(rest[2:]))
		if end > len(rest) {
			return dhcpv6Association{}, errDHCPv6OptionTruncated
		}
		if value := rest[dhcpv6OptionHeaderLen:end]; code == layers.DHCPv6OptIAAddr {
			if len(value) < dhcpv6IAAddressLen {
				return dhcpv6Association{}, errDHCPv6OptionTruncated
			}
			association.addresses = append(association.addresses, netip.AddrFrom16([ipv6AddrSize]byte(value)))
		}
		rest = rest[end:]
	}
	return association, nil
}

func dhcpv6Status(code layers.DHCPv6StatusCode) layers.DHCPv6Option {
	return layers.NewDHCPv6Option(layers.DHCPv6OptStatusCode, binary.BigEndian.AppendUint16(nil, uint16(code)))
}

func dhcpv6Address(address netip.Addr, preferred, valid uint32) layers.DHCPv6Option {
	data := binary.BigEndian.AppendUint32(address.AsSlice(), preferred)
	return layers.NewDHCPv6Option(layers.DHCPv6OptIAAddr, binary.BigEndian.AppendUint32(data, valid))
}

// option answers a refused association with the reason. One for temporary
// addresses has no renewal times (RFC 8415 section 21.5).
func (r dhcpv6Refusal) option() layers.DHCPv6Option {
	if r.kind == layers.DHCPv6OptIATA {
		status := encodeDHCPv6Option(dhcpv6Status(layers.DHCPv6StatusCodeNoAddrsAvail))
		return layers.NewDHCPv6Option(r.kind, append(r.iaid[:], status...))
	}
	return layers.NewDHCPv6Option(r.kind,
		append(iaHeader(r.iaid, 0), encodeDHCPv6Option(dhcpv6Status(dhcpv6StatusNoPrefixAvail))...))
}

// iaHeader starts an identity association whose client renews at half the
// preferred lifetime and asks any server at four fifths of it (RFC 8415
// section 21.4).
func iaHeader(iaid [dhcpv6IAIDLen]byte, preferred uint32) []byte {
	const (
		renewDivisor  = 2
		rebindDivisor = 5
		rebindFactor  = 4
	)
	header := binary.BigEndian.AppendUint32(iaid[:], preferred/renewDivisor)
	return binary.BigEndian.AppendUint32(header, preferred/rebindDivisor*rebindFactor)
}

// encodeDHCPv6Option is an option as it stands inside another one.
func encodeDHCPv6Option(option layers.DHCPv6Option) []byte {
	data := binary.BigEndian.AppendUint16(nil, uint16(option.Code))
	data = binary.BigEndian.AppendUint16(data, option.Length)
	return append(data, option.Data...)
}

func encodeIPv6List(addresses []net.IP) []byte {
	data := make([]byte, 0, len(addresses)*ipv6AddrSize)
	for _, address := range addresses {
		data = append(data, address.To16()...)
	}
	return data
}

// encodeDNSNames writes names as RFC 1035 section 3.1 does, uncompressed.
func encodeDNSNames(names []string) []byte {
	var data []byte
	for _, name := range names {
		for label := range strings.SplitSeq(strings.TrimSuffix(name, "."), ".") {
			data = append(data, safeconv.Byte(len(label)))
			data = append(data, label...)
		}
		data = append(data, 0)
	}
	return data
}
