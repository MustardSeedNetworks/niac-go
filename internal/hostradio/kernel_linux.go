// SPDX-License-Identifier: BUSL-1.1

package hostradio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"sync"

	"github.com/mdlayher/genetlink"
	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	dtimPeriod = 2
	mBmPerDBm  = 100
	// noAddress is IN6_ADDR_GEN_MODE_NONE of linux/if_link.h.
	noAddress = 1
	// rootQueue is TC_H_ROOT of linux/pkt_sched.h, and sizeofTcMsg the size of
	// struct tcmsg: family, interface, handle, parent and info, a word each.
	rootQueue   = 0xffffffff
	sizeofTcMsg = 20
)

type nl80211 struct{}

func newKernel() kernel { return nl80211{} }

func (nl80211) interfaces(ctx context.Context) ([]wireless, error) {
	conn, err := dial(ctx)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // a kernel without Wi-Fi has no wireless interface
	}
	if err != nil {
		return nil, err
	}
	defer conn.close()
	messages, err := conn.do(unix.NL80211_CMD_GET_INTERFACE, netlink.Dump, nil)
	if err != nil {
		return nil, fmt.Errorf("list Wi-Fi interfaces: %w", err)
	}
	found := make([]wireless, 0, len(messages))
	for _, message := range messages {
		entry, decodeErr := decodeInterface(message.Data)
		if decodeErr != nil {
			return nil, fmt.Errorf("read a Wi-Fi interface: %w", decodeErr)
		}
		// A Wi-Fi Direct device has no interface to take down or to name.
		if entry.Index == 0 {
			continue
		}
		if err = entry.readHostState(); err != nil {
			return nil, err
		}
		found = append(found, entry)
	}
	return found, nil
}

func (nl80211) setUp(link Link, up bool) error {
	if err := setLinkUp(link, up); !errors.Is(err, unix.ENODEV) {
		return err
	}
	return nil // the adapter was unplugged, and its state went with it
}

func (nl80211) serve(ctx context.Context, radio uint32, ap AccessPoint) (serving, error) {
	conn, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	added, err := conn.addInterface(radio, ap)
	if err != nil {
		conn.close()
		return nil, err
	}
	onAir := &ownInterface{conn: conn, added: added}
	// Before the link is up, so the first client is not missed.
	if onAir.frames, err = listen(ctx, added); err != nil {
		return nil, errors.Join(err, onAir.remove(ctx))
	}
	if err = shutOutHost(ctx, added); err != nil {
		return nil, errors.Join(err, onAir.remove(ctx))
	}
	// Before anybody can join, so that no change is missed.
	if onAir.changes, err = watchChanges(); err != nil {
		return nil, errors.Join(err, onAir.remove(ctx))
	}
	if err = conn.startAccessPoint(added, ap); err != nil {
		return nil, errors.Join(err, onAir.remove(ctx))
	}
	// After the link is up: a packet socket on one that is down has failed.
	if onAir.traffic, err = openTraffic(added); err != nil {
		return nil, errors.Join(err, onAir.remove(ctx))
	}
	return onAir, nil
}

func (nl80211) powerPerInterface(ctx context.Context, radio uint32) (bool, error) {
	conn, err := dial(ctx)
	if err != nil {
		return false, err
	}
	defer conn.close()
	// One radio's description comes in several messages.
	messages, err := conn.do(unix.NL80211_CMD_GET_WIPHY, netlink.Dump, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_WIPHY, radio)
		e.Flag(unix.NL80211_ATTR_SPLIT_WIPHY_DUMP, true)
	})
	if err != nil {
		return false, fmt.Errorf("read what the radio can do: %w", err)
	}
	for _, message := range messages {
		decoder, decodeErr := netlink.NewAttributeDecoder(message.Data)
		if decodeErr != nil {
			return false, decodeErr
		}
		for decoder.Next() {
			if decoder.Type() == unix.NL80211_ATTR_FEATURE_FLAGS {
				return decoder.Uint32()&unix.NL80211_FEATURE_VIF_TXPOWER != 0, nil
			}
		}
		if err = decoder.Err(); err != nil {
			return false, err
		}
	}
	return false, nil
}

// ownInterface is the interface NIAC added, and the conversation it lives by.
type ownInterface struct {
	conn  *connection
	added Link
	// frames is a connection of its own: a frame that arrived while a command
	// waits for its answer would be taken for that answer.
	frames *connection
	// traffic is a packet socket for what the joined clients send and get.
	traffic *os.File
	// changes hears of every queue and filter that changes on this host.
	changes *netlink.Conn
}

func (o *ownInterface) link() Link { return o.added }

func (o *ownInterface) limitPower(ctx context.Context, dBm int) error {
	_, err := o.conn.within(ctx, unix.NL80211_CMD_SET_WIPHY, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(o.added.Index))
		e.Uint32(unix.NL80211_ATTR_WIPHY_TX_POWER_SETTING, unix.NL80211_TX_POWER_LIMITED)
		e.Uint32(unix.NL80211_ATTR_WIPHY_TX_POWER_LEVEL, safeconv.Uint32(dBm*mBmPerDBm))
	})
	return err
}

func (o *ownInterface) remove(ctx context.Context) error {
	defer o.conn.close()
	if o.frames != nil {
		o.frames.close()
	}
	if o.traffic != nil {
		_ = o.traffic.Close()
	}
	if o.changes != nil {
		_ = o.changes.Close()
	}
	return o.conn.removeInterface(ctx, o.added.Index)
}

func (w *wireless) readHostState() error {
	iface, err := net.InterfaceByIndex(w.Index)
	if err != nil {
		return fmt.Errorf("read %s: %w", w.Name, err)
	}
	w.up = iface.Flags&net.FlagUp != 0
	addresses, err := iface.Addrs()
	if err != nil {
		return fmt.Errorf("read the addresses of %s: %w", w.Name, err)
	}
	for _, address := range addresses {
		if prefix, ok := address.(*net.IPNet); ok && !prefix.IP.IsLinkLocalUnicast() {
			w.address = prefix.IP.String()
		}
	}
	return nil
}

func decodeInterface(data []byte) (wireless, error) {
	var entry wireless
	decoder, err := netlink.NewAttributeDecoder(data)
	if err != nil {
		return entry, err
	}
	for decoder.Next() {
		switch decoder.Type() {
		case unix.NL80211_ATTR_IFINDEX:
			entry.Index = int(decoder.Uint32())
		case unix.NL80211_ATTR_IFNAME:
			entry.Name = decoder.String()
		case unix.NL80211_ATTR_WIPHY:
			entry.radio = decoder.Uint32()
		case unix.NL80211_ATTR_IFTYPE:
			kind := decoder.Uint32()
			entry.monitor = kind == unix.NL80211_IFTYPE_MONITOR
			entry.accessPoint = kind == unix.NL80211_IFTYPE_AP
		case unix.NL80211_ATTR_SSID:
			entry.network = true
		}
	}
	return entry, decoder.Err()
}

// connection is one conversation with the kernel's Wi-Fi. What is created on
// it with NL80211_ATTR_SOCKET_OWNER lives no longer than it does.
type connection struct {
	// commands makes a time limit and the command it is meant for one step.
	commands sync.Mutex
	conn     *genetlink.Conn
	family   genetlink.Family
}

func dial(ctx context.Context) (*connection, error) {
	conn, err := genetlink.Dial(nil)
	if err != nil {
		return nil, fmt.Errorf("open the kernel's Wi-Fi interface: %w", err)
	}
	c := &connection{conn: conn}
	if err = c.bound(ctx); err == nil {
		c.family, err = conn.GetFamily(unix.NL80211_GENL_NAME)
	}
	if err != nil {
		c.close()
		return nil, fmt.Errorf("find the kernel's Wi-Fi interface: %w", err)
	}
	return c, nil
}

func (c *connection) bound(ctx context.Context) error {
	deadline, _ := ctx.Deadline()
	return c.conn.SetDeadline(deadline)
}

func (c *connection) close() { _ = c.conn.Close() }

func (c *connection) do(
	command uint8, flags netlink.HeaderFlags, attributes func(*netlink.AttributeEncoder),
) ([]genetlink.Message, error) {
	encoder := netlink.NewAttributeEncoder()
	if attributes != nil {
		attributes(encoder)
	}
	data, err := encoder.Encode()
	if err != nil {
		return nil, err
	}
	return c.conn.Execute(
		genetlink.Message{Header: genetlink.Header{Command: command, Version: c.family.Version}, Data: data},
		c.family.ID, netlink.Request|flags,
	)
}

func (c *connection) within(
	ctx context.Context, command uint8, flags netlink.HeaderFlags, attributes func(*netlink.AttributeEncoder),
) ([]genetlink.Message, error) {
	c.commands.Lock()
	defer c.commands.Unlock()
	if err := c.bound(ctx); err != nil {
		return nil, err
	}
	return c.do(command, flags, attributes)
}

// addInterface adds NIAC's own interface to the radio, with the authored
// address. The kernel answers with the interface, so no acknowledgement is
// asked for: it would be left unread and be taken for the next answer.
func (c *connection) addInterface(radio uint32, ap AccessPoint) (Link, error) {
	host, err := net.InterfaceByName(ap.Host)
	if err != nil {
		return Link{}, err
	}
	name := fmt.Sprintf("niac%d", host.Index)
	answer, err := c.do(unix.NL80211_CMD_NEW_INTERFACE, 0, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_WIPHY, radio)
		e.String(unix.NL80211_ATTR_IFNAME, name)
		e.Uint32(unix.NL80211_ATTR_IFTYPE, unix.NL80211_IFTYPE_AP)
		e.Bytes(unix.NL80211_ATTR_MAC, ap.BSSID)
		e.Flag(unix.NL80211_ATTR_SOCKET_OWNER, true)
	})
	if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EINVAL) {
		return Link{}, fmt.Errorf("%w: %w", ErrNoAccessPoint, err)
	}
	if err != nil {
		return Link{}, fmt.Errorf("add an interface to the radio of %s: %w", ap.Host, err)
	}
	for _, message := range answer {
		made, decodeErr := decodeInterface(message.Data)
		if decodeErr == nil && made.Index != 0 {
			return made.Link, nil
		}
	}
	return Link{}, fmt.Errorf("the kernel did not name the interface it added to the radio of %s", ap.Host)
}

func (c *connection) startAccessPoint(added Link, ap AccessPoint) error {
	if err := setLinkUp(added, true); err != nil {
		return fmt.Errorf("bring up the access point on %s: %w", ap.Host, err)
	}
	_, err := c.do(unix.NL80211_CMD_START_AP, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(added.Index))
		e.Bytes(unix.NL80211_ATTR_BEACON_HEAD, ap.BeaconHead)
		if len(ap.BeaconTail) > 0 {
			e.Bytes(unix.NL80211_ATTR_BEACON_TAIL, ap.BeaconTail)
		}
		e.Uint32(unix.NL80211_ATTR_BEACON_INTERVAL, ap.BeaconInterval)
		e.Uint32(unix.NL80211_ATTR_DTIM_PERIOD, dtimPeriod)
		e.Bytes(unix.NL80211_ATTR_SSID, []byte(ap.SSID))
		e.Uint32(unix.NL80211_ATTR_AUTH_TYPE, unix.NL80211_AUTHTYPE_OPEN_SYSTEM)
		e.Uint32(unix.NL80211_ATTR_WIPHY_FREQ, ap.FrequencyMHz)
		e.Uint32(unix.NL80211_ATTR_CHANNEL_WIDTH, unix.NL80211_CHAN_WIDTH_20_NOHT)
		e.Uint32(unix.NL80211_ATTR_CENTER_FREQ1, ap.FrequencyMHz)
		if len(ap.GroupKey) > 0 {
			e.Flag(unix.NL80211_ATTR_PRIVACY, true)
			e.Uint32(unix.NL80211_ATTR_WPA_VERSIONS, unix.NL80211_WPA_VERSION_2)
			e.Uint32(unix.NL80211_ATTR_CIPHER_SUITES_PAIRWISE, cipherCCMP)
			e.Uint32(unix.NL80211_ATTR_CIPHER_SUITE_GROUP, cipherCCMP)
			e.Uint32(unix.NL80211_ATTR_AKM_SUITES, keyManagePSK)
		}
	})
	if errors.Is(err, unix.EINVAL) {
		return fmt.Errorf("%w: %d MHz: %w", ErrChannelRefused, ap.FrequencyMHz, err)
	}
	if err != nil {
		return fmt.Errorf("start the access point on %s: %w", ap.Host, err)
	}
	// The simulation is all a client reaches. Without this the kernel would
	// pass on what one client sends to another.
	_, err = c.do(unix.NL80211_CMD_SET_BSS, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(added.Index))
		e.Uint8(unix.NL80211_ATTR_AP_ISOLATE, 1)
	})
	if err != nil {
		return fmt.Errorf("keep the clients on %s apart: %w", ap.Host, err)
	}
	if len(ap.GroupKey) > 0 {
		return c.setGroupKey(added, ap.GroupKey)
	}
	return nil
}

func (c *connection) removeInterface(ctx context.Context, index int) error {
	_, err := c.within(ctx, unix.NL80211_CMD_DEL_INTERFACE, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(index))
	})
	if errors.Is(err, unix.ENODEV) {
		return nil // the adapter was unplugged, and the interface went with it
	}
	return err
}

// shutOutHost keeps the host and the access point's clients apart, before it
// comes up: neither hears the other.
func shutOutHost(ctx context.Context, added Link) error {
	conn, err := dialRoute(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if err = silenceHost(conn, added); err != nil {
		return err
	}
	return deafenHost(conn, added)
}

func dialRoute(ctx context.Context) (*netlink.Conn, error) {
	conn, err := netlink.Dial(unix.NETLINK_ROUTE, nil)
	if err != nil {
		return nil, fmt.Errorf("open the kernel's list of interfaces: %w", err)
	}
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// silenceHost keeps the host from speaking on the access point. The kernel
// throws away what any program of the host sends there: its own IPv6, a network
// manager's DHCP client, or one that sends raw frames on every interface.
// Management frames do not pass this queue. Without an IPv6 address there is
// less to throw away, but a network manager may set one again.
func silenceHost(conn *netlink.Conn, added Link) error {
	index := safeconv.Uint32(added.Index)

	queue := make([]byte, sizeofTcMsg)
	binary.NativeEndian.PutUint32(queue[4:], index)
	binary.NativeEndian.PutUint32(queue[12:], rootQueue)
	err := change(conn, unix.RTM_NEWQDISC, netlink.Create|netlink.Replace, queue, func(e *netlink.AttributeEncoder) {
		e.String(unix.TCA_KIND, "blackhole")
	})
	if err != nil {
		return fmt.Errorf("keep the host silent on %s: %w", added.Name, err)
	}

	link := make([]byte, unix.SizeofIfInfomsg)
	binary.NativeEndian.PutUint32(link[4:], index)
	err = change(conn, unix.RTM_SETLINK, 0, link, func(e *netlink.AttributeEncoder) {
		e.Nested(unix.IFLA_AF_SPEC, func(families *netlink.AttributeEncoder) error {
			families.Nested(unix.AF_INET6, func(ipv6 *netlink.AttributeEncoder) error {
				ipv6.Uint8(unix.IFLA_INET6_ADDR_GEN_MODE, noAddress)
				return nil
			})
			return nil
		})
	})
	if err != nil && !errors.Is(err, unix.EAFNOSUPPORT) { // a host without IPv6
		return fmt.Errorf("keep the host's IPv6 off %s: %w", added.Name, err)
	}
	return nil
}

func change(
	conn *netlink.Conn, kind netlink.HeaderType, flags netlink.HeaderFlags, header []byte,
	fill func(*netlink.AttributeEncoder),
) error {
	encoder := netlink.NewAttributeEncoder()
	fill(encoder)
	attributes, err := encoder.Encode()
	if err != nil {
		return err
	}
	_, err = conn.Execute(netlink.Message{
		Header: netlink.Header{Type: kind, Flags: netlink.Request | netlink.Acknowledge | flags},
		Data:   slices.Concat(header, attributes),
	})
	return err
}

// setLinkUp raises or lowers a link, and fails with ENODEV when the interface
// of that name is no longer the one meant.
func setLinkUp(link Link, up bool) error {
	socket, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(socket) }()
	request, err := unix.NewIfreq(link.Name)
	if err != nil {
		return err
	}
	if err = unix.IoctlIfreq(socket, unix.SIOCGIFINDEX, request); err != nil {
		return err
	}
	if int(request.Uint32()) != link.Index {
		return unix.ENODEV
	}
	if err = unix.IoctlIfreq(socket, unix.SIOCGIFFLAGS, request); err != nil {
		return err
	}
	flags := request.Uint16() &^ unix.IFF_UP
	if up {
		flags |= unix.IFF_UP
	}
	request.SetUint16(flags)
	err = unix.IoctlIfreq(socket, unix.SIOCSIFFLAGS, request)
	if errors.Is(err, unix.ERFKILL) {
		return ErrSwitchedOff
	}
	return err
}
