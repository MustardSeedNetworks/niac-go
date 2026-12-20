package protocols

import (
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// A reload on a running stack swaps the fabric and the device tables while the
// send worker is finalizing frames against them (#3541). Under -race this test
// fails if the worker reads that state outside the reload lock.
func TestReloadWhileTheSendWorkerRuns(t *testing.T) {
	cfg, topology, _ := forwardingFixture(t)
	stack := newStack(lifecycleCapture{}, cfg, logging.NewDebugConfig(0))
	stack.ConfigureFabric(topology)
	if err := stack.Start(); err != nil {
		t.Fatal(err)
	}
	defer stack.Stop()

	sendWhileReloading(t, stack)
}

// sendWhileReloading sends from one goroutine while the test goroutine
// reloads the configuration, so -race sees both sides.
func sendWhileReloading(t *testing.T, stack *Stack) {
	t.Helper()
	device := stack.AllDevices()[0]
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
				pkt := arpRequestFrame(clientMAC())
				pkt.Device = device
				stack.Send(pkt)
			}
		}
	})

	const reloads = 20
	for range reloads {
		replacement, _, _ := forwardingFixture(t)
		if err := stack.ReloadConfig(replacement); err != nil {
			t.Fatalf("ReloadConfig() = %v", err)
		}
	}
	close(done)
	wg.Wait()
}

// A send that never reaches the queue still records a fabric drop, and that
// path runs without reloadMu because some callers already hold it (#3610).
// Under -race this test fails if it reads the fabric a reload is replacing.
func TestReloadWhileSendsAreRejected(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, stack *Stack)
	}{
		// With no worker draining it, a full queue refuses every later send.
		{name: "queue full", prepare: func(_ *testing.T, stack *Stack) {
			for stack.Send(arpRequestFrame(clientMAC())) {
			}
		}},
		{name: "stack stopped", prepare: func(t *testing.T, stack *Stack) {
			if err := stack.Start(); err != nil {
				t.Fatal(err)
			}
			stack.Stop()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, topology, _ := forwardingFixture(t)
			stack := newStack(lifecycleCapture{}, cfg, logging.NewDebugConfig(0))
			stack.ConfigureFabric(topology)
			tt.prepare(t, stack)

			sendWhileReloading(t, stack)

			if stack.GetStats().RejectedSends == 0 {
				t.Fatal("no send was rejected, so the drop path never ran")
			}
		})
	}
}
