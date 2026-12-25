package support_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

func bundleText(t *testing.T, options support.BundleOptions) string {
	t.Helper()
	var archive bytes.Buffer
	if err := support.WriteBundle(options, &archive); err != nil {
		t.Fatal(err)
	}
	unzipped, err := gzip.NewReader(&archive)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for reader := tar.NewReader(unzipped); ; {
		if _, err = reader.Next(); errors.Is(err, io.EOF) {
			return text.String()
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.Copy(&text, reader); err != nil {
			t.Fatal(err)
		}
	}
}

// Earlier releases logged the whole address of a failed delivery, and the
// webhook may have been replaced since.
func TestBundleHidesWebhooksInOldLogLines(t *testing.T) {
	log := `time=T level=ERROR msg="Alert webhook request failed" error="Post \"https://hooks.example.com/services/plantedold\": dial tcp: timeout"
time=T level=ERROR msg="Invalid alert webhook URL" error="parse \"https://ops:plantedpass@hooks.example.com:x y/planted\": invalid port"
{"msg":"Alert webhook error","error":"Post \"http://old.example.com?key=plantedquery\": EOF"}
time=T level=INFO msg="unrelated" url=https://docs.example.com/page
time=T level=WARN msg="retry" target=/services/plantedcurrent?x=1
`
	path := filepath.Join(t.TempDir(), "niac.log")
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, options := range map[string]support.BundleOptions{
		"the daemon's log": {Log: []byte(log)},
		"a log file":       {LogFile: openLog(t, path)},
	} {
		t.Run(name, func(t *testing.T) {
			options.WebhookURL = "https://hooks.example.com/services/plantedcurrent?x=1"
			text := bundleText(t, options)
			if strings.Contains(text, "planted") {
				t.Errorf("the bundle carries a webhook credential:\n%s", text)
			}
			for _, kept := range []string{"hooks.example.com", "old.example.com", "https://docs.example.com/page"} {
				if !strings.Contains(text, kept) {
					t.Errorf("the bundle lost %s:\n%s", kept, text)
				}
			}
		})
	}
}

// A segmented scenario keeps its devices under the segment, not at the top.
func TestBundleHidesCredentialsInSegments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "segmented.yaml")
	scenario := `segments:
  - tag: 10
    devices:
      - name: sw1
        type: switch
        mac: "02:00:00:00:00:01"
        ips: ["10.0.0.1"]
        snmp_agent: {community: plantedcommunity}
`
	if err := os.WriteFile(path, []byte(scenario), 0o600); err != nil {
		t.Fatal(err)
	}
	text := bundleText(t, support.BundleOptions{Configs: []string{path}, Log: []byte("saw plantedcommunity\n")})
	if strings.Contains(text, "planted") || !strings.Contains(text, "sw1") {
		t.Errorf("bundle:\n%s", text)
	}
}
