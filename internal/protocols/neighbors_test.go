package protocols

import (
	"encoding/binary"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

func neighborMAC() net.HardwareAddr { return net.HardwareAddr{0x02, 0, 0, 0, 0, 0x51} }

// neighborStack is a stack whose one switch speaks all four protocols.
func neighborStack(t *testing.T) *Stack {
	t.Helper()
	return NewStack(nil, &config.Config{Devices: []config.Device{{
		Name: "sw1", Type: "switch", MACAddress: net.HardwareAddr{0x02, 0, 0, 0, 0, 1},
		LLDPConfig: &config.LLDPConfig{Enabled: true}, CDPConfig: &config.CDPConfig{Enabled: true},
		EDPConfig: &config.EDPConfig{Enabled: true}, FDPConfig: &config.FDPConfig{Enabled: true},
	}}}, logging.NewDebugConfig(0))
}

func lldpTLV(kind int, value ...byte) []byte {
	return append(binary.BigEndian.AppendUint16(nil, safeconv.Uint16(kind<<9|len(value))), value...)
}

// lldpAdvert is what the neighbor that calls itself id sends.
func lldpAdvert(id string, ttl uint16) *Packet {
	frame := slices.Concat(
		[]byte{0x01, 0x80, 0xc2, 0, 0, 0x0e}, neighborMAC(), []byte{0x88, 0xcc},
		lldpTLV(LLDPTLVTypeChassisID, append([]byte{7}, id...)...),
		lldpTLV(LLDPTLVTypePortID, append([]byte{7}, "p1"...)...),
		lldpTLV(LLDPTLVTypeTTL, binary.BigEndian.AppendUint16(nil, ttl)...),
		lldpTLV(0),
	)
	return &Packet{Buffer: frame, Length: len(frame)}
}

// snapAdvert is a CDP or FDP frame: both have a holdtime and 16-bit TLVs.
func snapAdvert(to, header string, holdtime byte, fields map[uint16]string) *Packet {
	body := append([]byte(header), 2, holdtime, 0, 0)
	for _, kind := range []uint16{1, 3, 5, 6} {
		if value, ok := fields[kind]; ok {
			body = binary.BigEndian.AppendUint16(body, kind)
			body = binary.BigEndian.AppendUint16(body, safeconv.Uint16(len(value)+4))
			body = append(body, value...)
		}
	}
	address, _ := net.ParseMAC(to)
	frame := binary.BigEndian.AppendUint16(slices.Concat(address, neighborMAC()), safeconv.Uint16(len(body)))
	frame = append(frame, body...)
	return &Packet{Buffer: frame, Length: len(frame)}
}

func TestANeighborListHasALimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack := neighborStack(t)
		send := func(id string, ttl uint16) { stack.lldpHandler.HandlePacket(lldpAdvert(id, ttl)) }
		lists := func(id string) bool {
			return slices.ContainsFunc(
				stack.GetNeighbors(),
				func(n NeighborRecord) bool { return n.RemoteChassisID == id },
			)
		}
		const further = 50
		send("known", 120)
		for n := range maxNeighborsPerDevice - 1 + further {
			send(fmt.Sprintf("n%d", n), 60)
		}
		if got := len(stack.GetNeighbors()); got != maxNeighborsPerDevice {
			t.Fatalf("%d neighbors are listed, want %d", got, maxNeighborsPerDevice)
		}
		if got := stack.GetStats().UnlistedNeighborFrames; got != further {
			t.Errorf("%d frames were counted, want %d", got, further)
		}

		time.Sleep(50 * time.Second)
		send("known", 120)
		if got := stack.GetStats().UnlistedNeighborFrames; got != further {
			t.Error("a known neighbor was turned away")
		}

		// The others have expired, and nothing has cleared them yet.
		time.Sleep(11 * time.Second)
		send("late", 120)
		if !lists("late") || !lists("known") || len(stack.GetNeighbors()) != 2 {
			t.Errorf("after the others expired, %d neighbors are listed", len(stack.GetNeighbors()))
		}
	})
}

func TestAFullNeighborListIsSaidOnceUntilThereIsRoom(t *testing.T) {
	table := newNeighborTable()
	add := func(n int, ttl time.Duration) bool {
		return table.upsert(NeighborRecord{
			Protocol: ProtocolEDP, LocalDevice: "sw1", RemoteChassisID: fmt.Sprintf("n%d", n), TTL: ttl,
		})
	}
	for n := range maxNeighborsPerDevice {
		add(n, time.Hour)
	}
	if table.full["sw1"] {
		t.Error("it is said before anyone was turned away")
	}
	if add(maxNeighborsPerDevice, time.Hour) || !table.full["sw1"] {
		t.Error("the neighbor beyond the limit was not turned away")
	}
	if other := (NeighborRecord{Protocol: ProtocolCDP, LocalDevice: "sw2", RemoteChassisID: "a", TTL: time.Hour}); !table.upsert(
		other,
	) {
		t.Error("another device's list is full too")
	}
	add(0, 0)
	if !add(maxNeighborsPerDevice, time.Hour) || table.full["sw1"] {
		t.Error("there is room again and the list does not know")
	}
}

func TestANeighborThatLeavesIsRemovedAtOnce(t *testing.T) {
	stack := neighborStack(t)
	names := map[uint16]string{1: "leaver", 3: "p1"}
	for protocol, send := range map[string]func(ttl byte){
		ProtocolLLDP: func(ttl byte) { stack.lldpHandler.HandlePacket(lldpAdvert("leaver", uint16(ttl))) },
		ProtocolCDP: func(ttl byte) {
			stack.cdpHandler.HandlePacket(snapAdvert(CDPMulticastMAC, "\xaa\xaa\x03\x00\x00\x0c\x20\x00", ttl, names))
		},
		ProtocolFDP: func(ttl byte) {
			stack.fdpHandler.HandlePacket(snapAdvert(FDPMulticastMAC, "\xaa\xaa\x03\x00\xe0\x52\x20\x00", ttl, names))
		},
	} {
		t.Run(protocol, func(t *testing.T) {
			send(120)
			if got := stack.GetNeighbors(); len(got) != 1 || got[0].Protocol != protocol ||
				got[0].TTL != 2*time.Minute {
				t.Fatalf("the neighbors are %+v", got)
			}
			send(0)
			if got := stack.GetNeighbors(); len(got) != 0 {
				t.Errorf("it is still listed: %+v", got)
			}
		})
	}
}

func TestWhatANeighborSaysIsBounded(t *testing.T) {
	stack := neighborStack(t)
	long := strings.Repeat("n", 350)
	texts := map[uint16]string{1: long, 3: long, 5: long, 6: long}
	stack.cdpHandler.HandlePacket(snapAdvert(CDPMulticastMAC, "\xaa\xaa\x03\x00\x00\x0c\x20\x00", 120, texts))
	stack.fdpHandler.HandlePacket(snapAdvert(FDPMulticastMAC, "\xaa\xaa\x03\x00\xe0\x52\x20\x00", 120, texts))
	stack.recordNeighbor(buildEDPNeighborRecord("sw1", edpParsedData{deviceID: "id", display: long, info: long},
		map[string]string{"MAC": long, "PORT": long, "IP": long, "TYPE": long}))

	listed := stack.GetNeighbors()
	if len(listed) != 3 {
		t.Fatalf("%d neighbors are listed, want one per protocol", len(listed))
	}
	for _, n := range listed {
		for _, text := range append([]string{
			n.RemoteDevice, n.RemotePort, n.RemoteChassisID, n.Description, n.ManagementAddress,
		}, n.Capabilities...) {
			if len(text) > maxNeighborText {
				t.Errorf("%s keeps a text of %d octets", n.Protocol, len(text))
			}
		}
	}
	if cut := boundedNeighborText(
		strings.Repeat("n", maxNeighborText-1) + "ñ",
	); cut != strings.Repeat(
		"n",
		maxNeighborText-1,
	) {
		t.Errorf("a letter was cut in two: %q", cut)
	}
}
