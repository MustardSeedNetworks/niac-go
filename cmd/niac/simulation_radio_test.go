// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

func TestParseRadios(t *testing.T) {
	for value, want := range map[string]cliclient.RadioBinding{
		"ap-1/Dot11Radio0=wlan1":         {Device: "ap-1", Interface: "Dot11Radio0", HostInterface: "wlan1"},
		"site/ap-1/Dot11Radio0=wlan1":    {Device: "site/ap-1", Interface: "Dot11Radio0", HostInterface: "wlan1"},
		"a=b/Dot11Radio0=wlx00c0cab0a1b": {Device: "a=b", Interface: "Dot11Radio0", HostInterface: "wlx00c0cab0a1b"},
	} {
		got, err := parseRadios([]string{value})
		if err != nil || !slices.Equal(got, []cliclient.RadioBinding{want}) {
			t.Errorf("parseRadios(%q) = %+v, %v, want %+v", value, got, err, want)
		}
	}
	for _, value := range []string{"", "ap-1", "ap-1=wlan1", "ap-1/=wlan1", "/Dot11Radio0=wlan1", "ap-1/Dot11Radio0="} {
		if got, err := parseRadios([]string{value}); err == nil {
			t.Errorf("parseRadios(%q) = %+v, want an error", value, got)
		}
	}
}
