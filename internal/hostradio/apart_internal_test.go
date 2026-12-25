// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package hostradio

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"
)

const guarded = 7

func listed(t *testing.T, about tcMsg, fill func(*netlink.AttributeEncoder)) netlink.Message {
	t.Helper()
	header := make([]byte, sizeofTcMsg)
	for index, word := range []uint32{about.index, about.handle, about.parent, about.info} {
		binary.NativeEndian.PutUint32(header[4+4*index:], word)
	}
	encoder := netlink.NewAttributeEncoder()
	fill(encoder)
	attributes, err := encoder.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return netlink.Message{Data: slices.Concat(header, attributes)}
}

func kind(name string) func(*netlink.AttributeEncoder) {
	return func(e *netlink.AttributeEncoder) { e.String(unix.TCA_KIND, name) }
}

func TestSilencedReadsTheRootQueue(t *testing.T) {
	queue := func(index int, parent uint32, name string) netlink.Message {
		return listed(t, tcMsg{index: uint32(index), parent: parent}, kind(name))
	}
	elsewhere := queue(3, rootQueue, "blackhole")
	ingress := queue(guarded, ingressParent, "ingress")
	for name, test := range map[string]struct {
		queues []netlink.Message
		want   bool
	}{
		"as set up":            {[]netlink.Message{elsewhere, ingress, queue(guarded, rootQueue, "blackhole")}, true},
		"replaced":             {[]netlink.Message{elsewhere, ingress, queue(guarded, rootQueue, "fq_codel")}, false},
		"removed":              {[]netlink.Message{elsewhere, ingress}, false},
		"below another":        {[]netlink.Message{queue(guarded, 0x10001, "blackhole")}, false},
		"a message cut short":  {[]netlink.Message{{Data: []byte{0, 0, 0, 0, guarded}}}, false},
		"nothing is listed":    {nil, false},
		"only the other's own": {[]netlink.Message{elsewhere}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := silenced(test.queues, guarded); got != test.want {
				t.Errorf("silenced = %v", got)
			}
		})
	}
}

func TestDeafenedReadsTheFirstFilter(t *testing.T) {
	const pass = 0
	everything := uint32(networkOrder(unix.ETH_P_ALL))
	filter := func(index int, handle, protocol, verdict uint32) netlink.Message {
		parameters := make([]byte, sizeofGact)
		binary.NativeEndian.PutUint32(parameters[8:], verdict)
		about := tcMsg{index: uint32(index), handle: handle, parent: ingressHandle, info: filterPriority | protocol}
		return listed(t, about, matchAll(parameters))
	}
	ours := filter(guarded, 1, everything, throwAway)
	priority := listed(t, tcMsg{index: guarded, info: filterPriority | everything}, kind("matchall"))
	other := listed(t, tcMsg{index: guarded, handle: 1, info: filterPriority | everything}, kind("flower"))
	for name, test := range map[string]struct {
		filters []netlink.Message
		want    bool
	}{
		"as set up":              {[]netlink.Message{priority, ours}, true},
		"removed":                {nil, false},
		"only its priority":      {[]netlink.Message{priority}, false},
		"lets packets through":   {[]netlink.Message{priority, filter(guarded, 1, everything, pass)}, false},
		"drops IPv4 only":        {[]netlink.Message{filter(guarded, 1, uint32(networkOrder(unix.ETH_P_IP)), throwAway)}, false},
		"another one goes first": {[]netlink.Message{priority, other, ours}, false},
		"on another interface":   {[]netlink.Message{filter(3, 1, everything, throwAway)}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := deafened(test.filters, guarded); got != test.want {
				t.Errorf("deafened = %v", got)
			}
		})
	}
}
