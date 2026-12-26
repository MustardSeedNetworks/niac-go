package api

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func TestSTPRequestKeepsZeroAndRefusesWhatADocumentWould(t *testing.T) {
	tests := []struct {
		stp      string
		priority uint16
		refused  string
	}{
		{stp: `{"enabled":true}`, priority: 32768},
		{stp: `{"enabled":true,"bridgePriority":0}`, priority: 0},
		{stp: `{"enabled":true,"bridgePriority":5000}`, refused: "bridge_priority: 5000 is not one of"},
		{stp: `{"enabled":true,"maxAge":300}`, refused: "max_age: 300 fails rule lte=40"},
		{stp: `{"enabled":true,"version":"pvst"}`, refused: `version: "pvst" is not one of`},
	}
	for _, test := range tests {
		t.Run(test.stp, func(t *testing.T) {
			created, updated := deviceWithSTP(t, test.stp)
			for _, result := range []stpResult{created, updated} {
				if test.refused != "" {
					wantRefusal(t, result.err, test.refused)
					continue
				}
				if result.err != nil {
					t.Fatal(result.err)
				}
				if got := buildSTPResponse(result.device); got == nil || got.Priority != test.priority {
					t.Errorf("response %+v, want priority %d", got, test.priority)
				}
			}
		})
	}
}

func wantRefusal(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v, want %q", err, want)
	}
}

type stpResult struct {
	device *config.Device
	err    error
}

// deviceWithSTP creates a device with the block and updates one to it.
func deviceWithSTP(t *testing.T, stp string) (stpResult, stpResult) {
	t.Helper()
	body := []byte(`{"hostname":"sw","type":"switch","stp":` + stp + `}`)
	var create DeviceCreateRequest
	var update DeviceUpdateRequest
	if err := errors.Join(json.Unmarshal(body, &create), json.Unmarshal(body, &update)); err != nil {
		t.Fatal(err)
	}
	var created, updated stpResult
	created.device, created.err = createDeviceFromRequest(create, authoredBase{dir: "."})
	updated.device = &config.Device{Name: "sw", Type: "switch"}
	updated.err = applyPartialDeviceUpdate(updated.device, update, authoredBase{dir: "."})
	return created, updated
}
