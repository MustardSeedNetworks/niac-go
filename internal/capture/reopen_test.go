package capture

import (
	"bytes"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcap"
)

var errDescriptorGone = errors.New("read: device not configured")

// A handle whose reads start failing -- what a macOS BPF descriptor does once
// the link it was opened on drops and returns -- is replaced by a fresh one on
// the same interface, with the filter the old one carried, and capture goes on.
func TestReadPacketReopensAHandleWhoseReadsFail(t *testing.T) {
	engine, dead := newFakeEngine(0)
	dead.readErr = errDescriptorGone
	if err := engine.SetFilter("not ether src 02:00:00:00:00:01"); err != nil {
		t.Fatalf("SetFilter: %v", err)
	}
	frame := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 1, 2, 3, 4, 5, 6, 0x08, 0x06}
	fresh := &fakeHandle{linkType: layers.LinkTypeEthernet, reads: []readResult{{data: frame}}}
	var opened []string
	engine.open = func(name string) (packetHandle, error) {
		opened = append(opened, name)
		return fresh, nil
	}

	if _, err := engine.ReadPacket(make([]byte, 64)); !errors.Is(err, errDescriptorGone) {
		t.Fatalf("first read error = %v, want the handle's %v", err, errDescriptorGone)
	}
	if len(opened) != 1 || opened[0] != "fake0" {
		t.Fatalf("reopened %v, want exactly fake0 once", opened)
	}
	if dead.closeCount() != 1 {
		t.Errorf("the dead handle was closed %d times, want 1", dead.closeCount())
	}
	if got := fresh.installedFilters(); len(got) != 1 || got[0] != engine.Filter() {
		t.Errorf("the fresh handle got filters %q, want the engine's %q", got, engine.Filter())
	}

	data, err := engine.ReadPacket(make([]byte, 64))
	if err != nil || !bytes.Equal(data, frame) {
		t.Fatalf("read after reopen = %x, %v; want the frame from the fresh handle", data, err)
	}
	if err = engine.SendPacket(frame); err != nil {
		t.Fatalf("send after reopen: %v", err)
	}
	if len(fresh.writtenFrames()) != 1 || len(dead.writtenFrames()) != 0 {
		t.Errorf("send went to the wrong handle: fresh %d frames, dead %d",
			len(fresh.writtenFrames()), len(dead.writtenFrames()))
	}
}

// Reopening is spaced out, so a descriptor that keeps failing costs one open
// attempt per interval rather than one per read.
func TestReadPacketSpacesReopenAttempts(t *testing.T) {
	engine, dead := newFakeEngine(0)
	dead.readErr = errDescriptorGone
	attempts := 0
	engine.open = func(string) (packetHandle, error) {
		attempts++
		return nil, errDescriptorGone
	}

	for range 3 {
		if _, err := engine.ReadPacket(make([]byte, 64)); err == nil {
			t.Fatal("a failing read returned no error")
		}
	}
	if attempts != 1 {
		t.Errorf("%d reopen attempts within one interval, want 1", attempts)
	}
}

// A closed engine is never reopened: teardown closes it under a reader that
// is still finishing its last read.
func TestReadPacketDoesNotReopenAClosedEngine(t *testing.T) {
	engine, dead := newFakeEngine(0)
	dead.readErr = errDescriptorGone
	engine.open = func(string) (packetHandle, error) {
		t.Fatal("reopened a closed engine")
		return nil, errDescriptorGone
	}
	engine.Close()

	if _, err := engine.ReadPacket(make([]byte, 64)); err == nil {
		t.Fatal("a failing read returned no error")
	}
}

// A link that drops and comes back gets a fresh handle once it is up again,
// even though no read ever failed: a macOS BPF descriptor opened before the
// drop can go on timing out after the link returns (the 2026-12-09 en10
// session froze at 29 frames received after a 12 s link drop, and only a
// daemon restart brought it back). So does an interface re-created under the
// same name with a new index.
func TestReadPacketReopensWhenTheLinkComesBack(t *testing.T) {
	up := &net.Interface{Index: 22, Name: "fake0", Flags: net.FlagUp | net.FlagRunning}
	down := &net.Interface{Index: 22, Name: "fake0", Flags: net.FlagUp}
	recreated := &net.Interface{Index: 31, Name: "fake0", Flags: net.FlagUp | net.FlagRunning}
	cases := []struct {
		name  string
		steps []*net.Interface
		want  int
	}{
		{"steady link", []*net.Interface{up, up, up}, 0},
		{"link drops and returns", []*net.Interface{up, down, down, up}, 1},
		{"interface re-created", []*net.Interface{up, recreated}, 1},
		{"link still down", []*net.Interface{up, down, down}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, idle := newFakeEngine(0)
			idle.readErr = pcap.NextErrorTimeoutExpired
			reopened := 0
			engine.open = func(string) (packetHandle, error) {
				reopened++
				return &fakeHandle{linkType: layers.LinkTypeEthernet, readErr: pcap.NextErrorTimeoutExpired}, nil
			}
			for _, state := range tc.steps {
				engine.lookupInterface = func(string) (*net.Interface, error) { return state, nil }
				engine.lastLinkCheck = time.Time{}
				engine.lastReopen = time.Time{}
				if _, err := engine.ReadPacket(make([]byte, 64)); err != nil {
					t.Fatalf("an idle read returned %v", err)
				}
			}
			if reopened != tc.want {
				t.Errorf("reopened %d times, want %d", reopened, tc.want)
			}
		})
	}
}
