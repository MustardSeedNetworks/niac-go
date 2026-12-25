// SPDX-License-Identifier: BUSL-1.1

package hostradio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/mdlayher/genetlink"
	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// listen asks the kernel for every frame a client can sign on or off with.
func listen(ctx context.Context, added Link) (*connection, error) {
	c, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	index := safeconv.Uint32(added.Index)
	for _, kind := range dot11.RequestKinds() {
		if _, err = c.do(unix.NL80211_CMD_REGISTER_FRAME, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
			e.Uint32(unix.NL80211_ATTR_IFINDEX, index)
			e.Uint16(unix.NL80211_ATTR_FRAME_TYPE, uint16(kind))
			e.Bytes(unix.NL80211_ATTR_FRAME_MATCH, nil)
		}); err != nil {
			break
		}
	}
	if err == nil {
		_, err = c.do(unix.NL80211_CMD_UNEXPECTED_FRAME, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
			e.Uint32(unix.NL80211_ATTR_IFINDEX, index)
		})
	}
	if err == nil {
		// From here on it only waits, for as long as the access point runs.
		err = c.conn.SetDeadline(time.Time{})
	}
	if err != nil {
		c.close()
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EINVAL) {
			return nil, fmt.Errorf("%w: %w", ErrOwnSignOn, err)
		}
		return nil, fmt.Errorf("listen for clients: %w", err)
	}
	return c, nil
}

func (o *ownInterface) receive() (Frame, error) {
	for {
		messages, _, err := o.frames.conn.Receive()
		if errors.Is(err, unix.ENOBUFS) {
			continue // more came than was read; clients ask again
		}
		if err != nil {
			return Frame{}, err
		}
		for _, message := range messages {
			if frame, ok := decodeFrame(message); ok {
				return frame, nil
			}
		}
	}
}

func decodeFrame(message genetlink.Message) (Frame, bool) {
	var frame Frame
	stranger := message.Header.Command == unix.NL80211_CMD_UNEXPECTED_FRAME
	if message.Header.Command != unix.NL80211_CMD_FRAME && !stranger {
		return frame, false
	}
	decoder, err := netlink.NewAttributeDecoder(message.Data)
	if err != nil {
		return frame, false
	}
	for decoder.Next() {
		switch decoder.Type() {
		case unix.NL80211_ATTR_FRAME:
			frame.Data = decoder.Bytes()
		case unix.NL80211_ATTR_RX_SIGNAL_DBM:
			frame.SignalDBM = int(decoder.Int32())
		case unix.NL80211_ATTR_MAC:
			if stranger {
				frame.Stranger = decoder.Bytes()
			}
		}
	}
	return frame, decoder.Err() == nil && (len(frame.Data) > 0 || len(frame.Stranger) > 0)
}

func (o *ownInterface) send(ctx context.Context, frame []byte, once bool) error {
	// The kernel answers a frame it repeats with a number for it, and then an
	// acknowledgement would be left unread.
	flags := netlink.HeaderFlags(0)
	if once {
		flags = netlink.Acknowledge
	}
	_, err := o.conn.within(ctx, unix.NL80211_CMD_FRAME, flags, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(o.added.Index))
		e.Bytes(unix.NL80211_ATTR_FRAME, frame)
		e.Flag(unix.NL80211_ATTR_DONT_WAIT_FOR_ACK, once)
	})
	return err
}

func (o *ownInterface) admit(ctx context.Context, client Client) error {
	// The flags are a mask and a value: "authorized" is named, and set.
	const flagWords = 8
	allowed := binary.NativeEndian.AppendUint32(make([]byte, 0, flagWords), 1<<unix.NL80211_STA_FLAG_AUTHORIZED)
	if client.Waiting {
		allowed = binary.NativeEndian.AppendUint32(allowed, 0)
	} else {
		allowed = binary.NativeEndian.AppendUint32(allowed, 1<<unix.NL80211_STA_FLAG_AUTHORIZED)
	}
	_, err := o.conn.within(ctx, unix.NL80211_CMD_NEW_STATION, netlink.Acknowledge,
		func(e *netlink.AttributeEncoder) {
			e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(o.added.Index))
			e.Bytes(unix.NL80211_ATTR_MAC, client.MAC)
			e.Uint16(unix.NL80211_ATTR_STA_AID, client.ID)
			e.Uint16(unix.NL80211_ATTR_STA_LISTEN_INTERVAL, client.ListenInterval)
			e.Uint16(unix.NL80211_ATTR_STA_CAPABILITY, client.Capability)
			e.Bytes(unix.NL80211_ATTR_STA_SUPPORTED_RATES, client.Rates)
			e.Bytes(unix.NL80211_ATTR_STA_FLAGS2, allowed)
		})
	return err
}

const (
	cipherCCMP    = 0x000fac04
	keyManagePSK  = 0x000fac02
	groupKeyIndex = 1
)

func (o *ownInterface) trust(ctx context.Context, mac net.HardwareAddr, key []byte) error {
	index := safeconv.Uint32(o.added.Index)
	_, err := o.conn.within(ctx, unix.NL80211_CMD_NEW_KEY, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, index)
		e.Bytes(unix.NL80211_ATTR_MAC, mac)
		e.Nested(unix.NL80211_ATTR_KEY, func(attributes *netlink.AttributeEncoder) error {
			attributes.Bytes(unix.NL80211_KEY_DATA, key)
			attributes.Uint32(unix.NL80211_KEY_CIPHER, cipherCCMP)
			attributes.Uint8(unix.NL80211_KEY_IDX, 0)
			return nil
		})
	})
	if err != nil {
		return fmt.Errorf("set the key of %s: %w", mac, err)
	}
	const flagWords = 8
	allowed := binary.NativeEndian.AppendUint32(make([]byte, 0, flagWords), 1<<unix.NL80211_STA_FLAG_AUTHORIZED)
	allowed = binary.NativeEndian.AppendUint32(allowed, 1<<unix.NL80211_STA_FLAG_AUTHORIZED)
	_, err = o.conn.within(ctx, unix.NL80211_CMD_SET_STATION, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, index)
		e.Bytes(unix.NL80211_ATTR_MAC, mac)
		e.Bytes(unix.NL80211_ATTR_STA_FLAGS2, allowed)
	})
	return err
}

// setGroupKey is for what the access point sends to everybody.
func (c *connection) setGroupKey(added Link, key []byte) error {
	index := safeconv.Uint32(added.Index)
	_, err := c.do(unix.NL80211_CMD_NEW_KEY, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, index)
		e.Nested(unix.NL80211_ATTR_KEY, func(attributes *netlink.AttributeEncoder) error {
			attributes.Bytes(unix.NL80211_KEY_DATA, key)
			attributes.Uint32(unix.NL80211_KEY_CIPHER, cipherCCMP)
			attributes.Uint8(unix.NL80211_KEY_IDX, groupKeyIndex)
			return nil
		})
	})
	if err != nil {
		return fmt.Errorf("add the group key: %w", err)
	}
	_, err = c.do(unix.NL80211_CMD_SET_KEY, netlink.Acknowledge, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, index)
		e.Nested(unix.NL80211_ATTR_KEY, func(attributes *netlink.AttributeEncoder) error {
			attributes.Uint8(unix.NL80211_KEY_IDX, groupKeyIndex)
			attributes.Flag(unix.NL80211_KEY_DEFAULT, true)
			attributes.Nested(unix.NL80211_KEY_DEFAULT_TYPES, func(types *netlink.AttributeEncoder) error {
				types.Flag(unix.NL80211_KEY_DEFAULT_TYPE_MULTICAST, true)
				return nil
			})
			return nil
		})
	})
	if err != nil {
		return fmt.Errorf("use the group key: %w", err)
	}
	return nil
}

func (o *ownInterface) dismiss(ctx context.Context, mac net.HardwareAddr) error {
	_, err := o.conn.within(ctx, unix.NL80211_CMD_DEL_STATION, netlink.Acknowledge,
		func(e *netlink.AttributeEncoder) {
			e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(o.added.Index))
			e.Bytes(unix.NL80211_ATTR_MAC, mac)
		})
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	return err
}

func (o *ownInterface) ask(ctx context.Context, mac net.HardwareAddr) error {
	// The kernel answers with a number, as for a frame it repeats.
	_, err := o.conn.within(ctx, unix.NL80211_CMD_PROBE_CLIENT, 0, func(e *netlink.AttributeEncoder) {
		e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(o.added.Index))
		e.Bytes(unix.NL80211_ATTR_MAC, mac)
	})
	return err
}

func (o *ownInterface) silent(ctx context.Context) (map[string]time.Duration, error) {
	messages, err := o.conn.within(ctx, unix.NL80211_CMD_GET_STATION, netlink.Dump,
		func(e *netlink.AttributeEncoder) {
			e.Uint32(unix.NL80211_ATTR_IFINDEX, safeconv.Uint32(o.added.Index))
		})
	if err != nil {
		return nil, err
	}
	silent := make(map[string]time.Duration, len(messages))
	for _, message := range messages {
		client, since, decodeErr := decodeSilence(message.Data)
		if decodeErr != nil {
			return nil, decodeErr
		}
		silent[client.String()] = since
	}
	return silent, nil
}

func decodeSilence(data []byte) (net.HardwareAddr, time.Duration, error) {
	decoder, err := netlink.NewAttributeDecoder(data)
	if err != nil {
		return nil, 0, err
	}
	var client net.HardwareAddr
	var since time.Duration
	for decoder.Next() {
		switch decoder.Type() {
		case unix.NL80211_ATTR_MAC:
			client = decoder.Bytes()
		case unix.NL80211_ATTR_STA_INFO:
			decoder.Nested(func(info *netlink.AttributeDecoder) error {
				for info.Next() {
					if info.Type() == unix.NL80211_STA_INFO_INACTIVE_TIME {
						since = time.Duration(info.Uint32()) * time.Millisecond
					}
				}
				return info.Err()
			})
		}
	}
	return client, since, decoder.Err()
}
