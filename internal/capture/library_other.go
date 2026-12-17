//go:build !windows

package capture

// platformLoadCaptureLibrary has nothing to load: libpcap is linked in.
func platformLoadCaptureLibrary() error { return nil }
