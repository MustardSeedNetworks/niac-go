// SPDX-License-Identifier: BUSL-1.1

package hostradio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// tcMsg is the part of struct tcmsg that says what a message is about.
type tcMsg struct{ index, handle, parent, info uint32 }

func parseTcMsg(data []byte) (tcMsg, bool) {
	if len(data) < sizeofTcMsg {
		return tcMsg{}, false
	}
	word := binary.NativeEndian.Uint32
	return tcMsg{index: word(data[4:]), handle: word(data[8:]), parent: word(data[12:]), info: word(data[16:])}, true
}

// apart fails with [ErrNotApart] when what [shutOutHost] set up is no longer
// there, and with another error when the kernel does not say.
func (o *ownInterface) apart(ctx context.Context) error {
	conn, err := dialRoute(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	index := safeconv.Uint32(o.added.Index)
	list := func(kind netlink.HeaderType, parent uint32) ([]netlink.Message, error) {
		about := make([]byte, sizeofTcMsg)
		binary.NativeEndian.PutUint32(about[4:], index)
		binary.NativeEndian.PutUint32(about[12:], parent)
		return conn.Execute(netlink.Message{
			Header: netlink.Header{Type: kind, Flags: netlink.Request | netlink.Dump}, Data: about,
		})
	}
	queues, err := list(unix.RTM_GETQDISC, 0)
	if err != nil {
		return fmt.Errorf("read the queues of %s: %w", o.added.Name, err)
	}
	if !silenced(queues, index) {
		return fmt.Errorf("%w: the queue that discards what the host sends", ErrNotApart)
	}
	filters, err := list(unix.RTM_GETTFILTER, ingressHandle)
	if err != nil {
		return fmt.Errorf("read the filters of %s: %w", o.added.Name, err)
	}
	if !deafened(filters, index) {
		return fmt.Errorf("%w: the filter that drops what clients send to the host", ErrNotApart)
	}
	return nil
}

// silenced reports whether the interface's root queue is the one of
// [silenceHost]. The kernel lists the queues of every interface.
func silenced(queues []netlink.Message, index uint32) bool {
	for _, message := range queues {
		if about, ok := parseTcMsg(message.Data); ok && about.index == index && about.parent == rootQueue {
			return attribute(message.Data[sizeofTcMsg:], unix.TCA_KIND) == "blackhole"
		}
	}
	return false
}

// deafened reports whether the first filter packets meet drops all of them, as
// [deafenHost] has it. One that another program put before it could let some by.
func deafened(filters []netlink.Message, index uint32) bool {
	for _, message := range filters {
		about, ok := parseTcMsg(message.Data)
		// The kernel lists each priority, with no handle, before its filters.
		if !ok || about.index != index || about.handle == 0 {
			continue
		}
		return about.info&0xffff == uint32(networkOrder(unix.ETH_P_ALL)) && dropsAll(message.Data[sizeofTcMsg:])
	}
	return false
}

func dropsAll(attributes []byte) bool {
	if attribute(attributes, unix.TCA_KIND) != "matchall" {
		return false
	}
	action := nested(attributes, unix.TCA_OPTIONS, matchAllAction, firstAction)
	verdict := nested(action, actionOptions, gactParameters)
	return attribute(action, actionKind) == "gact" && len(verdict) >= sizeofGact &&
		binary.NativeEndian.Uint32(verdict[8:]) == throwAway
}

// nested follows a path of attributes and returns what the last one holds, nil
// when one of them is missing.
func nested(attributes []byte, path ...uint16) []byte {
	for _, kind := range path {
		decoder, err := netlink.NewAttributeDecoder(attributes)
		if err != nil {
			return nil
		}
		attributes = nil
		for decoder.Next() {
			if decoder.Type() == kind {
				attributes = decoder.Bytes()
				break
			}
		}
	}
	return attributes
}

func attribute(attributes []byte, kind uint16) string {
	return unix.ByteSliceToString(nested(attributes, kind))
}

// disturbed waits until a queue or a filter of the interface changes, and fails
// once the interface is removed.
func (o *ownInterface) disturbed() error {
	for {
		messages, err := o.changes.Receive()
		if errors.Is(err, unix.ENOBUFS) {
			return nil // there were more changes than the kernel holds for us
		}
		if err != nil {
			return err
		}
		for _, message := range messages {
			about, ok := parseTcMsg(message.Data)
			if ok && about.index == safeconv.Uint32(o.added.Index) {
				return nil
			}
		}
	}
}

func watchChanges() (*netlink.Conn, error) {
	conn, err := netlink.Dial(unix.NETLINK_ROUTE, &netlink.Config{Groups: 1 << (unix.RTNLGRP_TC - 1)})
	if err != nil {
		return nil, fmt.Errorf("watch the host's queues: %w", err)
	}
	return conn, nil
}
