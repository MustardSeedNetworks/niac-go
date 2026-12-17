package capture

import (
	"errors"
	"fmt"

	"github.com/gopacket/gopacket/pcap"
)

// ErrCaptureLibraryMissing means the host has no packet capture library for
// pcap to load: on Windows, Npcap is not installed. It is the likeliest first
// run condition there, since the installer cannot install Npcap for the
// operator, and it is the operator's to fix, not a daemon fault.
var ErrCaptureLibraryMissing = errors.New("the packet capture library Npcap is not installed (wpcap.dll did not load)")

// CaptureLibraryHint is the remedy for [ErrCaptureLibraryMissing]. pcap tries
// the load again on every call, so nothing needs restarting once Npcap is in.
const CaptureLibraryHint = "Install Npcap from https://npcap.com/, then try again."

// findAllDevs lists the capture devices, first loading the capture library
// so that a missing one is reported as [ErrCaptureLibraryMissing] rather than
// as pcap's bare loader error.
func findAllDevs() ([]pcap.Interface, error) {
	return findAllDevsWith(platformLoadCaptureLibrary)
}

// findAllDevsWith takes the loader as a parameter so a test can stand in for
// a host without Npcap.
func findAllDevsWith(loadCaptureLibrary func() error) ([]pcap.Interface, error) {
	if err := loadCaptureLibrary(); err != nil {
		return nil, err
	}
	devices, err := pcap.FindAllDevs()
	if err != nil {
		return nil, fmt.Errorf("error finding devices: %w", err)
	}
	return devices, nil
}
