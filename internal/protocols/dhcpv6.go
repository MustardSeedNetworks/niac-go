package protocols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	dhcpv6ClientPort = 546
	dhcpv6HopLimit   = 64

	// maxDUIDSize is a two-octet type and at most 128 octets (RFC 8415
	// section 11.1). A server repeats the client's in every answer.
	maxDUIDSize = 130
	// maxDHCPv6Leases bounds what clients can make one server remember.
	maxDHCPv6Leases = 4096
	// dhcpv6OfferHold is how long an address in an Advertise waits for its
	// Request.
	dhcpv6OfferHold = time.Minute
	// dhcpv6DeclineHold is how long an address stays out of use after a client
	// found another host using it.
	dhcpv6DeclineHold = time.Hour
	// maxDHCPv6Declined bounds those addresses. They do not count as leases,
	// so that a client that declines everything leaves room for the others.
	maxDHCPv6Declined = 64

	dhcpv6IAHeaderLen     = 12 // IAID, T1 and T2, of an IA_NA and an IA_PD
	dhcpv6IAIDLen         = 4
	dhcpv6IAAddressLen    = 24 // address, preferred and valid lifetime
	dhcpv6OptionHeaderLen = 4
	ipv6AddrSize          = 16

	// dhcpv6StatusNoPrefixAvail is missing in gopacket (RFC 8415 section 21.13).
	dhcpv6StatusNoPrefixAvail layers.DHCPv6StatusCode = 6
	// ntpSuboptionServerAddress carries one address (RFC 5908 section 4.1).
	ntpSuboptionServerAddress layers.DHCPv6Opt = 1
)

// dhcpv6Server is one device's DHCPv6 server (RFC 8415). It keeps nothing
// across a reload. Its identifier comes from the device's MAC address and it
// takes a client's word for an address that is free, so a client keeps what it
// has.
type dhcpv6Server struct {
	device    *config.Device
	config    *config.DHCPv6Config
	duid      []byte
	pools     []dhcpv6Range
	now       func() time.Time
	mu        sync.Mutex
	addresses map[dhcpv6Binding]netip.Addr
	held      map[netip.Addr]dhcpv6Hold
	// declined says until when an address another host uses stays out.
	declined map[netip.Addr]time.Time
	search   dhcpv6Search
}

// dhcpv6Search is how far one message's search for free addresses has come, so
// that its associations together walk over the held ones once.
type dhcpv6Search struct {
	swept   bool // the expired leases are gone
	pool    int
	address netip.Addr
}

type dhcpv6Range struct {
	first, last netip.Addr
	// routers is the address every router of the network answers to (RFC 4291
	// section 2.6.1).
	routers netip.Addr
}

// dhcpv6Binding is one identity association of one client.
type dhcpv6Binding struct {
	duid string
	iaid [dhcpv6IAIDLen]byte
}

// dhcpv6Hold keeps an address from everyone but its binding.
type dhcpv6Hold struct {
	binding dhcpv6Binding
	until   time.Time
}

// dhcpv6Link is what a server knows of the client's link.
type dhcpv6Link struct {
	contains func(netip.Addr) bool
	// occupied reports an address of a simulated device.
	occupied func(netip.Addr) bool
}

func newDHCPv6Server(device *config.Device) (*dhcpv6Server, error) {
	settings := *device.DHCPv6Config
	settings.FillLifetimes() // a lifetime of 0 would end every address at once
	server := &dhcpv6Server{
		device: device, config: &settings, now: time.Now,
		addresses: make(map[dhcpv6Binding]netip.Addr), held: make(map[netip.Addr]dhcpv6Hold),
		declined: make(map[netip.Addr]time.Time),
	}
	identifier := layers.DHCPv6DUID{
		Type: layers.DHCPv6DUIDTypeLL, HardwareType: []byte{0, byte(layers.LinkTypeEthernet)},
		LinkLayerAddress: device.MACAddress,
	}
	server.duid = identifier.Encode()
	for _, pool := range server.config.Pools {
		first, last, err := pool.Range()
		if err != nil {
			return nil, err
		}
		routers := pool.Prefix().Masked().Addr()
		server.pools = append(server.pools, dhcpv6Range{first: first, last: last, routers: routers})
	}
	return server, nil
}

// addressed reports whether request is one this server may answer: a client
// says who it is, and names a server exactly in the messages meant for one
// (RFC 8415 section 16).
func (s *dhcpv6Server) addressed(request dhcpv6Request) bool {
	toUs := bytes.Equal(request.server, s.duid)
	asks := func(kinds ...layers.DHCPv6MsgType) bool { return slices.Contains(kinds, request.MsgType) }
	if asks(layers.DHCPv6MsgTypeInformationRequest) {
		return len(request.associations)+len(request.refused) == 0 && (request.server == nil || toUs)
	}
	if request.client == nil {
		return false
	}
	if asks(layers.DHCPv6MsgTypeSolicit, layers.DHCPv6MsgTypeConfirm, layers.DHCPv6MsgTypeRebind) {
		return request.server == nil
	}
	return toUs && asks(layers.DHCPv6MsgTypeRequest, layers.DHCPv6MsgTypeRenew,
		layers.DHCPv6MsgTypeRelease, layers.DHCPv6MsgTypeDecline)
}

// answer is the server's reply to request, or nil when it has nothing to say.
func (s *dhcpv6Server) answer(request dhcpv6Request, link dhcpv6Link) *layers.DHCPv6 {
	if !s.addressed(request) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.search = dhcpv6Search{}

	reply := &layers.DHCPv6{MsgType: layers.DHCPv6MsgTypeReply, TransactionID: request.TransactionID}
	reply.Options = append(reply.Options, layers.NewDHCPv6Option(layers.DHCPv6OptServerID, s.duid))
	if request.client != nil {
		reply.Options = append(reply.Options, layers.NewDHCPv6Option(layers.DHCPv6OptClientID, request.client))
	}
	if request.MsgType == layers.DHCPv6MsgTypeConfirm {
		if len(s.pools) == 0 {
			return nil // it does not know which addresses belong here
		}
		return confirmDHCPv6(request, reply, link)
	}
	if request.MsgType == layers.DHCPv6MsgTypeRelease || request.MsgType == layers.DHCPv6MsgTypeDecline {
		s.giveBack(request, reply)
		return reply
	}
	if request.MsgType == layers.DHCPv6MsgTypeSolicit {
		reply.MsgType = layers.DHCPv6MsgTypeAdvertise
		reply.Options = append(reply.Options,
			layers.NewDHCPv6Option(layers.DHCPv6OptPreference, []byte{s.config.Preference}))
	}
	granted := false
	for _, association := range request.associations {
		option, ok := s.associate(request, association, link)
		reply.Options = append(reply.Options, option)
		granted = granted || ok
	}
	if request.MsgType == layers.DHCPv6MsgTypeRebind && !granted {
		return nil // another server may know the client
	}
	for _, refusal := range request.refused {
		reply.Options = append(reply.Options, refusal.option())
	}
	reply.Options = append(reply.Options, s.settings()...)
	return reply
}

// associate gives an identity association its address, or says why not, and
// reports whether it did. An address the client named and does not get back
// ends at once (RFC 8415 section 18.3.4).
func (s *dhcpv6Server) associate(
	request dhcpv6Request, association dhcpv6Association, link dhcpv6Link,
) (layers.DHCPv6Option, bool) {
	hold := time.Duration(s.config.ValidLifetime) * time.Second
	if request.MsgType == layers.DHCPv6MsgTypeSolicit {
		hold = dhcpv6OfferHold
	}
	renewing := request.MsgType == layers.DHCPv6MsgTypeRenew || request.MsgType == layers.DHCPv6MsgTypeRebind
	binding := dhcpv6Binding{duid: string(request.client), iaid: association.iaid}
	offLink := request.MsgType == layers.DHCPv6MsgTypeRequest && len(s.pools) > 0 &&
		slices.ContainsFunc(association.addresses, func(address netip.Addr) bool { return !link.contains(address) })
	if offLink { // the client has moved and has to start over (RFC 8415 section 18.3.2)
		return layers.NewDHCPv6Option(layers.DHCPv6OptIANA, append(iaHeader(association.iaid, 0),
			encodeDHCPv6Option(dhcpv6Status(layers.DHCPv6StatusCodeNotOnLink))...)), false
	}
	granted, ok := s.keep(binding, association.addresses, link)
	if !ok && !renewing {
		granted, ok = s.free(link)
	}
	if ok {
		ok = s.hold(binding, granted, hold)
	}
	var content []byte
	renewAfter := uint32(0)
	switch {
	case ok:
		renewAfter = s.config.PreferredLifetime
		content = encodeDHCPv6Option(dhcpv6Address(granted, s.config.PreferredLifetime, s.config.ValidLifetime))
	case renewing:
		content = encodeDHCPv6Option(dhcpv6Status(layers.DHCPv6StatusCodeNoBinding))
	default:
		content = encodeDHCPv6Option(dhcpv6Status(layers.DHCPv6StatusCodeNoAddrsAvail))
	}
	if renewing {
		for _, address := range association.addresses {
			if address != granted {
				content = append(content, encodeDHCPv6Option(dhcpv6Address(address, 0, 0))...)
			}
		}
	}
	return layers.NewDHCPv6Option(layers.DHCPv6OptIANA,
		append(iaHeader(association.iaid, renewAfter), content...)), ok
}

// keep is the address binding already has, or the first one it asks for that
// nobody else holds.
func (s *dhcpv6Server) keep(
	binding dhcpv6Binding, asked []netip.Addr, link dhcpv6Link,
) (netip.Addr, bool) {
	if address, bound := s.addresses[binding]; bound {
		if s.usable(address, link) && !link.occupied(address) {
			return address, true
		}
		s.drop(binding)
	}
	for _, address := range asked {
		if s.usable(address, link) && !s.taken(address) && !link.occupied(address) {
			return address, true
		}
	}
	return netip.Addr{}, false
}

// free is the first address of the pools that nobody holds. It steps over those
// in use and no others, so the size of a pool does not matter.
func (s *dhcpv6Server) free(link dhcpv6Link) (netip.Addr, bool) {
	if !s.room() {
		return netip.Addr{}, false
	}
	for index, pool := range s.pools {
		if index < s.search.pool || !link.contains(pool.first) {
			continue
		}
		start := pool.first
		if index == s.search.pool && s.search.address.IsValid() {
			start = s.search.address
		}
		for address := start; address.IsValid() && address.Compare(pool.last) <= 0; address = address.Next() {
			if !link.contains(address) {
				break
			}
			if address != pool.routers && !s.taken(address) && !link.occupied(address) {
				s.search.pool, s.search.address = index, address
				return address, true
			}
		}
	}
	s.search.pool = len(s.pools) // nothing is left for the next association either
	return netip.Addr{}, false
}

func (s *dhcpv6Server) usable(address netip.Addr, link dhcpv6Link) bool {
	return link.contains(address) && slices.ContainsFunc(s.pools, func(pool dhcpv6Range) bool {
		return address != pool.routers && pool.first.Compare(address) <= 0 && address.Compare(pool.last) <= 0
	})
}

func (s *dhcpv6Server) taken(address netip.Addr) bool {
	now := s.now()
	return now.Before(s.held[address].until) || now.Before(s.declined[address])
}

// hold keeps address for binding and reports false when the server remembers
// as many as it may. It never shortens what the binding already has.
func (s *dhcpv6Server) hold(binding dhcpv6Binding, address netip.Addr, lasting time.Duration) bool {
	until := s.now().Add(lasting)
	current, held := s.held[address]
	if !held && !s.room() {
		return false
	}
	if held && current.binding == binding && current.until.After(until) {
		until = current.until
	}
	if held && current.binding != binding {
		delete(s.addresses, current.binding)
	}
	s.addresses[binding] = address
	s.held[address] = dhcpv6Hold{binding: binding, until: until}
	return true
}

// room reports whether the server may remember one more address.
func (s *dhcpv6Server) room() bool {
	if len(s.held) >= maxDHCPv6Leases && !s.search.swept {
		s.dropExpired()
		s.search.swept = true
	}
	return len(s.held) < maxDHCPv6Leases
}

func (s *dhcpv6Server) dropExpired() {
	now := s.now()
	for address, hold := range s.held {
		if !now.Before(hold.until) {
			delete(s.held, address)
			delete(s.addresses, hold.binding)
		}
	}
}

func (s *dhcpv6Server) drop(binding dhcpv6Binding) {
	delete(s.held, s.addresses[binding])
	delete(s.addresses, binding)
}

// giveBack takes the addresses a client releases or declines from it.
func (s *dhcpv6Server) giveBack(request dhcpv6Request, reply *layers.DHCPv6) {
	for _, association := range request.associations {
		binding := dhcpv6Binding{duid: string(request.client), iaid: association.iaid}
		address, bound := s.addresses[binding]
		if !bound || !slices.Contains(association.addresses, address) {
			reply.Options = append(reply.Options, layers.NewDHCPv6Option(layers.DHCPv6OptIANA,
				append(iaHeader(association.iaid, 0),
					encodeDHCPv6Option(dhcpv6Status(layers.DHCPv6StatusCodeNoBinding))...)))
			continue
		}
		s.drop(binding)
		if request.MsgType == layers.DHCPv6MsgTypeDecline {
			s.decline(address)
		}
	}
	reply.Options = append(reply.Options, dhcpv6Status(layers.DHCPv6StatusCodeSuccess))
}

// decline keeps address out of use for a while. The one that is out longest
// gives way when there are too many.
func (s *dhcpv6Server) decline(address netip.Addr) {
	if len(s.declined) >= maxDHCPv6Declined {
		oldest := address
		for candidate, until := range s.declined {
			if oldest == address || until.Before(s.declined[oldest]) {
				oldest = candidate
			}
		}
		delete(s.declined, oldest)
	}
	s.declined[address] = s.now().Add(dhcpv6DeclineHold)
}

// confirmDHCPv6 says whether the addresses of a client that may have moved
// still fit its link.
func confirmDHCPv6(request dhcpv6Request, reply *layers.DHCPv6, link dhcpv6Link) *layers.DHCPv6 {
	named, status := false, layers.DHCPv6StatusCodeSuccess
	for _, association := range request.associations {
		for _, address := range association.addresses {
			named = true
			if !link.contains(address) {
				status = layers.DHCPv6StatusCodeNotOnLink
			}
		}
	}
	if !named {
		return nil
	}
	reply.Options = append(reply.Options, dhcpv6Status(status))
	return reply
}

// settings are the options every client gets.
func (s *dhcpv6Server) settings() layers.DHCPv6Options {
	var options layers.DHCPv6Options
	add := func(code layers.DHCPv6Opt, data []byte) {
		if len(data) > 0 {
			options = append(options, layers.NewDHCPv6Option(code, data))
		}
	}
	add(layers.DHCPv6OptDNSServers, encodeIPv6List(s.config.DNSServers))
	add(layers.DHCPv6OptDomainList, encodeDNSNames(s.config.DomainList))
	add(layers.DHCPv6OptSNTPServers, encodeIPv6List(s.config.SNTPServers))
	for _, address := range s.config.NTPServers {
		add(layers.DHCPv6OptNTPServer,
			encodeDHCPv6Option(layers.NewDHCPv6Option(ntpSuboptionServerAddress, address.To16())))
	}
	add(layers.DHCPv6OptSIPServersAddressList, encodeIPv6List(s.config.SIPServers))
	add(layers.DHCPv6OptSIPServersDomainList, encodeDNSNames(s.config.SIPDomains))
	return options
}

func (s *Stack) configureDHCPv6Server(device *config.Device) {
	if device.DHCPv6Config.Silent() {
		logging.Warningf("%s has DHCPv6 settings, but its server is off and answers nobody", device.Name)
	}
	if device.DHCPv6Config == nil || !device.DHCPv6Config.Enabled || len(device.MACAddress) != SizeOfMac {
		return
	}
	server, err := newDHCPv6Server(device)
	if err != nil {
		logging.Warningf("DHCPv6: %s has no server: %v", device.Name, err)
		return
	}
	s.dhcpv6Servers[device] = server
}

// handleDHCPv6Packet lets every server on the client's link answer. Clients
// speak to the servers' group from their link-local address; what comes to one
// server's own address was never invited (RFC 8415 section 18.4).
func (s *Stack) handleDHCPv6Packet(pkt *Packet, ip *layers.IPv6, udp *layers.UDP) {
	if s.refusesHostLease(pkt) {
		return
	}
	if !ip.DstIP.Equal(net.ParseIP("ff02::1:2")) || !ip.SrcIP.IsLinkLocalUnicast() {
		return
	}
	request, err := parseDHCPv6Request(udp.Payload)
	if err != nil {
		if s.GetDebugLevel() >= DebugLevelInfo {
			logging.Debugf("DHCPv6: unreadable message sn=%d: %v", pkt.SerialNumber, err)
		}
		return
	}
	s.IncrementStat("dhcp_requests")
	for _, device := range s.devicesFor(pkt.VLAN).GetAll() {
		server := s.dhcpv6Servers[device]
		if server == nil || s.fabric != nil && !s.fabric.onClientLink(device) {
			continue
		}
		reply := server.answer(request, s.dhcpv6LinkOf(server, pkt.VLAN))
		if reply == nil {
			continue
		}
		if sendErr := s.sendDHCPv6Reply(device, reply, pkt, ip.SrcIP); sendErr != nil {
			logging.Debugf("DHCPv6: %s could not answer: %v", device.Name, sendErr)
			continue
		}
		if stat := dhcpv6Stat(request, reply); stat != "" {
			s.IncrementStat(stat)
		}
	}
}

// dhcpv6Stat is the counter a reply belongs to: an offer or a grant of an
// address, or of the settings alone. It is empty for a refusal and for the
// answers that give nothing.
func dhcpv6Stat(request dhcpv6Request, reply *layers.DHCPv6) string {
	grants := slices.ContainsFunc(dhcpv6OptionData(reply, layers.DHCPv6OptIANA), func(association []byte) bool {
		content := association[dhcpv6IAHeaderLen:]
		return len(content) > dhcpv6OptionHeaderLen &&
			layers.DHCPv6Opt(binary.BigEndian.Uint16(content)) == layers.DHCPv6OptIAAddr
	})
	switch {
	case grants && reply.MsgType == layers.DHCPv6MsgTypeAdvertise:
		return "dhcp_offers"
	case grants, request.MsgType == layers.DHCPv6MsgTypeInformationRequest:
		return "dhcp_acks"
	}
	return ""
}

// dhcpv6LinkOf is the client's link as server sees it. A session without
// networks has one link, which is where the server's pools are.
func (s *Stack) dhcpv6LinkOf(server *dhcpv6Server, vlan int) dhcpv6Link {
	link := dhcpv6Link{
		contains: server.inNetwork,
		occupied: func(address netip.Addr) bool {
			return len(s.devicesFor(vlan).GetByIP(address.AsSlice())) > 0
		},
	}
	if s.fabric != nil {
		link.contains = s.fabric.attachmentPrefixV6().Contains
		link.occupied = func(address netip.Addr) bool {
			_, owned := s.fabric.interfacesByAddrV6[address]
			return owned || len(s.devices.GetByIP(address.AsSlice())) > 0
		}
	}
	return link
}

func (s *dhcpv6Server) inNetwork(address netip.Addr) bool {
	return slices.ContainsFunc(s.config.Pools, func(pool config.DHCPv6Pool) bool {
		return pool.Prefix().Contains(address)
	})
}

func (s *Stack) sendDHCPv6Reply(device *config.Device, reply *layers.DHCPv6, request *Packet, client net.IP) error {
	ip := &layers.IPv6{
		Version: ipv6Version, HopLimit: dhcpv6HopLimit, NextHeader: layers.IPProtocolUDP,
		SrcIP: linkLocalAddress(device), DstIP: client,
	}
	udp := &layers.UDP{SrcPort: UDPPortDHCPv6, DstPort: dhcpv6ClientPort}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		return fmt.Errorf("checksum a DHCPv6 reply: %w", err)
	}
	buffer := gopacket.NewSerializeBuffer()
	err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		&layers.Ethernet{
			SrcMAC: device.MACAddress, DstMAC: request.GetSourceMAC(), EthernetType: layers.EthernetTypeIPv6,
		}, ip, udp, reply)
	if err != nil {
		return fmt.Errorf("serialize a DHCPv6 reply: %w", err)
	}
	return s.SendRawPacketVLAN(buffer.Bytes(), request.VLAN)
}
