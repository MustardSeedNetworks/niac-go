//go:build windows

package capture

import (
	"fmt"

	"github.com/gopacket/gopacket/pcap"
)

// platformLoadCaptureLibrary loads Npcap's wpcap.dll. pcap reports a missing
// DLL only as text, so every load failure is read as Npcap being absent: the
// other DLLs it loads ship with Windows.
func platformLoadCaptureLibrary() error {
	if err := pcap.LoadWinPCAP(); err != nil {
		return fmt.Errorf("%w: %w", ErrCaptureLibraryMissing, err)
	}
	return nil
}
