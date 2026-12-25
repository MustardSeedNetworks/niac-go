package api

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

func TestBasicMetricsIncludesTheLimitCounters(t *testing.T) {
	t.Parallel()

	var output strings.Builder
	writeBasicMetrics(&output, &protocols.Statistics{UDPProxyOverloadDrops: 3, UnlistedClientFrames: 4}, 0)

	for _, want := range []string{
		"niac_udp_proxy_overload_drops_total 3\n", "niac_unlisted_client_frames_total 4\n",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("metrics missing %q:\n%s", want, output.String())
		}
	}
}
