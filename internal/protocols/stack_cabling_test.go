package protocols

import (
	"net"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	cabledCore   = "core"
	cabledDistA  = "dist-a"
	cabledDistB  = "dist-b"
	cabledAccess = "access"
	cabledAP     = "ap"
	cabledAlone  = "alone"

	accessToA  = "TenGigabitEthernet1/0/1"
	accessToB  = "TenGigabitEthernet1/0/2"
	accessToAP = "GigabitEthernet1/0/1"
	distDown   = "TenGigabitEthernet1/0/9"
	apUplink   = "mGigabitEthernet0"

	lldpRemSysNameColumn = ".1.0.8802.1.1.2.1.4.1.1.9"
	dot1dFDBPortColumn   = ".1.3.6.1.2.1.17.4.3.1.2"
)

// cabledFleet is an access switch homed to two distribution switches with an
// access point behind it, and one device nobody drew a cable to.
func cabledFleet() *config.Config {
	device := func(id byte, name, kind string, ports ...string) config.Device {
		built := config.Device{
			Name: name, Type: kind,
			MACAddress:  net.HardwareAddr{0x02, 0, 0, 0, 0, id},
			IPAddresses: []net.IP{net.IPv4(10, 0, 0, id)},
			LLDPConfig:  &config.LLDPConfig{Enabled: true},
			SNMPConfig:  config.SNMPConfig{Community: "public"},
		}
		for _, port := range ports {
			built.Interfaces = append(built.Interfaces, config.Interface{Name: port, Speed: 1000})
		}
		return built
	}
	join := func(a *config.Device, aPort string, b *config.Device, bPort string) {
		a.TrunkPorts = append(a.TrunkPorts, config.TrunkPort{
			Interface: aPort, RemoteDevice: b.Name, RemoteInterface: bPort, NativeVLAN: 1,
		})
		b.TrunkPorts = append(b.TrunkPorts, config.TrunkPort{
			Interface: bPort, RemoteDevice: a.Name, RemoteInterface: aPort, NativeVLAN: 1,
		})
	}
	core := device(1, cabledCore, "switch", "Te1", "Te2")
	distA := device(2, cabledDistA, "switch", "Te1", distDown)
	distB := device(3, cabledDistB, "switch", "Te1", distDown)
	access := device(4, cabledAccess, "switch", accessToA, accessToB, accessToAP)
	ap := device(5, cabledAP, "access_point", apUplink)
	join(&core, "Te1", &distA, "Te1")
	join(&core, "Te2", &distB, "Te1")
	join(&access, accessToA, &distA, distDown)
	join(&access, accessToB, &distB, distDown)
	join(&access, accessToAP, &ap, apUplink)
	return &config.Config{Devices: []config.Device{
		core, distA, distB, access, ap, device(6, cabledAlone, "server", "eth0"),
	}}
}

type cabledStack struct {
	*Stack

	t *testing.T
}

func newCabledStack(t *testing.T) cabledStack {
	t.Helper()
	return cabledStack{
		Stack: NewStackWithTransport(&recordingCapture{}, cabledFleet(), logging.NewDebugConfig(0)),
		t:     t,
	}
}

func (s cabledStack) device(name string) *config.Device {
	s.t.Helper()
	for device := range s.deviceStates {
		if device.Name == name {
			return device
		}
	}
	s.t.Fatalf("no device %s", name)
	return nil
}

func (s cabledStack) fault(name, port string, value int) {
	s.t.Helper()
	address := s.device(name).IPAddresses[0].String()
	if err := s.SetInterfaceFault(address, port, devicestate.FaultLinkDown, value); err != nil {
		s.t.Fatalf("link_down %s %s = %d: %v", name, port, value, err)
	}
}

func (s cabledStack) port(name, port string) devicestate.Interface {
	s.t.Helper()
	for _, iface := range s.deviceStates[s.device(name)].Snapshot().Network.Interfaces {
		if iface.Name == port {
			return iface
		}
	}
	s.t.Fatalf("no port %s %s", name, port)
	return devicestate.Interface{}
}

// silent is every device whose frames never reach the wire.
func (s cabledStack) silent() []string {
	s.t.Helper()
	var silent []string
	for _, device := range []string{cabledCore, cabledDistA, cabledDistB, cabledAccess, cabledAP, cabledAlone} {
		if !s.transmit(&Packet{Buffer: make([]byte, 60), Length: 60, Device: s.device(device)}) {
			silent = append(silent, device)
		}
	}
	return silent
}

func (s cabledStack) neighbours(name string) []string {
	s.t.Helper()
	var found []string
	oid := lldpRemSysNameColumn
	for {
		next, value, err := s.snmpAgents[s.device(name)].baseAgent.HandleGetNext(oid)
		if err != nil || value == nil || !hasOIDPrefix(next, lldpRemSysNameColumn) {
			slices.Sort(found)
			return found
		}
		found = append(found, value.Value.(string))
		oid = next
	}
}

func hasOIDPrefix(oid, prefix string) bool {
	trimmed := prefix[1:] + "."
	if oid[0] == '.' {
		oid = oid[1:]
	}
	return len(oid) > len(trimmed) && oid[:len(trimmed)] == trimmed
}

func (s cabledStack) learned(name, peer string) bool {
	s.t.Helper()
	value, err := s.snmpAgents[s.device(name)].baseAgent.HandleGet(
		dot1dFDBPortColumn + "." + macIndex(s.device(peer).MACAddress))
	return err == nil && value != nil && value.Value != nil
}

func TestADeadPortSilencesWhatIsOnlyBehindIt(t *testing.T) {
	stack := newCabledStack(t)
	if got := stack.silent(); len(got) != 0 {
		t.Fatalf("silent before any fault: %v", got)
	}

	stack.fault(cabledAccess, accessToAP, 1)
	if got := stack.silent(); !slices.Equal(got, []string{cabledAP}) {
		t.Errorf("silent = %v, want only the AP behind the dead port", got)
	}
	if got, want := stack.neighbours(cabledAccess), []string{cabledDistA, cabledDistB}; !slices.Equal(got, want) {
		t.Errorf("access neighbours = %v, want %v", got, want)
	}
	if stack.learned(cabledAccess, cabledAP) {
		t.Error("the access switch still has the AP's MAC learned")
	}

	stack.fault(cabledAccess, accessToAP, 0)
	if got := stack.silent(); len(got) != 0 {
		t.Errorf("silent after the fault cleared: %v", got)
	}
	if got := stack.neighbours(cabledAccess); !slices.Contains(got, cabledAP) {
		t.Errorf("access neighbours = %v, want the AP back", got)
	}
	if !stack.learned(cabledAccess, cabledAP) {
		t.Error("the access switch did not learn the AP's MAC again")
	}
}

func TestADualHomedDeviceStaysReachableUntilItsLastUplinkDies(t *testing.T) {
	stack := newCabledStack(t)
	stack.fault(cabledAccess, accessToA, 1)
	if got := stack.silent(); len(got) != 0 {
		t.Errorf("silent with one uplink left: %v", got)
	}
	stack.fault(cabledDistB, distDown, 1)
	if got, want := stack.silent(), []string{cabledAccess, cabledAP}; !slices.Equal(got, want) {
		t.Errorf("silent = %v, want %v", got, want)
	}
	stack.fault(cabledAccess, accessToA, 0)
	if got := stack.silent(); len(got) != 0 {
		t.Errorf("silent after one uplink came back: %v", got)
	}
}

func TestBothEndsOfADeadCableGoDownAndComeBackTogether(t *testing.T) {
	stack := newCabledStack(t)
	stack.fault(cabledAccess, accessToA, 1)
	far := stack.port(cabledDistA, distDown)
	if far.OperUp || !far.AdminUp {
		t.Errorf("far end admin %t oper %t, want admin up and oper down", far.AdminUp, far.OperUp)
	}
	nearChange := stack.deviceStates[stack.device(cabledAccess)].InterfaceLastChange(accessToA)
	farChange := stack.deviceStates[stack.device(cabledDistA)].InterfaceLastChange(distDown)
	if farChange.IsZero() || farChange.Sub(nearChange).Abs() > time.Second {
		t.Errorf("ends changed at %v and %v, want the same moment", nearChange, farChange)
	}
	if got := stack.neighbours(cabledDistA); slices.Contains(got, cabledAccess) {
		t.Errorf("far end still lists its neighbour: %v", got)
	}
	if got := linkEvents(stack, cabledDistA); got != 1 {
		t.Errorf("far end recorded %d link events, want 1", got)
	}

	stack.fault(cabledAccess, accessToA, 0)
	if !stack.port(cabledDistA, distDown).OperUp || !stack.port(cabledAccess, accessToA).OperUp {
		t.Error("the cable did not come back at both ends")
	}
	if got := linkEvents(stack, cabledDistA); got != 2 {
		t.Errorf("far end recorded %d link events, want down and up", got)
	}
}

func TestAnAdminShutdownDropsOnlyTheFarCarrier(t *testing.T) {
	stack := newCabledStack(t)
	err := stack.deviceStates[stack.device(cabledAccess)].UpdateInterface(accessToA,
		func(iface devicestate.Interface) (devicestate.Interface, error) {
			iface.AdminUp, iface.OperUp = false, false
			return iface, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	stack.cabling.settle()
	if far := stack.port(cabledDistA, distDown); !far.AdminUp || far.OperUp {
		t.Errorf("far end admin %t oper %t, want admin up and oper down", far.AdminUp, far.OperUp)
	}
}

// Restoring a session whose cable was down must not tell a monitor so again.
func TestARestoredOutageIsNotReportedTwice(t *testing.T) {
	stack := newCabledStack(t)
	stack.fault(cabledAccess, accessToA, 1)
	states := make(map[string]devicestate.State)
	for device, store := range stack.deviceStates {
		states[device.Name] = store.ExportState()
	}

	restored := newCabledStack(t)
	if discarded, err := restored.RestoreDeviceStates(states); err != nil || len(discarded) != 0 {
		t.Fatalf("restore: %v, discarded %v", err, discarded)
	}
	if restored.port(cabledDistA, distDown).OperUp {
		t.Error("the far end came back up over a restart")
	}
	if got := linkEvents(restored, cabledDistA); got != 1 {
		t.Errorf("far end has %d link events after the restart, want the 1 it had", got)
	}
	restored.fault(cabledAccess, accessToA, 0)
	if !restored.port(cabledDistA, distDown).OperUp {
		t.Error("the far end stayed down once the fault cleared")
	}
}

func TestABundleFallsWithItsLastMember(t *testing.T) {
	cfg := cabledFleet()
	access, dist := &cfg.Devices[3], &cfg.Devices[1]
	const accessMember, distMember = "TenGigabitEthernet1/0/3", "TenGigabitEthernet1/0/8"
	for _, end := range []struct {
		device *config.Device
		ports  []string
		peer   string
	}{
		{access, []string{accessToA, accessMember}, cabledDistA},
		{dist, []string{distDown, distMember}, cabledAccess},
	} {
		end.device.Interfaces = append(end.device.Interfaces,
			config.Interface{Name: end.ports[1], Speed: 1000}, config.Interface{Name: "Port-channel1", Speed: 2000})
		end.device.PortChannels = []config.PortChannel{{ID: 1, Members: end.ports, Mode: "active"}}
		for index := range end.device.TrunkPorts {
			if end.device.TrunkPorts[index].RemoteDevice == end.peer {
				end.device.TrunkPorts[index].Interface = "Port-channel1"
				end.device.TrunkPorts[index].RemoteInterface = "Port-channel1"
			}
		}
	}
	stack := cabledStack{Stack: NewStackWithTransport(&recordingCapture{}, cfg, logging.NewDebugConfig(0)), t: t}

	stack.fault(cabledAccess, accessToA, 1)
	if stack.port(cabledDistA, distDown).OperUp || !stack.port(cabledDistA, distMember).OperUp {
		t.Error("only the member at the same position should have gone down")
	}
	if !stack.port(cabledDistA, "Port-channel1").OperUp {
		t.Error("the bundle went down with a member left")
	}
	stack.fault(cabledDistA, distMember, 1)
	for _, name := range []string{cabledAccess, cabledDistA} {
		if stack.port(name, "Port-channel1").OperUp {
			t.Errorf("%s bundle is up with no member left", name)
		}
	}
}

func linkEvents(stack cabledStack, name string) int {
	count := 0
	for _, event := range stack.deviceStates[stack.device(name)].Events() {
		if event.Kind == devicestate.EventInterfaceUpdated && event.Interface.OperUp != event.PreviousInterface.OperUp {
			count++
		}
	}
	return count
}

// A client on one pool switch loses what lies beyond a dead uplink, and keeps
// the switch it is plugged into.
func TestAClientLosesWhatLiesBeyondItsSwitchesDeadUplink(t *testing.T) {
	stack := placementStack(t)
	sendFrom(stack, placementClient(1), "10.51.210.101")
	gateway := net.ParseIP("10.51.210.2").To4()
	if _, ok := stack.fabric.resolveARP(gateway); !ok {
		t.Fatal("the gateway does not answer before the fault")
	}
	uplink := func(value int) {
		t.Helper()
		err := stack.SetInterfaceFault("10.51.200.21", "HundredGigabitEthernet1/0/49", devicestate.FaultLinkDown, value)
		if err != nil {
			t.Fatal(err)
		}
	}
	uplink(1)
	if _, ok := stack.fabric.resolveARP(gateway); ok {
		t.Error("the gateway answers ARP across a dead uplink")
	}
	if stack.cabling.CutOff(stack.fabric.devicesByName[placementAccess]) {
		t.Error("the client's own switch is cut off")
	}
	uplink(0)
	if _, ok := stack.fabric.resolveARP(gateway); !ok {
		t.Error("the gateway did not come back")
	}
}
