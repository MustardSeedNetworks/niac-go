package capture

import (
	"testing"

	"github.com/gopacket/gopacket/pcap"

	"github.com/MustardSeedNetworks/niac-go/internal/capture/capturetest"
)

// TestInterfaceExists_Loopback tests loopback interface detection.
func TestInterfaceExists_Loopback(t *testing.T) {
	capturetest.NeedLibrary(t)
	// Most systems have at least one of these
	loopbackNames := []string{"lo", "lo0", "Loopback", `\Device\NPF_Loopback`, "loopback"}
	found := false

	for _, name := range loopbackNames {
		if InterfaceExists(name) {
			found = true

			t.Logf("Found loopback interface: %s", name)

			break
		}
	}

	if !found {
		t.Fatal("no loopback interface found; every host this suite runs on has one")
	}
}

// TestInterfaceExists_MultipleCalls tests repeated calls.
func TestInterfaceExists_MultipleCalls(t *testing.T) {
	// Should return consistent results
	name := "lo"
	result1 := InterfaceExists(name)
	result2 := InterfaceExists(name)

	if result1 != result2 {
		t.Error("InterfaceExists returned inconsistent results")
	}
}

// TestGetInterface_AllInterfaces tests getting all available interfaces.
func TestGetInterface_AllInterfaces(t *testing.T) {
	capturetest.NeedLibrary(t)
	devices, err := pcap.FindAllDevs()
	if err != nil {
		t.Fatalf("cannot enumerate interfaces: %v", err)
	}

	if len(devices) == 0 {
		t.Fatal("no interfaces available; enumeration needs no privileges and must find at least loopback")
	}

	// Test getting each interface
	for _, device := range devices {
		iface, getErr := GetInterface(device.Name)
		if getErr != nil {
			t.Errorf("GetInterface(%s) failed: %v", device.Name, getErr)

			continue
		}

		if iface.Name != device.Name {
			t.Errorf("GetInterface(%s) returned wrong name: %s", device.Name, iface.Name)
		}
	}
}

// TestGetInterface_CaseSensitive tests case sensitivity.
func TestGetInterface_CaseSensitive(t *testing.T) {
	capturetest.NeedLibrary(t)
	devices, err := pcap.FindAllDevs()
	if err != nil {
		t.Fatalf("cannot enumerate interfaces: %v", err)
	}

	if len(devices) == 0 {
		t.Fatal("no interfaces available; enumeration needs no privileges and must find at least loopback")
	}

	// Take first device and try with different cases
	firstDevice := devices[0].Name

	// Try exact match
	_, err = GetInterface(firstDevice)
	if err != nil {
		t.Fatalf("cannot get interface %s that FindAllDevs just reported: %v", firstDevice, err)
	}

	// Try with obviously wrong case (assuming lowercase device name)
	// Note: Interface names are typically case-sensitive on Unix systems
	// This test documents the behavior rather than asserting it
	wrongCaseName := "DEFINITELY_WRONG_CASE_NAME_12345"

	_, err = GetInterface(wrongCaseName)

	if err == nil {
		t.Logf("Note: GetInterface found interface with name %s (unexpected)", wrongCaseName)
	}
}

// TestGetInterface_EmptyName tests empty interface name.
func TestGetInterface_EmptyName(t *testing.T) {
	_, err := GetInterface("")
	if err == nil {
		t.Error("Expected error for empty interface name")
	}
}

// TestInterfaceExists_EmptyName tests empty interface name.
func TestInterfaceExists_EmptyName(t *testing.T) {
	if InterfaceExists("") {
		t.Error("InterfaceExists returned true for empty name")
	}
}

// TestInterfaceExists_SpecialCharacters tests names with special characters.
func TestInterfaceExists_SpecialCharacters(t *testing.T) {
	testCases := []string{
		"lo@123",
		"lo#test",
		"lo$test",
		"lo%test",
		"lo^test",
		"lo&test",
		"lo*test",
	}

	for _, name := range testCases {
		// These should all return false (no such interfaces normally exist)
		if InterfaceExists(name) {
			t.Logf("Unexpectedly found interface with special chars: %s", name)
		}
	}
}

// TestGetInterface_VeryLongName tests very long interface names.
func TestGetInterface_VeryLongName(t *testing.T) {
	// Most systems have length limits on interface names (typically 16 chars on Unix)
	longName := "this-is-a-very-long-interface-name-that-exceeds-normal-limits-123456789"

	_, err := GetInterface(longName)
	if err == nil {
		t.Error("Expected error for very long interface name")
	}
}

// TestInterfaceExists_Concurrency asserts concurrent lookups of a real
// interface all agree; the race detector covers the shared enumeration.
func TestInterfaceExists_Concurrency(t *testing.T) {
	capturetest.NeedLibrary(t)
	devices, err := pcap.FindAllDevs()
	if err != nil || len(devices) == 0 {
		t.Fatal("no interfaces available for the concurrency test")
	}

	name := devices[0].Name
	results := make(chan bool, 10)

	for range 10 {
		go func() {
			results <- InterfaceExists(name)
		}()
	}

	for i := range 10 {
		if !<-results {
			t.Errorf("concurrent call %d reported %q missing", i+1, name)
		}
	}
}

// TestGetInterface_Concurrency tests concurrent interface lookups.
func TestGetInterface_Concurrency(t *testing.T) {
	capturetest.NeedLibrary(t)
	devices, err := pcap.FindAllDevs()
	if err != nil || len(devices) == 0 {
		t.Fatal("no interfaces available for the concurrency test")
	}

	testInterface := devices[0].Name
	done := make(chan bool, 10)

	// Launch multiple goroutines
	for range 10 {
		go func() {
			_, _ = GetInterface(testInterface)

			done <- true
		}()
	}

	// Wait for all
	for range 10 {
		<-done
	}
}

// BenchmarkInterfaceExists benchmarks interface existence check.
func BenchmarkInterfaceExists(b *testing.B) {
	for b.Loop() {
		_ = InterfaceExists("lo")
	}
}

// BenchmarkGetInterface benchmarks getting interface info.
func BenchmarkGetInterface(b *testing.B) {
	devices, err := pcap.FindAllDevs()
	if err != nil || len(devices) == 0 {
		b.Skip("No interfaces available")
	}

	testInterface := devices[0].Name

	for b.Loop() {
		_, _ = GetInterface(testInterface)
	}
}

// TestGetInterface_InterfaceFields tests interface field population.
func TestGetInterface_InterfaceFields(t *testing.T) {
	capturetest.NeedLibrary(t)
	devices, err := pcap.FindAllDevs()
	if err != nil || len(devices) == 0 {
		t.Fatal("no interfaces available; enumeration needs no privileges and must find at least loopback")
	}

	for _, device := range devices {
		iface, getErr := GetInterface(device.Name)
		if getErr != nil {
			continue
		}

		// Test that returned interface has expected fields
		if iface.Name == "" {
			t.Errorf("Interface %s has empty name", device.Name)
		}

		// Description may be empty on some systems
		if iface.Description != "" {
			t.Logf("Interface %s has description: %s", iface.Name, iface.Description)
		}

		// Addresses may be empty on some interfaces
		if len(iface.Addresses) > 0 {
			for _, addr := range iface.Addresses {
				if addr.IP == nil {
					t.Errorf("Interface %s has address with nil IP", iface.Name)
				}
			}
		}
	}
}

// Windows names every capture adapter `\Device\NPF_{GUID}`, which matches none
// of the Unix prefixes. The filter therefore returned nothing on every Windows
// host, so `niac list interfaces` printed "No interfaces found" whether or not
// Npcap was installed — and an operator reads that as "capture does not work".
//
// Found on dev-win11-02 once Npcap was finally installed: `--all` listed the
// real adapter at 10.44.30.71, the default listed nothing.
func TestWindowsAdapterNamesAreUsable(t *testing.T) {
	t.Parallel()

	names := []string{
		`\Device\NPF_{F80DEA5F-E104-40C9-A1FC-005A964883D5}`,
		`\Device\NPF_Loopback`,
	}

	for _, name := range names {
		if !IsUsableInterface(name) {
			t.Errorf("IsUsableInterface(%q) = false; Windows capture adapters are unreachable", name)
		}
	}
}

// The filter still has to reject what it always rejected, or it stops being a
// filter: a name that is not a capture adapter must not become usable.
func TestNonCaptureNamesStayUnusable(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "docker0", "virbr0", `\Device\Something`} {
		if IsUsableInterface(name) {
			t.Errorf("IsUsableInterface(%q) = true; the filter no longer filters", name)
		}
	}
}
