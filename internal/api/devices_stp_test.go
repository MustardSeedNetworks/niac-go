package api

import (
	"strings"
	"testing"
)

func TestSavedSTPKeepsPriorityZeroAndRefusesWhatLoadingWould(t *testing.T) {
	for _, test := range []struct {
		stp      string
		priority uint16
		refused  string
	}{
		{stp: "{enabled: true}", priority: 32768},
		{stp: "{enabled: true, bridge_priority: 0}", priority: 0},
		{stp: "{enabled: true, bridge_priority: 5000}", refused: "bridge_priority: 5000 is not one of"},
		{stp: "{enabled: true, max_age: 300}", refused: "max_age: 300 is above the maximum of 40"},
		{stp: "{enabled: true, version: pvst}", refused: `version: "pvst" is not one of`},
	} {
		t.Run(test.stp, func(t *testing.T) {
			document := "name: sw\ntype: switch\nmac: 02:00:00:00:00:01\nstp: " + test.stp + "\n"
			device, err := parseDeviceFromYAML(document, "sw", authoredBase{dir: "."})
			if test.refused != "" {
				if err == nil || !strings.Contains(err.Error(), test.refused) {
					t.Errorf("error %v, want %q", err, test.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := buildSTPResponse(device); got == nil || got.Priority != test.priority {
				t.Errorf("response %+v, want priority %d", got, test.priority)
			}
		})
	}
}
