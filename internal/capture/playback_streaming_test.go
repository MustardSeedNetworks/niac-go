package capture

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcapgo"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// collectPlayback drains the streaming reader into a slice for assertions that
// predate streaming (they asserted against the old loadPCAP slice). Production
// replay never materializes the file; this is a test-only convenience over
// forEachPacket.
func collectPlayback(pb *PlaybackEngine) ([]PlaybackPacket, error) {
	var pkts []PlaybackPacket
	err := pb.forEachPacket(func(p PlaybackPacket) bool {
		pkts = append(pkts, p)
		return false
	})

	return pkts, err
}

// TestPlaybackEngine_ForEachPacket_StreamsLargeFile drives a 50k-packet capture
// through the streaming reader and asserts every packet is delivered one at a
// time — the memory-bound win over the old whole-file slice load.
func TestPlaybackEngine_ForEachPacket_StreamsLargeFile(t *testing.T) {
	const want = 50000
	path := createTestPCAPFile(t, want)

	pb := &PlaybackEngine{
		config:   &config.CapturePlayback{FileName: path},
		stopChan: make(chan struct{}),
	}

	var (
		read  int
		bytes uint64
	)
	err := pb.forEachPacket(func(p PlaybackPacket) bool {
		read++
		bytes += uint64(len(p.Data))

		return false
	})
	if err != nil {
		t.Fatalf("forEachPacket: %v", err)
	}
	if read != want {
		t.Fatalf("streamed %d packets, want %d", read, want)
	}
	if bytes == 0 {
		t.Fatal("streamed zero bytes")
	}
}

// TestPlaybackEngine_ForEachPacket_EarlyStop verifies the callback can halt the
// stream before EOF — the path the stop signal takes mid-replay.
func TestPlaybackEngine_ForEachPacket_EarlyStop(t *testing.T) {
	path := createTestPCAPFile(t, 10)

	pb := &PlaybackEngine{
		config:   &config.CapturePlayback{FileName: path},
		stopChan: make(chan struct{}),
	}

	var read int
	err := pb.forEachPacket(func(PlaybackPacket) bool {
		read++

		return read == 3 // stop after the third packet
	})
	if err != nil {
		t.Fatalf("forEachPacket: %v", err)
	}
	if read != 3 {
		t.Fatalf("stopped after %d packets, want 3", read)
	}
}

// TestPlaybackEngine_ForEachPacket_TruncatedTrailer confirms R4: a capture whose
// final packet record is truncated replays the valid prefix and stops cleanly
// (log-and-break) rather than erroring or panicking.
func TestPlaybackEngine_ForEachPacket_TruncatedTrailer(t *testing.T) {
	const valid = 5
	path := createTestPCAPFile(t, valid)

	// Append a partial per-packet record header so the reader hits an
	// unexpected EOF after the valid packets.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte{0x01, 0x02, 0x03, 0x04, 0x05}); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	pb := &PlaybackEngine{
		config:   &config.CapturePlayback{FileName: path},
		stopChan: make(chan struct{}),
	}

	packets, err := collectPlayback(pb)
	if err != nil {
		t.Fatalf("collectPlayback on truncated file: %v", err)
	}
	if len(packets) != valid {
		t.Fatalf("replayed %d packets from truncated capture, want %d (valid prefix)", len(packets), valid)
	}
	if got := pb.Progress().DamagedAfter; got == nil || *got != valid {
		t.Errorf("damaged after = %v, want %d", got, valid)
	}
}

// Nothing but the record's header is left of the last packet.
func TestReadPacketsReportsAFileCutOffAfterARecordHeader(t *testing.T) {
	data, err := os.ReadFile(createTestPCAPFile(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	const fileHeader, recordHeader = 24, 16
	err = ReadPackets(bytes.NewReader(data[:fileHeader+recordHeader]),
		func([]byte, gopacket.CaptureInfo, layers.LinkType) { t.Error("got a packet") })
	if damaged, ok := errors.AsType[*DamagedError](err); !ok || damaged.Packets != 0 {
		t.Errorf("err = %v, want damaged after 0", err)
	}
}

// Packets that are not sent must not keep a stopped playback reading.
func TestPlaybackStopsAmongPacketsItSkips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "raw.pcap")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := pcapgo.NewWriter(file)
	if err = writer.WriteFileHeader(1600, layers.LinkTypeRaw); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err = writer.WritePacket(gopacket.CaptureInfo{CaptureLength: 20, Length: 20}, make([]byte, 20)); err != nil {
			t.Fatal(err)
		}
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	pb := NewPlaybackEngine(&recordingSender{}, &config.CapturePlayback{FileName: path}, 0)
	close(pb.stopChan)
	if _, err = collectPlayback(pb); err != nil {
		t.Fatal(err)
	}
	if got := pb.Progress().PacketsNotEthernet; got != 0 {
		t.Errorf("read %d packets after the stop", got)
	}
}

// The first packet has no time, so the next one's cannot be counted from it.
func TestPlaybackDoesNotWaitForAPacketWithoutATime(t *testing.T) {
	sender := &recordingSender{}
	pb := NewPlaybackEngine(sender, &config.CapturePlayback{FileName: "testdata/mixed.pcapng"}, 0)
	time.AfterFunc(5*time.Second, pb.Stop)
	if err := pb.Start(); err != nil {
		t.Fatal(err)
	}
	if err := pb.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := sender.Count(); got != 2 {
		t.Errorf("sent %d frames, want both Ethernet ones", got)
	}
	if got := pb.Progress().PacketsNotEthernet; got != 1 {
		t.Errorf("%d packets not Ethernet, want the raw IP one", got)
	}
}

// A clock set wrong during the capture makes a packet jump by years.
func TestPlaybackAcrossClockJumps(t *testing.T) {
	const tenYears = 10 * 365 * 24 * time.Hour
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "jumps.pcap")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := pcapgo.NewWriter(file)
	if err = writer.WriteFileHeader(1600, layers.LinkTypeEthernet); err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, 60)
	for _, at := range []time.Time{start, start.Add(-tenYears), start.Add(tenYears)} {
		info := gopacket.CaptureInfo{Timestamp: at, CaptureLength: len(frame), Length: len(frame)}
		if err = writer.WritePacket(info, frame); err != nil {
			t.Fatal(err)
		}
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}

	pb := NewPlaybackEngine(&recordingSender{}, &config.CapturePlayback{FileName: path}, 0)
	if err = pb.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for pb.Progress().NextPacketIn == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := pb.Progress(); got.PacketsSent != 2 || (tenYears-got.NextPacketIn).Abs() > time.Minute {
		t.Errorf("progress = %+v, want 2 sent and ten years to wait", got)
	}
	stopping := time.Now()
	pb.Stop()
	if took := time.Since(stopping); took > time.Second {
		t.Errorf("stopping during the wait took %v", took)
	}
	if got := pb.Progress().NextPacketIn; got != 0 {
		t.Errorf("a stopped playback waits %v", got)
	}
}
