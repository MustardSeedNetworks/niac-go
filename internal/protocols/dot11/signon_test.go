// SPDX-License-Identifier: BUSL-1.1

package dot11_test

import (
	"bytes"
	"encoding/binary"
	"net"
	"slices"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
)

func ourBSSID() net.HardwareAddr   { return net.HardwareAddr{0x00, 0x0c, 0xce, 0x88, 0x23, 0xc7} }
func aClient() net.HardwareAddr    { return net.HardwareAddr{0x02, 0, 0, 0, 0, 0x55} }
func toEveryone() net.HardwareAddr { return net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff} }

func testBeacon() dot11.Beacon {
	return dot11.Beacon{SSID: "ward", BSSID: ourBSSID(), Band: dot11.Band24GHz, Channel: 6}
}

// request builds a client's frame octet by octet, as the standard lays it out.
func request(kind dot11.Kind, receiver, client, network net.HardwareAddr, body ...[]byte) []byte {
	frame := binary.LittleEndian.AppendUint16(nil, uint16(kind))
	return slices.Concat(append([][]byte{frame, {0, 0}, receiver, client, network, {0, 0}}, body...)...)
}

// associationBody is a client's capability 0x0431, listen interval 5, SSID and
// the 2.4 GHz rates.
func associationBody() []byte {
	return slices.Concat([]byte{0x31, 0x04, 5, 0, 0, 4}, []byte("ward"),
		[]byte{1, 8, 0x02, 0x04, 0x0b, 0x16, 0x0c, 0x12, 0x18, 0x24, 50, 4, 0x30, 0x48, 0x60, 0x6c})
}

func TestParseRequest(t *testing.T) {
	bssid, client, everyone := ourBSSID(), aClient(), toEveryone()
	ward := []byte("\x00\x04ward")
	reassociation := slices.Concat(associationBody()[:4], bssid, associationBody()[4:])
	for name, test := range map[string]struct {
		frame []byte
		want  *dot11.Request
	}{
		"search for any network": {
			request(dot11.ProbeRequest, everyone, client, everyone, []byte{0, 0}),
			&dot11.Request{Kind: dot11.ProbeRequest},
		},
		"search for this one": {
			request(dot11.ProbeRequest, everyone, client, everyone, ward),
			&dot11.Request{Kind: dot11.ProbeRequest, SSID: "ward"},
		},
		"search without a name": {request(dot11.ProbeRequest, everyone, client, everyone), nil},
		"authentication": {
			request(dot11.Authentication, bssid, client, bssid, []byte{1, 0, 1, 0, 0, 0}),
			&dot11.Request{Kind: dot11.Authentication, Algorithm: 1, Sequence: 1},
		},
		"authentication cut short": {
			request(dot11.Authentication, bssid, client, bssid, []byte{0, 0, 1, 0, 0}), nil,
		},
		"association": {
			request(dot11.AssociationRequest, bssid, client, bssid, associationBody()),
			&dot11.Request{Kind: dot11.AssociationRequest, SSID: "ward", Capability: 0x0431, ListenInterval: 5},
		},
		"reassociation": {
			request(dot11.ReassociationRequest, bssid, client, bssid, reassociation),
			&dot11.Request{Kind: dot11.ReassociationRequest, SSID: "ward", Capability: 0x0431, ListenInterval: 5},
		},
		"element longer than the frame": {
			request(dot11.AssociationRequest, bssid, client, bssid, []byte{1, 0, 5, 0, 0, 200, 'x'}), nil,
		},
		"name too long": {
			request(dot11.ProbeRequest, everyone, client, everyone, []byte{0, 33}, make([]byte, 33)), nil,
		},
		"more rates than the kernel takes": {
			request(dot11.AssociationRequest, bssid, client, bssid,
				associationBody(), []byte{50, 30}, make([]byte, 30)), nil,
		},
		"goodbye": {
			request(dot11.Deauthentication, bssid, client, bssid, []byte{3, 0}),
			&dot11.Request{Kind: dot11.Deauthentication},
		},
		"for another access point": {
			request(dot11.Deauthentication, everyone, client, bssid, []byte{3, 0}), nil,
		},
		"from a group address": {request(dot11.ProbeRequest, everyone, everyone, everyone, ward), nil},
		"from our own address": {request(dot11.ProbeRequest, everyone, bssid, everyone, ward), nil},
		"a beacon":             {request(0x0080, everyone, client, client, make([]byte, 12), ward), nil},
		"no header":            {[]byte{0x40, 0}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := dot11.ParseRequest(test.frame, bssid)
			if ok != (test.want != nil) {
				t.Fatalf("read = %v, %+v", ok, got)
			}
			if !ok {
				return
			}
			if !bytes.Equal(got.Client, client) || got.Kind != test.want.Kind || got.SSID != test.want.SSID ||
				got.Algorithm != test.want.Algorithm || got.Sequence != test.want.Sequence ||
				got.Capability != test.want.Capability || got.ListenInterval != test.want.ListenInterval {
				t.Errorf("got %+v, want %+v", got, *test.want)
			}
			if associating := got.ListenInterval != 0; associating && len(got.Rates) != 12 {
				t.Errorf("rates = % x, want both lists", got.Rates)
			}
		})
	}
}

// The answers are read back by gopacket, which shares no code with them.
func TestAnswers(t *testing.T) {
	bssid, client := ourBSSID(), aClient()
	asked := dot11.Request{Kind: dot11.AssociationRequest, Client: client, Sequence: 1}
	again := asked
	again.Kind = dot11.ReassociationRequest
	probe, err := testBeacon().ProbeResponse(client)
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		frame []byte
		kind  layers.Dot11Type
		body  []byte // how it starts
	}{
		"search": {probe, layers.Dot11TypeMgmtProbeResp, []byte{0, 0, 0, 0, 0, 0, 0, 0, 100, 0, 0x01, 0x04, 0, 4, 'w'}},
		"authentication": {
			testBeacon().AuthenticationResponse(asked, dot11.StatusSuccess),
			layers.Dot11TypeMgmtAuthentication,
			[]byte{0, 0, 2, 0, 0, 0},
		},
		"association": {
			testBeacon().AssociationResponse(asked, 7, dot11.StatusSuccess),
			layers.Dot11TypeMgmtAssociationResp,
			[]byte{0x01, 0x04, 0, 0, 0x07, 0xc0, 1, 8},
		},
		"reassociation": {
			testBeacon().AssociationResponse(again, 7, dot11.StatusSuccess),
			layers.Dot11TypeMgmtReassociationResp,
			[]byte{0x01, 0x04, 0, 0, 0x07, 0xc0},
		},
		"refusal": {
			testBeacon().AssociationResponse(asked, 7, dot11.StatusUnsupportedRate),
			layers.Dot11TypeMgmtAssociationResp,
			[]byte{0x01, 0x04, 18, 0, 0, 0},
		},
		"goodbye": {
			testBeacon().Goodbye(client, dot11.ReasonNotAssociated),
			layers.Dot11TypeMgmtDeauthentication,
			[]byte{7, 0},
		},
	} {
		t.Run(name, func(t *testing.T) {
			// gopacket expects the checksum the radio adds.
			packet := gopacket.NewPacket(
				append(slices.Clone(test.frame), 0, 0, 0, 0),
				layers.LayerTypeDot11,
				gopacket.Default,
			)
			frame, ok := packet.Layer(layers.LayerTypeDot11).(*layers.Dot11)
			if !ok {
				t.Fatalf("not an 802.11 frame: %v", packet.ErrorLayer())
			}
			if frame.Type != test.kind || !bytes.Equal(frame.Address1, client) ||
				!bytes.Equal(frame.Address2, bssid) || !bytes.Equal(frame.Address3, bssid) {
				t.Errorf("header = %v to %s from %s in %s", frame.Type, frame.Address1, frame.Address2, frame.Address3)
			}
			if !bytes.HasPrefix(test.frame[headerOctets:], test.body) {
				t.Errorf("body = % x, want it to start % x", test.frame[headerOctets:], test.body)
			}
		})
	}
	if last := testBeacon().Goodbye(nil, dot11.ReasonLeaving); !bytes.Equal(last[4:10], toEveryone()) {
		t.Errorf("a goodbye to nobody in particular goes to % x", last[4:10])
	}
}

func TestSupports(t *testing.T) {
	five := testBeacon()
	five.Band, five.Channel = dot11.Band5GHz, 36
	for name, test := range map[string]struct {
		beacon dot11.Beacon
		rates  []byte
		want   bool
	}{
		"all, not marked basic":    {testBeacon(), []byte{0x02, 0x04, 0x0b, 0x16}, true},
		"one missing":              {testBeacon(), []byte{0x82, 0x84, 0x8b}, false},
		"none":                     {testBeacon(), nil, false},
		"5 GHz":                    {five, []byte{0x0c, 0x18, 0x30}, true},
		"2.4 GHz only, asks 5 GHz": {five, []byte{0x82, 0x84, 0x8b, 0x96}, false},
		"5 GHz only, asks 2.4 GHz": {testBeacon(), []byte{0x8c, 0x98, 0xb0}, false},
	} {
		if got := test.beacon.Supports(test.rates); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

func FuzzParseRequest(f *testing.F) {
	bssid, client, everyone := ourBSSID(), aClient(), toEveryone()
	for _, kind := range dot11.RequestKinds() {
		f.Add(request(kind, bssid, client, bssid, associationBody()))
		f.Add(request(kind, everyone, client, everyone, []byte{0, 0}))
	}
	f.Fuzz(func(t *testing.T, frame []byte) {
		before := bytes.Clone(frame)
		got, ok := dot11.ParseRequest(frame, bssid)
		if !bytes.Equal(before, frame) {
			t.Fatal("reading changed the frame")
		}
		if !ok {
			return
		}
		if len(got.Client) != 6 || got.Client[0]&1 != 0 || len(got.SSID) > 32 || len(got.Rates) > dot11.MaxRates ||
			!slices.Contains(dot11.RequestKinds(), got.Kind) {
			t.Fatalf("accepted %+v", got)
		}
	})
}
