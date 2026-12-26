// SPDX-License-Identifier: BUSL-1.1

package capture

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"
)

// classicCapture is a pcap file with one frame, stamped 1000.5 seconds.
func classicCapture(order binary.AppendByteOrder, magic, half uint32, link layers.LinkType) []byte {
	file := order.AppendUint32(nil, magic)
	file = order.AppendUint16(file, 2)
	file = order.AppendUint16(file, 4)
	file = append(file, make([]byte, 8)...)
	for _, field := range []uint32{65535, uint32(link), 1000, half, 4, 9} {
		file = order.AppendUint32(file, field)
	}
	return append(file, 1, 2, 3, 4)
}

func checkClassicCapture(t *testing.T, file []byte, link layers.LinkType) {
	t.Helper()
	reader, err := newPacketReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	data, info, err := reader.ReadPacketData()
	if err != nil {
		t.Fatal(err)
	}
	if reader.LinkType() != link || !bytes.Equal(data, []byte{1, 2, 3, 4}) ||
		info.Length != 9 || !info.Timestamp.Equal(time.Unix(1000, 500_000_000)) {
		t.Errorf("link %d, data %v, info %+v", reader.LinkType(), data, info)
	}
}

// Reading must not depend on the machine or tool that wrote the capture.
func TestNewPacketReaderReadsEveryClassicKind(t *testing.T) {
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		for magic, half := range map[uint32]uint32{0xa1b2c3d4: 500_000, 0xa1b23c4d: 500_000_000} {
			for _, link := range []layers.LinkType{
				layers.LinkTypeEthernet, layers.LinkTypeIEEE802_11, layers.LinkTypeIEEE80211Radio,
				layers.LinkTypeLinuxSLL, layers.LinkTypeRaw,
			} {
				t.Run(fmt.Sprintf("%v %x link %d", order, magic, link), func(t *testing.T) {
					checkClassicCapture(t, classicCapture(order, magic, half, link), link)
				})
			}
		}
	}
}

func TestNewPacketReaderRefusesOtherFiles(t *testing.T) {
	for _, content := range []string{"", "text that is no capture at all", "\x0a\x0d\x0d\x0a"} {
		_, err := newPacketReader(strings.NewReader(content))
		if err == nil || !strings.Contains(err.Error(), "not a readable pcap or pcapng file") {
			t.Errorf("%q: %v, want it to say that this is no capture", content, err)
		}
	}
}
