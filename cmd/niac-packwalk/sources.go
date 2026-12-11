package main

import "slices"

// packSource is one recording a shipped pack walk is prepared from.
type packSource struct {
	// name is the file written to internal/packwalks/walks, and the name a
	// pack's walk_file uses.
	name string
	// recording is the SHA-256 of the recording file under the catalog's
	// walks/ directory: the effective recording of
	// docs/recording-repair-2026-10-23/effective-recordings.csv, never a raw
	// variant.
	recording string
	// device names the recorded model and firmware for the walk's header.
	device string
	// cuts are the recording's own identity subtrees beyond commonCuts: the
	// vendor objects that name a model, version or serial the pack authors
	// differently, and vendor tables that hold another site's names.
	cuts []string
	// keep, when set, admits only these subtrees of what the cuts leave: a
	// recording whose vendor arcs are mostly tables keyed by the recorded
	// unit's ports, chassis or peers ships only the arcs that describe the
	// platform itself.
	keep []string
	// renames replace names the captured site gave its own things (volumes,
	// outlets) inside string values, wherever they appear, so the tables
	// that cross-reference them still agree.
	renames map[string]string
}

// sources lists every pack walk.
func sources() []packSource {
	return slices.Concat(dataCentreSources(), siteSources())
}

// dataCentreSources are the walks of the firewall and the data-centre tier.
func dataCentreSources() []packSource {
	return []packSource{
		{
			name:      "pack-firewall-paloalto-pa5000.walk",
			recording: "635282c2313cac59c558443dd60dbd3f1b00a718e8149be0d984db02e594992d",
			device:    "Palo Alto Networks PA-5000 series, PAN-OS",
			// panSys software, hardware and serial, and panChassisType: the
			// pack authors its own PAN-OS release and chassis. The session
			// table under panSession is keyed by the recorded unit's ifIndex
			// and names its ports, which the pack's firewall does not have.
			cuts: []string{
				"1.3.6.1.4.1.25461.2.1.2.1.1",
				"1.3.6.1.4.1.25461.2.1.2.1.2",
				"1.3.6.1.4.1.25461.2.1.2.1.3",
				"1.3.6.1.4.1.25461.2.1.2.2",
				"1.3.6.1.4.1.25461.2.1.2.3.11",
			},
		},
		{
			name:      "pack-hypervisor-vmware-esxi.walk",
			recording: "cd03552c88a95daabd9d4d70ce1e619a2dd18fa974869bf299f57f765d613306",
			device:    "VMware ESXi 5.5",
			// VMWARE-SYSTEM-MIB product, version and build; VMWARE-VMINFO-MIB's
			// guest table names the captured site's virtual machines. The host
			// resources device and installed-software tables and the VMware
			// HBA table describe the captured R710 and its ESXi 5.5 VIBs,
			// which the pack's ESXi 8 host on an R760 would contradict.
			cuts: []string{
				"1.3.6.1.4.1.6876.1",
				"1.3.6.1.4.1.6876.2",
				"1.3.6.1.4.1.6876.3.5",
				"1.3.6.1.2.1.25.3",
				"1.3.6.1.2.1.25.6",
			},
			// A VMFS volume UUID ends in the MAC of the host that created it.
			renames: map[string]string{
				"52d5385a-3aac9600-c45c-b8ac6f82368b": "datastore-01",
				"3d65b577-104b2181-f883-d5d50458fa99": "datastore-02",
				"bdb16272-5a43835d-663f-94e8c9fdccc3": "datastore-03",
				"52d53851-c6e5e29a-4cd3-b8ac6f82368b": "datastore-04",
				"52d53858-606d558e-6045-b8ac6f82368b": "datastore-05",
				"4e4a6041-bb0d8822-d58b-001e0b742ad4": "datastore-06",
				"4c29d597-79c663bb-05fe-002219ccdbc4": "datastore-07",
				"4c29f82f-4bd62047-09ad-001cc4dafb8e": "datastore-08",
				"4c3c6cbc-72513d13-096d-001cc4dafb8e": "datastore-09",
				"52f9de14-26d96ac2-f5f5-001b789ae7d8": "datastore-10",
			},
		},
		{
			name:      "pack-pdu-apc-rack-pdu.walk",
			recording: "5ecee897b96313df00c66f09430612751d205e431935306c4cee2b80a16f66a3",
			device:    "APC AP8641 metered-by-outlet rack PDU, AOS 6.7.2",
			// PowerNet-MIB: the captured unit's serial and MAC wherever an
			// identity group repeats them, the people its two identity groups
			// name as contact, and the whole management group, which holds
			// the card's communities, trap receivers and masked passwords.
			// Every PDU in a pack replays this walk, so none may carry the
			// recorded unit's serial.
			cuts: []string{
				"1.3.6.1.4.1.318.1.1.4.1.5",
				"1.3.6.1.4.1.318.1.1.12.1.6",
				"1.3.6.1.4.1.318.1.1.26.2.1.9",
				"1.3.6.1.4.1.318.1.1.26.2.1.10",
				"1.3.6.1.4.1.318.1.1.26.2.1.13",
				"1.3.6.1.4.1.318.1.1.26.4.1.1.14",
				"1.3.6.1.4.1.318.1.4.2.2.1.3",
				"1.3.6.1.4.1.318.1.4.2.4.1.2",
				"1.3.6.1.4.1.318.2",
			},
			// The unit, its room and its outlets carry the captured site's
			// names; outlets are named for the hosts plugged into them.
			renames: map[string]string{
				"pwr-dc01-pdu-rack01-01":     "rack-pdu",
				"Data Center 01":             "Data Center",
				"SW-DC01-NY-CSI-01":          "core-switch-a",
				"SW-DC01-NY-CSI-02":          "core-switch-b",
				"SRV-OPSHOST11":              "server-11",
				"SRV-OPSHOST12":              "server-12",
				"SRV-OPSHOST13":              "server-13",
				"SRV-OPSHOST14":              "server-14",
				"SRV-OPSHOSTI1":              "server-21",
				"SRV-OPSHOSTI2":              "server-22",
				"SRV-OPSHOSTI4":              "server-24",
				"CPDXDCVHOST02":              "hypervisor-02",
				"CP-CM-SAN-01":               "storage-01",
				"PWR-DC01-XFER-RACK1-01-PRI": "transfer-switch",
				"SERVER01":                   "server-01",
			},
		},
		{
			name:      "pack-ups-apc-smart-ups-rt.walk",
			recording: "6087634c7d3cba66e4e2591a5958e203494f60c8a8ecdd948546662a48436de0",
			device:    "APC Smart-UPS RT 3000 XL, AOS 3.9.4",
			// upsAdvIdentSerialNumber.
			cuts: []string{"1.3.6.1.4.1.318.1.1.1.1.2.3"},
		},
		{
			name:      "pack-nas-synology-ds214se.walk",
			recording: "4c941face10ce65a908fbe3d508a8070c01ba5190fa042bd297ac27061c5e7ac",
			device:    "Synology DiskStation DS214se, DSM 7.1",
			// SYNOLOGY-SYSTEM-MIB serialNumber.
			cuts: []string{"1.3.6.1.4.1.6574.1.5.2"},
		},
		{
			name:      "pack-server-linux.walk",
			recording: "6f406430419e506736f83e677c94da74d50ebda8d511b422ceae8634f9f9e2e7",
			device:    "Ubuntu Server 22.04, Linux 5.15, net-snmp",
			// The host resources device and processor tables describe the
			// captured Xeon E5 host, which the pack's server would contradict,
			// and enterprise 2238 is a third-party agent naming the captured
			// host's own uplinks.
			cuts: []string{"1.3.6.1.2.1.25.3", "1.3.6.1.4.1.2238"},
		},
		{
			name:      "pack-controller-cisco-c9800-l.walk",
			recording: "9b942df0fb364c38fa62c58153dea84dfe23af35c171d95345f8552b2250cd2c",
			device:    "Cisco Catalyst 9800-L, IOS XE 17.9.4",
			keep:      ciscoPlatformArcs(),
		},
	}
}

// siteSources are the walks of devices on a site's floors and in its POP.
func siteSources() []packSource {
	return []packSource{
		{
			name:      "pack-office-printer-hp-m480.walk",
			recording: "21827425b5ee83c453ceb8155e70db7af13ffde859ebc8b60ae9b0c2b7db9448",
			device:    "HP Color LaserJet MFP M480, FutureSmart",
			// prtGeneralSerialNumber and the HP device-information serial.
			cuts: []string{
				"1.3.6.1.2.1.43.5.1.1.17",
				"1.3.6.1.4.1.11.2.3.9.4.2.1.1.3.3",
			},
		},
		{
			name:      "pack-olt-calix-e7-2.walk",
			recording: "fb29f6934ee6a597a024f1334b0f32dd16379773dbb7faacb23f02d55992f199",
			device:    "Calix E7-2, AXOS",
			// The ONT table only: the card table names the captured shelf, its
			// serials and MAC, the port table is keyed by the captured unit's
			// ports, and the scalar beside them is a serial.
			keep: []string{"1.3.6.1.4.1.6321.1.2.4.2.6"},
		},
	}
}

// ciscoPlatformArcs are the Cisco MIBs that describe the platform rather than
// the recorded network: environmental monitoring, CPU totals, memory pools
// and redundancy state. The rest of a Cisco recording's enterprise content is
// keyed by its ports, VLANs, QoS policies, chassis members or peers, which
// the pack authors for itself, or, on a wireless controller, lists another
// site's access points and clients.
func ciscoPlatformArcs() []string {
	return []string{
		"1.3.6.1.4.1.9.9.13",
		"1.3.6.1.4.1.9.9.48",
		"1.3.6.1.4.1.9.9.109.1.1",
		"1.3.6.1.4.1.9.9.176",
	}
}
