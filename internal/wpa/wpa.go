// SPDX-License-Identifier: BUSL-1.1

// Package wpa is the access point's side of joining a WPA2 network with a
// passphrase: the keys and the 4-way handshake (IEEE 802.11-2020, 12.7).
//
// The standard builds all of it on HMAC-SHA-1. Nothing else in NIAC may use
// that, so nothing outside the simulated Wi-Fi imports this package.
package wpa

import (
	"bytes"
	"crypto/aes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"net"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	keyOctets    = 16 // of the confirmation, encryption, traffic and group keys
	masterOctets = 32
	nonceOctets  = 32
	macOctets    = 6
	rounds       = 4096
	wrapBlock    = 8
	// The confirmation, the wrapping and the traffic key.
	sessionKeyCount = 3
	wrapRounds      = 6
	groupKeyIndex   = 1
)

// Offsets in an EAPOL frame that carries a key.
const (
	atLength    = 2
	atInfo      = 5
	atKeyLength = 7
	atReplay    = 9
	atNonce     = 17
	atMIC       = 81
	atDataSize  = 97
	atData      = 99
	eapolHeader = 4
)

const (
	eapolVersion  = 2
	eapolKey      = 3
	rsnDescriptor = 2

	infoSHA1AES   = 0x0002
	infoPairwise  = 0x0008
	infoInstall   = 0x0040
	infoAck       = 0x0080
	infoMIC       = 0x0100
	infoSecure    = 0x0200
	infoEncrypted = 0x1000
	infoChecked   = 0x03cf // what tells the client's two messages apart
)

var (
	// ErrPassphrase means the check value is wrong, which is what a wrong
	// passphrase looks like.
	ErrPassphrase = errors.New("the check value is wrong, probably the passphrase is")
	// ErrIgnored means a frame that does not belong to this handshake.
	ErrIgnored = errors.New("not the expected message")
	// ErrChanged means the client confirms another security than it asked for.
	ErrChanged = errors.New("the client's security settings changed on the way")
)

// Master is the key that a network's name and passphrase give.
type Master [masterOctets]byte

// Key is one session or group key.
type Key [keyOctets]byte

// NewMaster turns a passphrase into the key of the network called ssid.
func NewMaster(passphrase, ssid string) (Master, error) {
	key, err := pbkdf2.Key(sha1.New, passphrase, []byte(ssid), rounds, masterOctets)
	if err != nil {
		return Master{}, err
	}
	return Master(key), nil
}

// NewKey makes a random key.
func NewKey() Key {
	var key Key
	_, _ = rand.Read(key[:]) // never fails
	return key
}

// Handshake is one client's, from the access point's side.
type Handshake struct {
	master                 Master
	accessPoint, client    net.HardwareAddr
	offered, asked         []byte // both security elements
	group                  Key
	nonce                  [nonceOctets]byte
	replay                 uint64
	confirm, wrap, traffic Key
	proved, done           bool
}

// Begin prepares the handshake with a client. offered is the security element
// of the beacon, asked the one in the client's request to join.
func Begin(master Master, accessPoint, client net.HardwareAddr, offered, asked []byte, group Key) *Handshake {
	h := &Handshake{
		master: master, accessPoint: accessPoint, client: client,
		offered: offered, asked: slices.Clone(asked), group: group,
	}
	_, _ = rand.Read(h.nonce[:]) // never fails
	return h
}

// Next is the message the access point has to send now, or again.
func (h *Handshake) Next() []byte {
	h.replay++
	if !h.proved {
		return h.message(infoSHA1AES|infoPairwise|infoAck, nil)
	}
	data := slices.Clone(h.offered)
	const groupElement, groupElementFixed = 0xdd, 6
	data = append(data, groupElement, groupElementFixed+keyOctets)
	data = append(data, []byte{0x00, 0x0f, 0xac, 1, groupKeyIndex, 0}...)
	data = append(data, h.group[:]...)
	if len(data)%wrapBlock != 0 {
		data = append(data, groupElement)
		for len(data)%wrapBlock != 0 {
			data = append(data, 0)
		}
	}
	return h.message(
		infoSHA1AES|infoPairwise|infoAck|infoInstall|infoMIC|infoSecure|infoEncrypted, wrapKeys(h.wrap, data),
	)
}

// Receive takes a client's message. It returns true with the last one: the
// client has the keys, and [Handshake.Traffic] may be used.
func (h *Handshake) Receive(frame []byte) (bool, error) {
	if len(frame) < atData || frame[1] != eapolKey || frame[eapolHeader] != rsnDescriptor {
		return false, ErrIgnored
	}
	size := int(binary.BigEndian.Uint16(frame[atDataSize:]))
	if total := eapolHeader + int(
		binary.BigEndian.Uint16(frame[atLength:]),
	); total != atData+size ||
		len(frame) < total {
		return false, ErrIgnored
	}
	frame = slices.Clone(frame[:atData+size])
	info := binary.BigEndian.Uint16(frame[atInfo:]) & infoChecked
	expected := uint16(infoSHA1AES | infoPairwise | infoMIC)
	if h.proved {
		expected |= infoSecure
	}
	if h.done || info != expected || binary.BigEndian.Uint64(frame[atReplay:]) != h.replay {
		return false, ErrIgnored
	}
	confirm, wrap, traffic := h.confirm, h.wrap, h.traffic
	if !h.proved {
		confirm, wrap, traffic = h.sessionKeys(frame[atNonce : atNonce+nonceOctets])
	}
	claimed := slices.Clone(frame[atMIC : atMIC+keyOctets])
	clear(frame[atMIC : atMIC+keyOctets])
	if !hmac.Equal(claimed, check(confirm, frame)) {
		return false, ErrPassphrase
	}
	if h.proved {
		h.done = true
		return true, nil
	}
	if !bytes.Equal(frame[atData:], h.asked) {
		return false, ErrChanged
	}
	h.confirm, h.wrap, h.traffic, h.proved = confirm, wrap, traffic, true
	return false, nil
}

// Traffic is the key for what the client sends and gets.
func (h *Handshake) Traffic() Key { return h.traffic }

func (h *Handshake) message(info uint16, data []byte) []byte {
	frame := make([]byte, atData, atData+len(data))
	frame[0], frame[1], frame[eapolHeader] = eapolVersion, eapolKey, rsnDescriptor
	binary.BigEndian.PutUint16(frame[atLength:], safeconv.Uint16(atData-eapolHeader+len(data)))
	binary.BigEndian.PutUint16(frame[atInfo:], info)
	binary.BigEndian.PutUint16(frame[atKeyLength:], keyOctets)
	binary.BigEndian.PutUint64(frame[atReplay:], h.replay)
	copy(frame[atNonce:], h.nonce[:])
	binary.BigEndian.PutUint16(frame[atDataSize:], safeconv.Uint16(len(data)))
	frame = append(frame, data...)
	if info&infoMIC != 0 {
		copy(frame[atMIC:], check(h.confirm, frame))
	}
	return frame
}

func (h *Handshake) sessionKeys(clientNonce []byte) (Key, Key, Key) {
	ordered := func(a, b []byte) []byte {
		if bytes.Compare(a, b) > 0 {
			a, b = b, a
		}
		return slices.Concat(a, b)
	}
	keys := expand(h.master[:], "Pairwise key expansion",
		slices.Concat(ordered(h.accessPoint, h.client), ordered(h.nonce[:], clientNonce)), sessionKeyCount*keyOctets)
	return Key(keys[:keyOctets]), Key(keys[keyOctets : 2*keyOctets]), Key(keys[2*keyOctets:])
}

// expand is the PRF of 12.7.1.2.
func expand(key []byte, label string, data []byte, octets int) []byte {
	var out []byte
	for counter := byte(0); len(out) < octets; counter++ {
		mac := hmac.New(sha1.New, key)
		mac.Write([]byte(label))
		mac.Write([]byte{0})
		mac.Write(data)
		mac.Write([]byte{counter})
		out = mac.Sum(out)
	}
	return out[:octets]
}

func check(key Key, frame []byte) []byte {
	mac := hmac.New(sha1.New, key[:])
	mac.Write(frame)
	return mac.Sum(nil)[:keyOctets]
}

// wrapKeys is the AES key wrap of RFC 3394. data is a multiple of 8 octets.
func wrapKeys(key Key, data []byte) []byte {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		panic(err) // the key's length is right
	}
	out := append(bytes.Repeat([]byte{0xa6}, wrapBlock), data...)
	var buffer [aes.BlockSize]byte
	step := uint64(0)
	for range wrapRounds {
		for at := wrapBlock; at < len(out); at += wrapBlock {
			step++
			copy(buffer[:], out[:wrapBlock])
			copy(buffer[wrapBlock:], out[at:at+wrapBlock])
			block.Encrypt(buffer[:], buffer[:])
			binary.BigEndian.PutUint64(out, binary.BigEndian.Uint64(buffer[:])^step)
			copy(out[at:], buffer[wrapBlock:])
		}
	}
	return out
}
