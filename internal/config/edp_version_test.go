package config_test

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func TestEDPVersionNeedsANumberItCanCarry(t *testing.T) {
	load := func(enabled, version string) error {
		_, err := config.LoadYAMLBytes([]byte(`devices:
  - name: edge
    mac: "02:00:00:00:00:01"
    edp: {enabled: ` + enabled + `, version_string: "` + version + `"}
`))
		return err
	}
	for _, version := range []string{"", "8", "ExtremeXOS 30.7.1.4"} {
		if err := load("true", version); err != nil {
			t.Errorf("%q: %v", version, err)
		}
	}
	for _, version := range []string{"latest", "X460-G2", "30.700"} {
		if err := load("true", version); !errors.Is(err, config.ErrEDPVersion) {
			t.Errorf("%q: %v, want %v", version, err, config.ErrEDPVersion)
		}
		if err := load("false", version); err != nil {
			t.Errorf("%q on a device without EDP: %v", version, err)
		}
	}
}
