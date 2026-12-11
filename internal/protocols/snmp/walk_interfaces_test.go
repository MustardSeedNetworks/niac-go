package snmp

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
)

const (
	vendorOnlyWalk = ".1.3.6.1.4.1.25461.2.1.2.3.1.0 = INTEGER: 7\n"
	ifTableWalk    = ".1.3.6.1.2.1.2.1.0 = INTEGER: 1\n" +
		".1.3.6.1.2.1.2.2.1.1.5 = INTEGER: 5\n" +
		".1.3.6.1.2.1.2.2.1.2.5 = STRING: ethernet1/1\n"
	ifXTableWalk = ".1.3.6.1.2.1.31.1.1.1.1.9 = STRING: ethernet1/1\n"
)

// A walk that carries an interfaces table owns the device's ifTable. When none
// of the device's walks does, the authored interfaces are synthesized as if it
// had no walk; a device that authors none gains no invented row.
func TestWalkWithoutInterfacesServesTheAuthoredOnes(t *testing.T) {
	authored := []config.Interface{{Name: "ethernet1/1"}, {Name: "management"}}
	tests := []struct {
		name       string
		walks      []string
		interfaces []config.Interface
		want       []string
	}{
		{"walk carries no interfaces", []string{vendorOnlyWalk}, authored, []string{"ethernet1/1", "management"}},
		{"walk carries its own ifTable", []string{vendorOnlyWalk + ifTableWalk}, authored, []string{"ethernet1/1"}},
		{"walk carries only ifXTable", []string{vendorOnlyWalk + ifXTableWalk}, authored, nil},
		{"device authors no interfaces", []string{vendorOnlyWalk}, nil, nil},
		{"a later walk carries the ifTable", []string{vendorOnlyWalk, ifTableWalk}, authored, []string{"ethernet1/1"}},
		{
			"an earlier walk carries the ifTable",
			[]string{ifTableWalk, vendorOnlyWalk},
			authored,
			[]string{"ethernet1/1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			device := createTestDevice()
			device.Type = "firewall"
			device.Interfaces = tt.interfaces
			for _, walk := range tt.walks {
				device.SNMPConfig.WalkFiles = append(device.SNMPConfig.WalkFiles, writeWalk(t, walk))
			}
			device.SNMPConfig.WalkFile = device.SNMPConfig.WalkFiles[0]
			agent := NewAgent(device, 0)
			for _, walk := range device.SNMPConfig.WalkFiles {
				if err := agent.LoadWalkFile(walk); err != nil {
					t.Fatal(err)
				}
			}

			if value := agent.mib.Get("1.3.6.1.4.1.25461.2.1.2.3.1.0"); value == nil {
				t.Error("the walk's own object is not served")
			}
			if served := servedIfDescrs(agent); !slices.Equal(served, tt.want) {
				t.Errorf("ifDescr = %v, want %v", served, tt.want)
			}
		})
	}
}

func servedIfDescrs(agent *Agent) []string {
	var served []string
	for _, oid := range agent.mib.AllOIDs() {
		if underRoot(oid, ifDescr) {
			served = append(served, oidValueString(agent.mib.Get(oid)))
		}
	}
	slices.Sort(served)
	return served
}

// A shipped pack walk whose library copy is missing is served from the binary;
// any other missing walk is an error.
func TestLoadWalkFileFallsBackToTheShippedCopy(t *testing.T) {
	shipped := packwalks.Names()[0]
	tests := []struct {
		name    string
		walk    string
		wantErr bool
	}{
		{"shipped walk not installed", shipped, false},
		{"other walk missing", "missing.walk", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			device := createTestDevice()
			path := filepath.Join(t.TempDir(), tt.walk)
			device.SNMPConfig.WalkFile = path
			agent := NewAgent(device, 0)
			err := agent.LoadWalkFile(path)
			if tt.wantErr {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("err = %v, want a missing-file error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			content, _ := packwalks.Content(shipped)
			entries, _ := ParseWalkContent(content)
			oid := strings.TrimPrefix(entries[len(entries)-1].OID, ".")
			if agent.mib.Get(oid) == nil {
				t.Errorf("the shipped walk's %s is not served", oid)
			}
		})
	}
}

func TestWalkOwnsInterfaces(t *testing.T) {
	tests := []struct {
		oid  string
		want bool
	}{
		{".1.3.6.1.2.1.2.1.0", true},
		{"1.3.6.1.2.1.2.2.1.2.1", true},
		{".1.3.6.1.2.1.31.1.1.1.1.1", true},
		{"1.3.6.1.2.1.25.2.3.1.3.1", false},
		{"1.3.6.1.2.1.20.1.0", false},
		{"1.3.6.1.2.1.31.1.2.1.3.1.0", false},
	}
	for _, tt := range tests {
		if got := walkOwnsInterfaces([]WalkEntry{{OID: tt.oid}}); got != tt.want {
			t.Errorf("walkOwnsInterfaces(%s) = %t, want %t", tt.oid, got, tt.want)
		}
	}
}
