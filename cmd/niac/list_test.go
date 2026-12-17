package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/capture"
)

// TestInterfaceListErrorNamesNpcap guards #3565: `niac list interfaces` on a
// Windows host without Npcap says what to install and where to get it.
func TestInterfaceListErrorNamesNpcap(t *testing.T) {
	missing := fmt.Errorf("%w: couldn't load wpcap.dll", capture.ErrCaptureLibraryMissing)
	got := interfaceListError(missing)
	if !errors.Is(got, capture.ErrCaptureLibraryMissing) {
		t.Errorf("interfaceListError() = %v, want it to keep ErrCaptureLibraryMissing", got)
	}
	for _, want := range []string{"Npcap is not installed", "https://npcap.com/"} {
		if !strings.Contains(got.Error(), want) {
			t.Errorf("interfaceListError() = %q, want it to contain %q", got, want)
		}
	}

	other := errors.New("pcap_findalldevs: socket failed")
	if unchanged := interfaceListError(other); unchanged.Error() != other.Error() {
		t.Errorf("interfaceListError(other) = %v, want it unchanged", unchanged)
	}
}
