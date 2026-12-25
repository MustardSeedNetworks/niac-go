package eap_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/eap"
)

func TestParseFrame(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		in   []byte
		want eap.Frame
		ok   bool
	}{
		"start with padding":  {[]byte{1, 1, 0, 0, 0, 0, 0}, eap.Frame{Version: 1, Type: eap.FrameStart, Body: []byte{}}, true},
		"later version":       {[]byte{9, 2, 0, 0}, eap.Frame{Version: 9, Type: eap.FrameLogoff, Body: []byte{}}, true},
		"body, then padding":  {[]byte{2, 0, 0, 2, 7, 8, 0}, eap.Frame{Version: 2, Body: []byte{7, 8}}, true},
		"empty":               {nil, eap.Frame{}, false},
		"short header":        {[]byte{1, 1, 0}, eap.Frame{}, false},
		"body cut short":      {[]byte{1, 0, 0, 5, 1, 2, 3, 4}, eap.Frame{}, false},
		"longest length sent": {[]byte{1, 0, 0xff, 0xff, 1}, eap.Frame{}, false},
	} {
		got, err := eap.ParseFrame(test.in)
		if (err == nil) != test.ok || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestParsePacket(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		in   []byte
		want eap.Packet
		ok   bool
	}{
		"identity, then padding": {
			[]byte{2, 5, 0, 7, 1, 'a', 'b', 0, 0},
			eap.Packet{Code: eap.CodeResponse, ID: 5, Method: eap.MethodIdentity, Data: []byte("ab")},
			true,
		},
		"request without data": {
			[]byte{1, 5, 0, 5, 1}, eap.Packet{Code: eap.CodeRequest, ID: 5, Method: eap.MethodIdentity, Data: []byte{}}, true,
		},
		"success":             {[]byte{3, 5, 0, 4}, eap.Packet{Code: eap.CodeSuccess, ID: 5}, true},
		"short header":        {[]byte{1, 5, 0}, eap.Packet{}, false},
		"length zero":         {[]byte{2, 5, 0, 0, 1}, eap.Packet{}, false},
		"no method":           {[]byte{2, 5, 0, 4}, eap.Packet{}, false},
		"success with method": {[]byte{3, 5, 0, 5, 1}, eap.Packet{}, false},
		"cut short":           {[]byte{2, 5, 0, 9, 1, 'a'}, eap.Packet{}, false},
		"unknown code":        {[]byte{5, 5, 0, 5, 1}, eap.Packet{}, false},
	} {
		got, err := eap.ParsePacket(test.in)
		if (err == nil) != test.ok || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestMarshalRefusesWhatItsLengthCannotHold(t *testing.T) {
	t.Parallel()
	if _, err := (eap.Frame{Body: make([]byte, 65536)}).Marshal(); err == nil {
		t.Error("EAPOL body of 65536 octets was accepted")
	}
	if _, err := (eap.Packet{Code: eap.CodeRequest, Data: make([]byte, 65531)}).Marshal(); err == nil {
		t.Error("EAP packet of 65536 octets was accepted")
	}
}

// FuzzParse holds every accepted frame to a second reader and to a round trip.
func FuzzParse(f *testing.F) {
	for _, seed := range [][]byte{
		{},
		{1, 1, 0, 0},
		{1, 0, 0, 7, 2, 5, 0, 7, 1, 'a', 'b', 0, 0},
		{2, 0, 0, 4, 3, 5, 0, 4},
		{2, 0, 0, 6, 1, 6, 0, 6, 25, 0x20},
		{2, 0, 0, 5, 2, 6, 0, 0, 25},
		{2, 0, 0xff, 0xff, 1},
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		frame, err := eap.ParseFrame(data)
		if err != nil {
			return
		}
		checkFrame(t, data, frame)
		if packet, packetErr := eap.ParsePacket(frame.Body); packetErr == nil {
			checkPacket(t, frame.Body, packet)
		}
	})
}

func checkFrame(t *testing.T, data []byte, frame eap.Frame) {
	t.Helper()
	var other layers.EAPOL
	if err := other.DecodeFromBytes(data, gopacket.NilDecodeFeedback); err != nil {
		t.Fatalf("gopacket refuses the frame: %v", err)
	}
	if other.Version != frame.Version || uint8(other.Type) != uint8(frame.Type) ||
		!bytes.Equal(other.Payload, frame.Body) {
		t.Fatalf("gopacket reads %+v, not %+v", other, frame)
	}
	if out, err := frame.Marshal(); err != nil || !bytes.Equal(out, data[:len(out)]) {
		t.Fatalf("frame written as %x, %v", out, err)
	}
}

func checkPacket(t *testing.T, data []byte, packet eap.Packet) {
	t.Helper()
	var other layers.EAP
	if err := other.DecodeFromBytes(data, gopacket.NilDecodeFeedback); err != nil {
		t.Fatalf("gopacket refuses the packet: %v", err)
	}
	if uint8(other.Code) != uint8(packet.Code) || other.Id != packet.ID ||
		uint8(other.Type) != uint8(packet.Method) || !bytes.Equal(other.TypeData, packet.Data) {
		t.Fatalf("gopacket reads %+v, not %+v", other, packet)
	}
	if out, err := packet.Marshal(); err != nil || !bytes.Equal(out, data[:len(out)]) {
		t.Fatalf("packet written as %x, %v", out, err)
	}
}
