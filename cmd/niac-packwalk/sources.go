package main

// packSource is one recording a shipped pack walk is prepared from.
type packSource struct {
	// name is the file written to internal/packwalks/walks, and the name a
	// pack's walk_file uses.
	name string
	// path is the recording under the catalog's walks/ directory: the
	// effective path of docs/recording-repair-2026-10-23/effective-recordings.csv,
	// never a raw variant.
	path string
	// device names the recorded model and firmware for the walk's header.
	device string
	// cuts are the recording's own identity subtrees beyond commonCuts: the
	// vendor objects that name a model, version or serial the pack authors
	// differently, and vendor tables that hold another site's names.
	cuts []string
	// renames replace names the captured site gave its own things (volumes,
	// outlets) inside string values, wherever they appear, so the tables
	// that cross-reference them still agree.
	renames map[string]string
}

// sources lists every pack walk.
func sources() []packSource {
	return []packSource{
		{
			name:   "pack-firewall-paloalto-pa5000.walk",
			path:   "external/snmpsim-data/network/firewall/paloalto-pa-5000.snmprec.bz2",
			device: "Palo Alto Networks PA-5000 series, PAN-OS",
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
			name:   "pack-hypervisor-vmware-esxi.walk",
			path:   "sanitized/vmware/vmware-esxi-01.walk",
			device: "VMware ESXi 5.5",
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
			name:   "pack-pdu-apc-rack-pdu.walk",
			path:   "external/snmpsim-data/UPS/apc-8641.snmprec",
			device: "APC AP8641 metered-by-outlet rack PDU, AOS 6.7.2",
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
	}
}
