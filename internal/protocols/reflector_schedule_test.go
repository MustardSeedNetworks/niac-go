package protocols

import (
	"net"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

func TestReplyQueueReleasesInDeadlineOrderAndNeverEarly(t *testing.T) {
	base := time.Unix(1_000, 0)
	queue := newReplyQueue()

	var released []string

	release := func(name string) func() {
		return func() { released = append(released, name) }
	}

	if !queue.add(base.Add(30*time.Millisecond), release("c")) {
		t.Fatal("first add must start the drain goroutine")
	}

	if queue.add(base.Add(10*time.Millisecond), release("a")) {
		t.Fatal("second add must not start another drain goroutine")
	}

	queue.add(base.Add(10*time.Millisecond), release("b"))

	steps := []struct {
		now      time.Duration
		wantWait time.Duration
		wantSend string
	}{
		{now: 0, wantWait: 10 * time.Millisecond},
		{now: 10*time.Millisecond - time.Nanosecond, wantWait: time.Nanosecond},
		{now: 10 * time.Millisecond, wantSend: "a"},
		{now: 10 * time.Millisecond, wantSend: "b"},
		{now: 10 * time.Millisecond, wantWait: 20 * time.Millisecond},
		{now: 45 * time.Millisecond, wantSend: "c"},
	}

	for _, step := range steps {
		send, wait, pending := queue.next(base.Add(step.now))
		if !pending {
			t.Fatalf("at %v: queue reported empty", step.now)
		}

		if step.wantSend == "" {
			if send != nil || wait != step.wantWait {
				t.Fatalf("at %v: released early or wrong wait %v, want wait %v", step.now, wait, step.wantWait)
			}

			continue
		}

		if send == nil {
			t.Fatalf("at %v: nothing released, want %q", step.now, step.wantSend)
		}

		send()
	}

	if want := []string{"a", "b", "c"}; !slices.Equal(released, want) {
		t.Fatalf("released %v, want %v", released, want)
	}

	if _, _, pending := queue.next(base.Add(time.Hour)); pending {
		t.Fatal("drained queue still reports pending replies")
	}

	if !queue.add(base, release("d")) {
		t.Fatal("add after the queue drained must start a new drain goroutine")
	}
}

func reflectorDelayFixture(t *testing.T, latencyMs int) (*UDPHandler, *Stack, *config.Device, []byte) {
	t.Helper()

	stack := newTestStackInternal(t)
	handler := NewUDPHandler(stack)
	t.Cleanup(handler.Stop)

	return handler, stack, &config.Device{
		Name:            "reflector",
		MACAddress:      net.HardwareAddr{0xBB, 0xBB, 0xBB, 0x00, 0x00, 0x02},
		IPAddresses:     []net.IP{net.ParseIP("10.20.200.100")},
		ReflectorConfig: &config.ReflectorConfig{LatencyMs: latencyMs},
	}, reflectorProbePayload(reflectorSigProbe)
}

func TestTryReflectDelaysTheReplyByAtLeastLatency(t *testing.T) {
	const latency = 20 * time.Millisecond

	handler, stack, device, payload := reflectorDelayFixture(t, int(latency.Milliseconds()))
	testerMAC := net.HardwareAddr{0xAA, 0xAA, 0xAA, 0x00, 0x00, 0x01}

	pkt, ip, udp := buildReflectorProbe(
		t, testerMAC, device.MACAddress, net.ParseIP("10.20.200.250"), device.IPAddresses[0], 0, 0, payload,
	)

	start := time.Now()

	if !handler.tryReflect(pkt, ip, udp, []*config.Device{device}) {
		t.Fatal("tryReflect returned false for a valid probe")
	}

	select {
	case <-stack.sendQueue:
	case <-time.After(10 * time.Second):
		t.Fatal("the delayed reply never reached the send queue")
	}

	if elapsed := time.Since(start); elapsed < latency {
		t.Errorf("reply queued after %v, want at least the authored %v", elapsed, latency)
	}
}

func TestStopDropsPendingReflectorReplies(t *testing.T) {
	handler, stack, device, payload := reflectorDelayFixture(t, int(time.Hour.Milliseconds()))
	testerMAC := net.HardwareAddr{0xAA, 0xAA, 0xAA, 0x00, 0x00, 0x01}

	pkt, ip, udp := buildReflectorProbe(
		t, testerMAC, device.MACAddress, net.ParseIP("10.20.200.250"), device.IPAddresses[0], 0, 0, payload,
	)

	if !handler.tryReflect(pkt, ip, udp, []*config.Device{device}) {
		t.Fatal("tryReflect returned false for a valid probe")
	}

	handler.Stop() // waits for the drain goroutine, so a hang here is a leak

	handler.deferSend(0, func() { t.Error("a reply was released after Stop") })

	select {
	case <-stack.sendQueue:
		t.Fatal("a reply was sent after Stop")
	default:
	}
}

// A device that a reload takes away does not answer afterwards.
func TestReloadDropsDelayedAnswers(t *testing.T) {
	stack := NewStack(nil, &config.Config{}, logging.NewDebugConfig(0))
	t.Cleanup(stack.udpHandler.Stop)
	sent := make(chan string, 2)
	stack.udpHandler.deferSend(time.Second, func() { sent <- "old" })
	if err := stack.ReloadConfig(&config.Config{}); err != nil {
		t.Fatal(err)
	}
	stack.udpHandler.deferSend(1100*time.Millisecond, func() { sent <- "new" })
	if got := <-sent; got != "new" {
		t.Errorf("the %s scenario's answer left after the reload", got)
	}
}
