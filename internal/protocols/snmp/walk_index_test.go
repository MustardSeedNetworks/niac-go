package snmp

import "testing"

// The numbers were compared with net-snmp's own translator.
func TestNamesOfTheStandardModules(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"IF-MIB::ifIndex.3":                             ".1.3.6.1.2.1.2.2.1.1.3",
		"SNMPv2-MIB::sysUpTime.0":                       ".1.3.6.1.2.1.1.3.0",
		"RFC1213-MIB::ifDescr.3":                        ".1.3.6.1.2.1.2.2.1.2.3",
		"IP-MIB::ip.24.6.0":                             ".1.3.6.1.2.1.4.24.6.0",
		"SNMP-VIEW-BASED-ACM-MIB::vacmBasicGroup":       ".1.3.6.1.6.3.16.2.2.1",
		"IF-MIB::ifEntry.99.1":                          ".1.3.6.1.2.1.2.2.1.99.1",
		"IF-MIB::ifTable":                               ".1.3.6.1.2.1.2.2",
		"IF-MIB::linkDown":                              ".1.3.6.1.6.3.1.1.5.3",
		"IP-MIB::ipSystemStatsHCInReceives.ipv4":        ".1.3.6.1.2.1.4.31.1.1.4.1",
		`IP-MIB::ipAddressIfIndex.ipv4."192.0.2.1"`:     ".1.3.6.1.2.1.4.34.1.3.1.4.192.0.2.1",
		"TCP-MIB::tcpListenerProcess.unknown.161":       ".1.3.6.1.2.1.6.20.1.4.0.161",
		`TCP-MIB::tcpListenerProcess.ipv6."".22`:        ".1.3.6.1.2.1.6.20.1.4.2.0.22",
		`SNMP-VIEW-BASED-ACM-MIB::vacmGroupName.1."ab"`: ".1.3.6.1.6.3.16.1.2.1.3.1.2.97.98",
		`IP-MIB::ipAddressIfIndex.ipv6."20:01:0d:b8:00:00:00:00:00:00:00:00:00:00:00:01"`: ".1.3.6.1.2.1.4.34.1.3" +
			".2.16.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.1",
	} {
		if got, known := NormalizeWalkOID(name); !known || got != want {
			t.Errorf("%s = %q, %t, want %s", name, got, known, want)
		}
	}
}

func TestNamesThatStayUnread(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		"FOO-MIB::ifDescr.1",   // a vendor's object of the same name
		"IF-MIB::ifWhatever.1", // no such object
		"IF-MIB::ifDescr.ipv4", // a label this table doesn't have
		"IP-MIB::ipSystemStatsHCInReceives.dns",
		`IP-MIB::ipAddressIfIndex.ipv4."192.0.2"`,
		`IP-MIB::ipAddressIfIndex.ipv6."2001:db8::1"`,
		`IP-MIB::ipAddressIfIndex.dns."a"`,
		`SNMP-VIEW-BASED-ACM-MIB::vacmGroupName.1."a.b"`, // the dot can be any octet
		`BRIDGE-MIB::dot1dTpFdbPort."abcdef"`,            // no text
		`SNMP-VIEW-BASED-ACM-MIB::vacmGroupName.1."ab`,
		"IF-MIB::ifDescr..1",
	} {
		if got, known := NormalizeWalkOID(name); known {
			t.Errorf("%s was read as %s", name, got)
		}
	}
}
