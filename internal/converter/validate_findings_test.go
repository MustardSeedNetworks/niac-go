package converter_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// Each rule says what is wrong with the setting, under a text code, and names no Go
// type or rule.
func TestInvalidErrorSaysWhatEachRuleFound(t *testing.T) {
	const name = "devices[0]."
	for _, test := range []struct {
		field, reason, code string
		change              func(*converter.Config, *converter.Device)
	}{
		{
			"mac", `"zz" is not a valid MAC address`, "value_not_mac",
			func(_ *converter.Config, d *converter.Device) { d.MAC = "zz" },
		},
		{
			"ips[0]", `"desk" is not a valid IP address`, "not_ip",
			func(_ *converter.Config, d *converter.Device) { d.IPs = []string{"desk"} },
		},
		{
			"vlan", "5000 is above the maximum of 4094", "value_above",
			func(_ *converter.Config, d *converter.Device) { d.VLAN = 5000 },
		},
		{
			"stp.max_age", "5 is below the minimum of 6", "value_below",
			func(_ *converter.Config, d *converter.Device) { d.Stp = &converter.StpConfig{MaxAge: 5} },
		},
		{
			"stp.version", `"pvst" is not one of [stp rstp mstp]`, "value_not_listed",
			func(_ *converter.Config, d *converter.Device) { d.Stp = &converter.StpConfig{Version: "pvst"} },
		},
		{
			"interfaces[0].address", `"10.0.0.1" is not a valid network prefix; a valid one is 192.0.2.0/24`, "value_not_prefix",
			func(_ *converter.Config, d *converter.Device) {
				d.Interfaces = []converter.Interface{{Name: "g0", Address: "10.0.0.1"}}
			},
		},
		{
			"../behavior_timelines[0].name", "at most 100 characters, got 101", "too_many_characters",
			func(c *converter.Config, _ *converter.Device) {
				c.BehaviorTimelines = []converter.BehaviorTimeline{{
					Name: strings.Repeat("ñ", 101), Phases: []converter.BehaviorPhase{{Name: "one"}},
				}}
			},
		},
		{
			"../capture_playbacks", "at most 1 entries, got 2", "too_many_entries",
			func(c *converter.Config, _ *converter.Device) {
				c.CapturePlaybacks = []converter.CapturePlayback{{FileName: "a.pcap"}, {FileName: "b.pcap"}}
			},
		},
	} {
		device := converter.Device{Name: "desk-1", Type: "router", MAC: "02:00:00:00:d1:01"}
		cfg := &converter.Config{}
		test.change(cfg, &device)
		cfg.Devices = []converter.Device{device}
		field, isTop := strings.CutPrefix(test.field, "../")
		if !isTop {
			field = name + field
		}
		err := converter.ValidateConfig(cfg)
		invalid, ok := errors.AsType[*converter.InvalidError](err)
		if !ok || !errors.Is(err, converter.ErrConfigInvalid) {
			t.Errorf("%s: error = %v, want an InvalidError", field, err)
			continue
		}
		if !slices.ContainsFunc(invalid.Findings, func(finding apierr.Detail) bool {
			return finding.Field == field && finding.Reason == test.reason && finding.Text.Code == test.code
		}) {
			t.Errorf("%s: findings = %+v, want %q as %s", field, invalid.Findings, test.reason, test.code)
		}
		if !strings.Contains(err.Error(), "\n  - "+field+": "+test.reason) {
			t.Errorf("%s: error text = %q", field, err)
		}
	}
}
