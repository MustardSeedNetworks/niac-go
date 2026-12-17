package capture

import (
	"errors"
	"strings"
	"testing"
)

func TestCaptureLibraryMissing(t *testing.T) {
	missing := func() error {
		return errors.Join(ErrCaptureLibraryMissing, errors.New("couldn't load wpcap.dll"))
	}
	if _, err := findAllDevsWith(missing); !errors.Is(err, ErrCaptureLibraryMissing) {
		t.Errorf("findAllDevsWith() error = %v, want ErrCaptureLibraryMissing", err)
	}
	if !strings.Contains(CaptureLibraryHint, "https://npcap.com/") {
		t.Errorf("CaptureLibraryHint = %q, want it to name where to get Npcap", CaptureLibraryHint)
	}
}
