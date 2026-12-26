package protocols_test

import (
	"encoding/hex"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// Two frames that an Extreme switch sent, one after the other. They are the
// recordings in tests/check_edp.c of lldpd, used under its licence:
//
// Copyright (c) 2015 Vincent Bernat <bernat@luffy.cx>
//
// Permission to use, copy, modify, and/or distribute this software for any
// purpose with or without fee is hereby granted, provided that the above
// copyright notice and this permission notice appear in all copies.
//
// THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
// WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
// MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
// ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
// WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
// ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
// OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
const (
	recordedEDPPort = "" +
		"00e02b00000000049605446f0144aaaa0300e02b00bb0100013c05df030f000000049605446f99020024000000000000" +
		"00000000000007060400ffff0000000000000000000000000000990101046e653035303173772e585858585858000000" +
		"0000000000000000000000037b000000000080790decffffffff80a78b24000000000017087ee5e20000eeeeeeee0000" +
		"000281b219f00000000280a56720eeeeeeee80ea8cac00000001000000020000000000e02b0000000000000000000000" +
		"00000000000000000000000000000000000000000000000000000000000000000000000000020000000000e02b000000" +
		"00000000000000000000000000000000000000000000000000000000000000000000000000000000000080a4862ceeee" +
		"eeeeeeeeeeeeeeeeeeeeeeeeeeee00000000eeeeeeee00e02b000000000800000000eeeeeeeeeeeeeeeeeeeeeeee9900" +
		"0004"
	recordedEDPVLANs = "" +
		"00e02b00000000049605446f0148aaaa0300e02b00bb0100014073040310000000049605446f99050064800000010000" +
		"00000000000044656661756c740043616e6e6f742073617665206272696467652064656661756c7420746f206e762028" +
		"2564290a00004e6f2062726964676520666f72207375706572427269646765496e737420256400000000990500640000" +
		"000000000000000000004d6163566c616e446973636f7665720000000000000000000000000000000000000000000000" +
		"000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000009905" +
		"006480000032000000000a32003f41646d696e4232000000000000000000000000000000000000000000000000000000" +
		"000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" +
		"000099000004"
)

func TestEDPReadsWhatASwitchSends(t *testing.T) {
	stack := protocols.NewStack(nil, &config.Config{Devices: []config.Device{{
		Name: "local", EDPConfig: &config.EDPConfig{Enabled: true},
	}}}, logging.NewDebugConfig(0))
	receive := func(recorded string) protocols.NeighborRecord {
		t.Helper()
		frame, err := hex.DecodeString(recorded)
		if err != nil {
			t.Fatal(err)
		}
		protocols.NewEDPHandler(stack).HandlePacket(&protocols.Packet{Buffer: frame, Length: len(frame)})
		neighbors := stack.GetNeighbors()
		if len(neighbors) != 1 {
			t.Fatalf("the neighbors are %+v, want one", neighbors)
		}
		return neighbors[0]
	}

	port := receive(recordedEDPPort)
	if port.RemoteDevice != "ne0501sw.XXXXXX" || port.RemoteChassisID != "00:04:96:05:44:6f" ||
		port.RemotePort != "1:1" || port.Description != "7.6.4.0" || port.ManagementAddress != "" {
		t.Errorf("the frame with the port gives %+v", port)
	}
	for _, recorded := range []string{recordedEDPVLANs, recordedEDPPort} {
		if got := receive(recorded); got.ManagementAddress != "10.50.0.63" || got.RemotePort != "1:1" ||
			got.RemoteDevice != port.RemoteDevice || got.Description != port.Description {
			t.Errorf("both frames together give %+v", got)
		}
	}
}
