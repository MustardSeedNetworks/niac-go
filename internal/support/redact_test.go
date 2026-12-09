package support_test

import (
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// A field the operator never set must stay unset: writing a placeholder into
// it would make the bundle claim a credential exists where none does.
func TestRedactLeavesUnsetFieldsAlone(t *testing.T) {
	cfg := &config.Config{Devices: []config.Device{{
		Name:       "sw1",
		SNMPConfig: config.SNMPConfig{SysName: "sw1"},
	}}}

	support.Redact(cfg)

	if got := cfg.Devices[0].SNMPConfig.Community; got != "" {
		t.Errorf("unset community became %q", got)
	}
	if got := cfg.Devices[0].SNMPConfig.SysName; got != "sw1" {
		t.Errorf("sysName is %q, want sw1", got)
	}
}
