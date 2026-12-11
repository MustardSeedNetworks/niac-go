package scenario

import "github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp/synth"

func networkProfiles() []DeviceProfile {
	return []DeviceProfile{
		newProfile("lab", "router", "cisco", "Catalyst C8500L-8S4X", "Cisco Catalyst C8500L-8S4X",
			"IOS XE 17.15", synth.VendorCiscoIOS, synth.TypeRouter),
		newProfile("wan", "router", "cisco", "Catalyst C8500-12X", "Cisco Catalyst C8500-12X",
			"IOS XE 17.15", synth.VendorCiscoIOS, synth.TypeRouter),
		walkBacked(newProfile("firewall", "firewall", "palo alto", "PA-5450", "Palo Alto PA-5450",
			"PAN-OS 11.2", synth.VendorPaloAlto, synth.TypeFirewall), "pack-firewall-paloalto-pa5000.walk"),
		newProfile("core", "layer3-switch", "cisco", "Nexus 9508", "Cisco Nexus 9508",
			"NX-OS 10.5", synth.VendorCiscoIOS, synth.TypeRouter),
	}
}

func campusProfiles() []DeviceProfile {
	ap := newProfile("ap", "access-point", "cisco", "Wireless CW9178I", "Cisco Wireless CW9178I",
		"IOS XE 17.15.3", synth.VendorCiscoIOS, synth.TypeAccessPoint)
	ap.SysObjectID = "1.3.6.1.4.1.9.1.525"
	return []DeviceProfile{
		newProfile("distribution", "switch", "cisco", "Catalyst C9606R", "Cisco Catalyst C9606R",
			"IOS XE 17.15", synth.VendorCiscoIOS, synth.TypeSwitch),
		newProfile("access", "switch", "cisco", "Catalyst C9350-48HX", "Cisco Catalyst C9350-48HX",
			"IOS XE 17.18", synth.VendorCiscoIOS, synth.TypeSwitch),
		newProfile(
			"server-switch",
			"switch",
			"cisco",
			"Nexus 93180YC-FX3",
			"Cisco Nexus 93180YC-FX3",
			"NX-OS 10.5",
			synth.VendorCiscoIOS,
			synth.TypeSwitch,
		),
		ap,
	}
}

const ciscoCodecSysObjectID = "1.3.6.1.4.1.5596.150.6.4.1"

// commonProfiles are the common tier's power, storage, door and meeting-room
// devices, which every vertical carries whatever else it runs.
func commonProfiles() []DeviceProfile {
	// The Network Management Card's sysObjectID is what the SNMP agent keys
	// UPS-MIB on; a generic one would leave the pack's UPS answering as a host.
	ups := walkBacked(newProfile("ups", "iot", "apc", "Smart-UPS RT 3000 XL", "APC Web/SNMP Management Card",
		"AOS 3.9.4", synth.VendorGeneric, synth.TypeHost), "pack-ups-apc-smart-ups-rt.walk")
	ups.SysObjectID = "1.3.6.1.4.1.318.1.3.27"
	// Cisco's video codecs kept TANDBERG's enterprise arc after the
	// acquisition, and that OID is what a discovery tool matches to file a
	// room system as a collaboration endpoint rather than a host.
	room := newProfile("conference-room", "iot", "cisco", "Room Kit Pro", "Cisco Webex Room Kit Pro",
		"RoomOS 11", synth.VendorGeneric, synth.TypeHost)
	room.SysObjectID = ciscoCodecSysObjectID
	return []DeviceProfile{
		ups,
		walkBacked(newProfile("nas", "iot", "synology", "DS214se", "Synology DiskStation DS214se",
			"DSM 7.1", synth.VendorGeneric, synth.TypeHost), "pack-nas-synology-ds214se.walk"),
		// The model is the captured unit's: PowerNet-MIB names it in several
		// places the walk keeps.
		walkBacked(newProfile("pdu", "iot", "apc", "AP8641", "APC Metered-by-Outlet with Switching Rack PDU",
			"AOS 6.7.2", synth.VendorGeneric, synth.TypeHost), "pack-pdu-apc-rack-pdu.walk"),
		// The networked half of a badge system is the door controller; the
		// readers hang off it on RS-485 and have no address of their own.
		newProfile("badge-controller", "iot", "hid global", "Aero X1100A",
			"HID Aero intelligent door controller", "Embedded controller firmware",
			synth.VendorGeneric, synth.TypeHost),
		room,
	}
}

// dataCentreProfiles are the shared storage, virtualisation and backup tier a
// vertical's workload systems run on and are backed up by. Each answers with
// the sysObjectID its platform reports, which is what a discovery tool matches
// to file it as a hypervisor, a storage array or a Windows server rather than
// as one more generic host.
func dataCentreProfiles() []DeviceProfile {
	hypervisor := newProfile("hypervisor", "server", "dell", "PowerEdge R760", "VMware ESXi",
		"ESXi 8.0.3", synth.VendorGeneric, synth.TypeServer)
	hypervisor.SysObjectID = "1.3.6.1.4.1.6876.4.1"
	hypervisor.WalkName = "pack-hypervisor-vmware-esxi.walk"
	storage := newProfile("storage-array", "server", "netapp", "AFF A250", "NetApp AFF A250",
		"ONTAP 9.15.1", synth.VendorGeneric, synth.TypeServer)
	storage.SysObjectID = "1.3.6.1.4.1.789.2.5"
	backup := newProfile("backup-server", "server", "dell", "PowerEdge R760xd2",
		"Veeam Backup & Replication", "Windows Server 2022", synth.VendorGeneric, synth.TypeServer)
	backup.SysObjectID = "1.3.6.1.4.1.311.1.1.3.1.2"
	return []DeviceProfile{hypervisor, storage, backup}
}

// clientProfiles are the client tier, the machines people sit in front of
// across the verticals.
func clientProfiles() []DeviceProfile {
	return []DeviceProfile{
		newProfile("workstation", "host", "dell", "OptiPlex 7020", "Dell OptiPlex 7020",
			"Windows 11 Enterprise", synth.VendorGeneric, synth.TypeHost),
		newProfile("windows-laptop", "host", "dell", "Latitude 7450", "Dell Latitude 7450",
			"Windows 11 Enterprise", synth.VendorGeneric, synth.TypeHost),
		newProfile("macbook", "host", "apple", "MacBook Pro", "Apple MacBook Pro",
			"macOS", synth.VendorGeneric, synth.TypeHost),
		// Clinicians move between rooms and log in wherever they stand, so a
		// hospital runs its shared terminals as thin clients onto a virtual
		// desktop rather than as full PCs.
		newProfile("thin-client", "host", "dell", "Wyse 5070", "Dell Wyse 5070 thin client",
			"ThinOS 10", synth.VendorGeneric, synth.TypeHost),
	}
}

func endpointProfiles() []DeviceProfile {
	return []DeviceProfile{
		newProfile("nurse-station", "host", "dell", "OptiPlex 7020 Micro", "Clinical nurse station",
			"Windows 11 Enterprise", synth.VendorGeneric, synth.TypeHost),
		newProfile("infusion-pump", "iot", "baxter", "Sigma Spectrum", "Baxter infusion pump",
			"Embedded clinical software", synth.VendorGeneric, synth.TypeHost),
		// A phone and a camera are what LLDP-MED exists to identify. Without
		// them the packs had nothing that advertised an endpoint class, so a
		// discovery tool had nothing to classify and G3 could not be seen
		// working anywhere but on an access point.
		newProfile("voip-phone", "voip-phone", "cisco", "CP-8841", "Cisco IP Phone 8841",
			"SIP88xx.12-8-1", synth.VendorCiscoIOS, synth.TypeHost),
		newProfile("ip-camera", "iot", "axis", "P3265-LVE", "Axis P3265-LVE network camera",
			"AXIS OS 11.11", synth.VendorGeneric, synth.TypeHost),
		newProfile(
			"mr-system",
			"iot",
			"siemens",
			"MAGNETOM Vida",
			"Siemens Healthineers MR imaging system",
			"Embedded clinical software",
			synth.VendorGeneric,
			synth.TypeHost,
		),
		newProfile("rugged-handheld", "host", "zebra", "TC58", "Zebra rugged mobile computer",
			"Android Enterprise", synth.VendorGeneric, synth.TypeHost),
		newProfile("barcode-printer", "printer", "zebra", "ZT411", "Zebra industrial printer",
			"Link-OS", synth.VendorGeneric, synth.TypePrinter),
		// Every site prints. A hospital prints wristbands and specimen labels
		// at the point of care; an office prints on a shared multifunction
		// device down the corridor. Both answer IPP and both are exactly what
		// a discovery tool is expected to file as a printer, which is why
		// leaving them out of five of the seven verticals made those maps
		// read as networks nobody works in.
		newProfile("label-printer", "printer", "zebra", "ZD621",
			"Zebra healthcare label printer", "Link-OS",
			synth.VendorGeneric, synth.TypePrinter),
		walkBacked(newProfile("office-printer", "printer", "hewlett packard",
			"Color LaserJet MFP M480", "Shared office multifunction printer",
			"HP FutureSmart", synth.VendorGeneric, synth.TypePrinter), "pack-office-printer-hp-m480.walk"),
		newProfile(
			"plc",
			"iot",
			"rockwell automation",
			"ControlLogix 5580",
			"Industrial controller",
			"ControlLogix firmware",
			synth.VendorGeneric,
			synth.TypeHost,
		),
		newProfile("hmi", "iot", "rockwell automation", "PanelView 5510", "Operator terminal",
			"FactoryTalk View ME", synth.VendorGeneric, synth.TypeHost),
		newProfile(
			"robot-controller",
			"iot",
			"fanuc robotics",
			"R-30iB Plus",
			"FANUC industrial robot controller",
			"Embedded controller software",
			synth.VendorGeneric,
			synth.TypeHost,
		),
		newProfile(
			"point-of-sale",
			"host",
			"hewlett packard",
			"Engage One Pro",
			"Retail point-of-sale terminal",
			"Windows 11 IoT Enterprise",
			synth.VendorGeneric,
			synth.TypeHost,
		),
		newProfile(
			"receipt-printer",
			"printer",
			"seiko epson",
			"TM-T88VII",
			"Retail receipt printer",
			"Embedded printer software",
			synth.VendorGeneric,
			synth.TypePrinter,
		),
		newProfile("digital-signage", "iot", "samsung", "QMC", "Commercial signage display",
			"Tizen", synth.VendorGeneric, synth.TypeHost),
		newProfile(
			"noc-workstation",
			"host",
			"dell",
			"Precision 3680",
			"Network operations workstation",
			"Windows 11 Enterprise",
			synth.VendorGeneric,
			synth.TypeHost,
		),
		// A POP's access tier: the OLT that terminates the PON, and the
		// reference ONT and CPE router technicians turn subscribers up
		// against. All three are typed iot: router or switch would make each a
		// forwarding device (deviceclass.Forwards), and here each is a
		// single-homed endpoint on the POP's data VLAN.
		walkBacked(newProfile("olt", "iot", "calix", "E7-2", "Calix E7-2 optical line terminal",
			"AXOS", synth.VendorGeneric, synth.TypeHost), "pack-olt-calix-e7-2.walk"),
		newProfile("ont", "iot", "calix", "GigaPoint 803G", "Calix GigaPoint 803G optical network terminal",
			"Calix ONT firmware", synth.VendorGeneric, synth.TypeHost),
		newProfile("cpe-router", "iot", "adtran", "NetVanta 3140", "Adtran NetVanta 3140 business router",
			"AOS", synth.VendorGeneric, synth.TypeHost),
		walkBacked(newProfile("server", "server", "dell", "PowerEdge R660", "Dell PowerEdge R660",
			"Ubuntu Server 26.04", synth.VendorGeneric, synth.TypeServer), "pack-server-linux.walk"),
		walkBacked(newProfile("controller", "server", "cisco", "Catalyst 9800-L", "Cisco Catalyst 9800-L",
			"IOS XE 17.15.3", synth.VendorCiscoIOS, synth.TypeRouter), "pack-controller-cisco-c9800-l.walk"),
	}
}
