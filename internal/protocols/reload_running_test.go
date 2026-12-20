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
