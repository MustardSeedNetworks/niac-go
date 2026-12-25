// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package hostradio

import (
	"net"
	"testing"
	"time"

	"github.com/mdlayher/genetlink"
	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"
)

func encoded(tb testing.TB, fill func(*netlink.AttributeEncoder)) []byte {
	tb.Helper()
	encoder := netlink.NewAttributeEncoder()
	fill(encoder)
	data, err := encoder.Encode()
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

func receivedFrame(tb testing.TB) []byte {
	tb.Helper()
	return encoded(tb, func(e *netlink.AttributeEncoder) {
		e.Bytes(unix.NL80211_ATTR_MAC, make([]byte, 6))
		e.Bytes(unix.NL80211_ATTR_FRAME, []byte{0x40, 0})
		e.Int32(unix.NL80211_ATTR_RX_SIGNAL_DBM, -48)
	})
}

func listedClient(tb testing.TB) []byte {
	tb.Helper()
	return encoded(tb, func(e *netlink.AttributeEncoder) {
		e.Bytes(unix.NL80211_ATTR_MAC, []byte{2, 0, 0, 0, 0, 7})
		e.Nested(unix.NL80211_ATTR_STA_INFO, func(info *netlink.AttributeEncoder) error {
			info.Uint32(unix.NL80211_STA_INFO_INACTIVE_TIME, 1500)
			return nil
		})
	})
}

func messageOf(command uint8, data []byte) genetlink.Message {
	return genetlink.Message{Header: genetlink.Header{Command: command}, Data: data}
}

func TestDecodeFrame(t *testing.T) {
	data := receivedFrame(t)
	frame, ok := decodeFrame(messageOf(unix.NL80211_CMD_FRAME, data))
	if !ok || len(frame.Data) != 2 || frame.SignalDBM != -48 || frame.Stranger != nil {
		t.Errorf("a frame = %+v, %v", frame, ok)
	}
	if frame, ok = decodeFrame(messageOf(unix.NL80211_CMD_UNEXPECTED_FRAME, data)); !ok || len(frame.Stranger) != 6 {
		t.Errorf("a stranger's frame = %+v, %v", frame, ok)
	}
	if _, ok = decodeFrame(messageOf(unix.NL80211_CMD_FRAME_TX_STATUS, data)); ok {
		t.Error("the report about a frame of our own was taken for one received")
	}
}

func TestDecodeSilence(t *testing.T) {
	client, since, err := decodeSilence(listedClient(t))
	if err != nil || client.String() != "02:00:00:00:00:07" || since != 1500*time.Millisecond {
		t.Errorf("silence = %v, %v, %v", client, since, err)
	}
}

// The kernel lays these messages out, with what a client sent inside.
func FuzzKernelMessages(f *testing.F) {
	f.Add(receivedFrame(f))
	f.Add(listedClient(f))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, command := range []uint8{unix.NL80211_CMD_FRAME, unix.NL80211_CMD_UNEXPECTED_FRAME} {
			if frame, ok := decodeFrame(messageOf(command, data)); ok && len(frame.Data)+len(frame.Stranger) == 0 {
				t.Error("a message with nothing in it was handed on")
			}
		}
		var client net.HardwareAddr
		client, _, _ = decodeSilence(data)
		_ = client.String()
	})
}
