package protocols

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

func versionedBridge(name, mac, version string, priority uint16, trunks ...config.TrunkPort) config.Device {
	device := stpBridge(name, mac, 0, trunks...)
	device.STPConfig.Version = version
	device.STPConfig.BridgePriority = &priority
	return device
}

// The expected frames are written out from the layouts in 802.1D-2004 9.3 and
// 802.1Q 14.4.
func TestBPDUOfEachVersion(t *testing.T) {
	const (
		header  = "0180c2000000 020000000002"
		tree    = "0000020000000001 00000004"
		self    = "1000020000000002"
		portID  = "8001"
		timers  = "0100 1400 0200 0f00"
		noName  = "0000000000000000000000000000000000000000000000000000000000000000"
		digest  = "ac36177f50283cd4b83821d8ab26de62"
		mstRoot = "0000020000000001"
	)
	tests := []struct {
		version        string
		topologyChange bool
		want           string
	}{
		{"stp", false, header + "0026 424203 0000 00 00 00" + tree + self + portID + timers +
			"000000000000000000000000"},
		{
			"rstp",
			false,
			header + "0027 424203 0000 02 02 3c" + tree + self + portID + timers + "00 0000000000000000000000",
		},
		{
			"rstp",
			true,
			header + "0027 424203 0000 02 02 3d" + tree + self + portID + timers + "00 0000000000000000000000",
		},
		// Inside the region the cost to the root is internal and the message
		// age stays 0, so the bridge counts down one hop instead.
		{"mstp", false, header + "0069 424203 0000 03 02 3c" + "0000020000000001 00000000" + mstRoot + portID +
			"0000 1400 0200 0f00" + "00 0040 00" + noName + "0000" + digest + "00000004" + self + "13"},
	}
	for _, test := range tests {
		t.Run(test.version, func(t *testing.T) {
			cfg := &config.Config{Devices: []config.Device{
				versionedBridge("root", "02:00:00:00:00:01", test.version, 0),
				versionedBridge("leaf", "02:00:00:00:00:02", test.version, 4096, trunkTo("Gi0/1", "root", "Gi0/1")),
			}}
			stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
			frame, err := stack.stpHandler.bpduFrame(&cfg.Devices[1], test.topologyChange)
			if err != nil {
				t.Fatal(err)
			}
			want, err := hex.DecodeString(strings.ReplaceAll(test.want, " ", ""))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(frame, want) {
				t.Errorf("frame\n got %x\nwant %x", frame, want)
			}
		})
	}
}

// A classic bridge signals a topology change with a TCN; the others have none
// and set the flag in their own BPDU.
func TestTopologyChangeOfARapidBridge(t *testing.T) {
	const typeOffset = ethernetHeaderSize + stpLLCLength + 3
	for version, want := range map[string][]byte{
		"stp": {BPDUTypeTCN, 0}, "rstp": {BPDUTypeRST, 0x3d}, "mstp": {BPDUTypeRST, 0x3d},
	} {
		cfg := &config.Config{Devices: []config.Device{versionedBridge("a", "02:00:00:00:00:01", version, 0)}}
		stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
		if err := stack.stpHandler.SendTopologyChange(&cfg.Devices[0]); err != nil {
			t.Fatal(err)
		}
		if got := (<-stack.sendQueue).Buffer[typeOffset : typeOffset+2]; !bytes.Equal(got, want) {
			t.Errorf("%s: type and flags %x, want %x", version, got, want)
		}
	}
}

// Two bridges of a region reach the root outside it directly. They agree on
// one regional root, so the other one's way out is the region.
func TestMSTRegionSettlesOnOneRegionalRoot(t *testing.T) {
	devices := []config.Device{
		versionedBridge("root", "02:00:00:00:00:01", "rstp", 0),
		versionedBridge(
			"west",
			"02:00:00:00:00:02",
			"mstp",
			4096,
			trunkTo("up", "root", "1"),
			trunkTo("in", "middle", "1"),
		),
		versionedBridge("middle", "02:00:00:00:00:03", "mstp", 8192),
		versionedBridge(
			"east",
			"02:00:00:00:00:04",
			"mstp",
			4096,
			trunkTo("up", "root", "2"),
			trunkTo("in", "middle", "2"),
		),
		versionedBridge("below", "02:00:00:00:00:05", "rstp", 8192, trunkTo("up", "east", "3")),
	}
	positions := electSpanningTree(devices)
	west := stpBridgeID(&devices[1])
	want := map[string]stpPosition{
		"west":   {cost: 4, age: 1, rootInterface: "up", regionalRoot: west},
		"middle": {cost: 4, age: 1, rootInterface: "1", regionalRoot: west, internalCost: 4, internalHops: 1},
		"east":   {cost: 4, age: 1, rootInterface: "in", regionalRoot: west, internalCost: 8, internalHops: 2},
		"below":  {cost: 8, age: 2, rootInterface: "up", regionalRoot: stpBridgeID(&devices[4])},
	}
	for i := range devices[1:] {
		device := &devices[i+1]
		got := positions[device]
		if got.root != stpBridgeID(&devices[0]) {
			t.Errorf("%s: root %016x", device.Name, got.root)
		}
		got.root, got.upstream, got.upstreamCost, got.timers = 0, 0, 0, stpTimers{}
		if got != want[device.Name] {
			t.Errorf("%s = %+v, want %+v", device.Name, got, want[device.Name])
		}
	}
}

func TestDot1dStpVersionMatchesTheBPDUs(t *testing.T) {
	for version, want := range map[string]int{"stp": 0, "rstp": 2, "mstp": 2} {
		cfg := &config.Config{Devices: []config.Device{versionedBridge("a", "02:00:00:00:00:01", version, 0)}}
		stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
		agent := stack.snmpAgents[&cfg.Devices[0]].baseAgent
		for oid, value := range map[string]int{"1.3.6.1.2.1.17.2.16.0": want, "1.3.6.1.2.1.17.2.2.0": 0} {
			got, err := agent.HandleGet(oid)
			if err != nil || got.Value != value {
				t.Errorf("%s: %s = %v (%v), want %d", version, oid, got, err, value)
			}
		}
	}
}

// The root's times apply to the whole tree: in the BPDUs, in how often they are
// sent and in dot1dStp, whose dot1dStpBridge objects keep the bridge's own.
func TestBridgeUsesTheTimesOfItsRoot(t *testing.T) {
	for _, version := range []string{"stp", "rstp", "mstp"} {
		t.Run(version, func(t *testing.T) {
			cfg := &config.Config{Devices: []config.Device{
				versionedBridge("root", "02:00:00:00:00:01", version, 0),
				versionedBridge("leaf", "02:00:00:00:00:02", version, 4096, trunkTo("Gi0/1", "root", "Gi0/1")),
			}}
			root, leaf := &cfg.Devices[0], &cfg.Devices[1]
			root.STPConfig.MaxAge, root.STPConfig.HelloTime, root.STPConfig.ForwardDelay = 10, 1, 6
			stack := NewStack(nil, cfg, logging.NewDebugConfig(0))

			frame, err := stack.stpHandler.bpduFrame(leaf, false)
			if err != nil {
				t.Fatal(err)
			}
			const maxAgeOffset = ethernetHeaderSize + stpLLCLength + 29
			if got := frame[maxAgeOffset : maxAgeOffset+6]; !bytes.Equal(got, []byte{10, 0, 1, 0, 6, 0}) {
				t.Errorf("max age, hello and forward delay in the BPDU: %x", got)
			}

			start := time.Now()
			due := stack.stpHandler.sendDueBPDUs(start, nil)
			if next := due[leaf].Sub(start); next != time.Second {
				t.Errorf("the next BPDU is due after %v, want the root's 1s", next)
			}

			agent := stack.snmpAgents[leaf].baseAgent
			for column, want := range map[string]int{"8": 1000, "9": 100, "11": 600, "12": 2000, "13": 200, "14": 1500} {
				got, getErr := agent.HandleGet("1.3.6.1.2.1.17.2." + column + ".0")
				if getErr != nil || got.Value != want {
					t.Errorf("dot1dStp.%s = %v (%v), want %d", column, got, getErr, want)
				}
			}
		})
	}
}

func TestDistanceStaysWithinItsField(t *testing.T) {
	const bridges = 300
	for version, want := range map[string]stpPosition{
		"stp": {age: stpMaxSeconds}, "mstp": {internalHops: mstMaxHops},
	} {
		devices := make([]config.Device, bridges)
		for i := range devices {
			mac := fmt.Sprintf("02:00:00:00:%02x:%02x", i/256, i%256)
			devices[i] = versionedBridge(strconv.Itoa(i), mac, version, 0)
			if i > 0 {
				devices[i].TrunkPorts = []config.TrunkPort{trunkTo("up", strconv.Itoa(i-1), "down")}
			}
		}
		last := electSpanningTree(devices)[&devices[bridges-1]]
		if last.age != want.age || last.internalHops != want.internalHops {
			t.Errorf("%s: message age %d and %d hops, want %d and %d",
				version, last.age, last.internalHops, want.age, want.internalHops)
		}
	}
}
