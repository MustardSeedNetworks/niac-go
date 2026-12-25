package wpa

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"testing"
)

func unhex(t *testing.T, text string) []byte {
	t.Helper()
	data, err := hex.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The published results of IEEE 802.11 (annex J) and RFC 3394 (4.1).
func TestPublishedResults(t *testing.T) {
	master, err := NewMaster("password", "IEEE")
	if err != nil {
		t.Fatal(err)
	}
	if want := unhex(
		t,
		"f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e",
	); !bytes.Equal(
		master[:],
		want,
	) {
		t.Errorf("master key %x", master)
	}
	got := expand(bytes.Repeat([]byte{0x0b}, 20), "prefix", []byte("Hi There"), 24)
	if want := unhex(t, "bcd4c650b30b9684951829e0d75f9d54b862175ed9f00606"); !bytes.Equal(got, want) {
		t.Errorf("expanded %x", got)
	}
	got = wrapKeys(Key(unhex(t, "000102030405060708090a0b0c0d0e0f")), unhex(t, "00112233445566778899aabbccddeeff"))
	if want := unhex(t, "1fa68b0a8112b447aef34bd8fb5a7b829d3e862371d2cfe5"); !bytes.Equal(got, want) {
		t.Errorf("wrapped %x", got)
	}
}

func answer(h *Handshake, info uint16, confirm Key, nonce, data []byte) []byte {
	other := &Handshake{replay: h.replay, confirm: confirm}
	copy(other.nonce[:], nonce)
	return other.message(info, data)
}

func TestHandshake(t *testing.T) {
	element, nonce := []byte{48, 2, 1, 0}, bytes.Repeat([]byte{7}, nonceOctets)
	begin := func(passphrase string) (*Handshake, Key) {
		right, _ := NewMaster(passphrase, "ward")
		h := Begin(
			right,
			net.HardwareAddr{2, 0, 0, 0, 0, 1},
			net.HardwareAddr{2, 0, 0, 0, 0, 2},
			element,
			element,
			NewKey(),
		)
		theirs, _ := NewMaster("made-up words", "ward")
		client := *h
		client.master = theirs
		confirm, _, _ := client.sessionKeys(nonce)
		h.Next()
		return h, confirm
	}
	const second, fourth = infoSHA1AES | infoPairwise | infoMIC, infoSHA1AES | infoPairwise | infoMIC | infoSecure

	h, confirm := begin("made-up words")
	if done, err := h.Receive(answer(h, fourth, confirm, nonce, nil)); done || !errors.Is(err, ErrIgnored) {
		t.Errorf("the last message first: %v %v", done, err)
	}
	if done, err := h.Receive(answer(h, second, confirm, nonce, element)); done || err != nil {
		t.Fatalf("second message: %v %v", done, err)
	}
	stale := answer(h, fourth, confirm, nil, nil)
	h.Next()
	if _, err := h.Receive(stale); !errors.Is(err, ErrIgnored) {
		t.Errorf("an old number: %v", err)
	}
	last := answer(h, fourth, confirm, nil, nil)
	if done, err := h.Receive(last); !done || err != nil {
		t.Errorf("last message: %v %v", done, err)
	}
	if done, err := h.Receive(last); done || err == nil {
		t.Error("the last message counts twice")
	}

	h, confirm = begin("other words")
	if _, err := h.Receive(answer(h, second, confirm, nonce, element)); !errors.Is(err, ErrPassphrase) {
		t.Errorf("wrong passphrase: %v", err)
	}
	h, confirm = begin("made-up words")
	if _, err := h.Receive(answer(h, second, confirm, nonce, []byte{48, 1, 1})); !errors.Is(err, ErrChanged) {
		t.Errorf("another security element: %v", err)
	}
}

func FuzzReceive(f *testing.F) {
	h := &Handshake{}
	f.Add(h.message(infoSHA1AES|infoPairwise|infoMIC, []byte{1, 2, 3}))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, frame []byte) {
		received := &Handshake{}
		if len(frame) > atReplay+8 {
			received.replay = binary.BigEndian.Uint64(frame[atReplay:])
		}
		if done, _ := received.Receive(frame); done {
			t.Error("done with the first message")
		}
	})
}
