// SPDX-License-Identifier: BUSL-1.1

package hostradio

import (
	"encoding/binary"
	"fmt"
	"os"
	"syscall"

	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	// Of linux/pkt_sched.h: where a queue for arriving packets hangs, and the
	// number it gets.
	ingressParent = 0xfffffff1
	ingressHandle = 0xffff0000
	// matchAllAction is TCA_MATCHALL_ACT of linux/pkt_cls.h.
	matchAllAction = 2
	// Of linux/pkt_cls.h and linux/tc_act/tc_gact.h: an action's name, its
	// options, the one option of a "gact", and the verdict in it.
	actionKind, actionOptions, gactParameters = 1, 2, 2
	firstAction                               = 1
	throwAway                                 = 2
	sizeofGact                                = 20
	filterPriority                            = 1 << 16
)

// openTraffic opens the only way in and out for the clients' traffic. It sees
// what arrives before the host does, and sends past the queue that swallows
// what the host says.
func openTraffic(added Link) (*os.File, error) {
	// Without a protocol the socket hears nothing until it is bound; with one
	// it would first hear every interface of the host.
	socket, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open the traffic of %s: %w", added.Name, err)
	}
	for _, option := range []int{unix.PACKET_QDISC_BYPASS, unix.PACKET_IGNORE_OUTGOING} {
		if err == nil {
			err = unix.SetsockoptInt(socket, unix.SOL_PACKET, option, 1)
		}
	}
	if err == nil {
		err = unix.Bind(socket, &unix.SockaddrLinklayer{Protocol: networkOrder(unix.ETH_P_ALL), Ifindex: added.Index})
	}
	if err != nil {
		_ = unix.Close(socket)
		return nil, fmt.Errorf("open the traffic of %s: %w", added.Name, err)
	}
	return os.NewFile(uintptr(socket), added.Name), nil
}

func networkOrder(value uint16) uint16 {
	return binary.NativeEndian.Uint16(binary.BigEndian.AppendUint16(nil, value))
}

func (o *ownInterface) receiveTraffic(buffer []byte) (int, error) { return o.traffic.Read(buffer) }

// sendTraffic never waits. A client that sleeps can fill what the kernel holds
// for it, and must not hold up anybody else.
func (o *ownInterface) sendTraffic(frame []byte) error {
	raw, err := o.traffic.SyscallConn()
	if err != nil {
		return err
	}
	var sendErr error
	err = raw.Write(func(socket uintptr) bool {
		_, sendErr = syscall.Write(int(socket), frame)
		return true
	})
	if err != nil {
		return err
	}
	return sendErr
}

// deafenHost keeps what clients send away from the host itself: from its
// services, which may listen on every interface, and from being forwarded into
// the networks it is connected to. The packet socket has its copy before this.
func deafenHost(conn *netlink.Conn, added Link) error {
	queue := make([]byte, sizeofTcMsg)
	binary.NativeEndian.PutUint32(queue[4:], safeconv.Uint32(added.Index))
	binary.NativeEndian.PutUint32(queue[8:], ingressHandle)
	binary.NativeEndian.PutUint32(queue[12:], ingressParent)
	err := change(conn, unix.RTM_NEWQDISC, netlink.Create|netlink.Excl, queue, func(e *netlink.AttributeEncoder) {
		e.String(unix.TCA_KIND, "ingress")
	})
	if err == nil {
		filter := make([]byte, sizeofTcMsg)
		copy(filter, queue[:8])
		binary.NativeEndian.PutUint32(filter[12:], ingressHandle)
		binary.NativeEndian.PutUint32(filter[16:], filterPriority|uint32(networkOrder(unix.ETH_P_ALL)))
		verdict := make([]byte, sizeofGact)
		binary.NativeEndian.PutUint32(verdict[8:], throwAway)
		err = change(conn, unix.RTM_NEWTFILTER, netlink.Create|netlink.Excl, filter, matchAll(verdict))
	}
	if err != nil {
		return fmt.Errorf("keep clients on %s away from the host: %w", added.Name, err)
	}
	return nil
}

// matchAll describes a filter that gives every packet the one verdict.
func matchAll(verdict []byte) func(*netlink.AttributeEncoder) {
	return func(e *netlink.AttributeEncoder) {
		e.String(unix.TCA_KIND, "matchall")
		e.Nested(unix.TCA_OPTIONS, func(options *netlink.AttributeEncoder) error {
			options.Nested(matchAllAction, func(actions *netlink.AttributeEncoder) error {
				actions.Nested(firstAction, func(action *netlink.AttributeEncoder) error {
					action.String(actionKind, "gact")
					action.Nested(actionOptions, func(gact *netlink.AttributeEncoder) error {
						gact.Bytes(gactParameters, verdict)
						return nil
					})
					return nil
				})
				return nil
			})
			return nil
		})
	}
}
