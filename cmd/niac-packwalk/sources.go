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
	// origin is the provenance line written into the walk's header, licence
	// included.
	origin string
	// cuts are the recording's own identity subtrees beyond commonCuts: the
	// vendor objects that name a model, version or serial the pack authors
	// differently, and vendor tables that hold another site's names.
	cuts []string
	// renames replace names the captured site gave its own things (volumes,
	// outlets) inside string values, wherever they appear, so the tables
	// that cross-reference them still agree.
	renames map[string]string
	// notice is the licence text the recording's terms require a
	// redistribution to carry, written into the walk's header.
	notice string
}

const snmpsimData = "snmpsim-data, BSD-2-Clause, Copyright (c) 2019 Ilya Etingof"

// snmpsimDataLicence is snmpsim-data's licence, which a binary redistribution
// must reproduce: each walk prepared from it carries the text in its header,
// so it travels with the walk into every content library.
const snmpsimDataLicence = `Copyright (c) 2019, Ilya Etingof <etingof@gmail.com>
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

  * Redistributions of source code must retain the above copyright notice,
    this list of conditions and the following disclaimer.

  * Redistributions in binary form must reproduce the above copyright notice,
    this list of conditions and the following disclaimer in the documentation
    and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE
LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR
CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF
SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS
INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN
CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE)
ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE
POSSIBILITY OF SUCH DAMAGE.`

// sources lists every pack walk. Each one's licence permits redistribution in
// the binary.
func sources() []packSource {
	return []packSource{
		{
			name:   "pack-firewall-paloalto-pa5000.walk",
			path:   "external/snmpsim-data/network/firewall/paloalto-pa-5000.snmprec.bz2",
			origin: "Palo Alto Networks PA-5000 series, PAN-OS (" + snmpsimData + ")",
			notice: snmpsimDataLicence,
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
			origin: "VMware ESXi host, captured by Mustard Seed Networks, sanitized",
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
			origin: "APC AP8641 metered-by-outlet rack PDU, Network Management Card AOS 6.7.2 (" + snmpsimData + ")",
			notice: snmpsimDataLicence,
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
