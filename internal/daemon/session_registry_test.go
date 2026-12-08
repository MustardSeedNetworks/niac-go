package daemon

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func TestSessionRegistryAllowsDistinctTrunkVLANs(t *testing.T) {
	registry := newSessionRegistry()
	registry.add("hospital", &Simulation{Binding: trunkBinding(200)})

	if err := registry.validateBinding("warehouse", trunkBinding(201)); err != nil {
		t.Fatalf("validateBinding() error = %v", err)
	}
}

func TestSessionRegistryRejectsDuplicateTrunkVLAN(t *testing.T) {
	registry := newSessionRegistry()
	registry.add("hospital", &Simulation{Binding: trunkBinding(200)})

	err := registry.validateBinding("warehouse", trunkBinding(200))
	if !errors.Is(err, ErrPhysicalVLANInUse) {
		t.Fatalf("validateBinding() error = %v, want ErrPhysicalVLANInUse", err)
	}
}

func TestSessionRegistryRejectsMixedOwnershipOnOneInterface(t *testing.T) {
	registry := newSessionRegistry()
	registry.add("direct", &Simulation{Binding: fabric.Binding{
		Interface: "eth0", Mode: fabric.ModeDirect,
	}})

	err := registry.validateBinding("hospital", trunkBinding(200))
	if !errors.Is(err, ErrInterfaceInUse) {
		t.Fatalf("validateBinding() error = %v, want ErrInterfaceInUse", err)
	}
}

func TestSessionRegistryRemove(t *testing.T) {
	registry := newSessionRegistry()
	active := &Simulation{Binding: trunkBinding(200)}
	registry.add("hospital", active)

	if got := registry.remove("hospital"); got != active {
		t.Fatalf("remove() = %p, want %p", got, active)
	}
	if got := registry.remove("hospital"); got != nil {
		t.Fatalf("second remove() = %p, want nil", got)
	}
}

func trunkBinding(vlan uint16) fabric.Binding {
	return fabric.Binding{Interface: "eth0", Mode: fabric.ModeTrunk, AccessVLAN: vlan}
}
