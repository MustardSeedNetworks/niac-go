package api

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

func TestBasicMetricsIncludesTheLimitCounters(t *testing.T) {
	t.Parallel()

	var output strings.Builder
	writeBasicMetrics(
		&output,
		&protocols.Statistics{UDPProxyOverloadDrops: 3, UnlistedClientFrames: 4, AirOutsideRefused: 5},
		0,
	)

	for _, want := range []string{
		"niac_udp_proxy_overload_drops_total 3\n", "niac_unlisted_client_frames_total 4\n",
		"niac_wifi_client_outside_refused_total 5\n",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("metrics missing %q:\n%s", want, output.String())
		}
	}
}

func TestBasicMetricsIncludesUnlistedNeighborFrames(t *testing.T) {
	var output strings.Builder
	writeBasicMetrics(&output, &protocols.Statistics{UnlistedNeighborFrames: 3}, 0)
	if !strings.Contains(output.String(), "niac_unlisted_neighbor_frames_total 3\n") {
		t.Errorf("the metric is missing:\n%s", output.String())
	}
}
