# Pack walks

Which device roles in the scenario packs replay a real SNMP recording as their
base, and which are generated whole (owner decision 2026-12-10: a pack device
uses an owned walk wherever its model matches one).

A walk-backed device loads the named `pack-*.walk` through `walk_file`. The
pack still authors its identity over the walk: sysName, sysDescr, location,
addresses, the interface table, neighbours, MACs, serials and PoE. A generated
device is built from its profile alone. The reason column says why no walk
backs it.

`internal/scenario/walk_manifest_internal_test.go` checks this table against the
built-in profiles: every role appears once, the base matches the walk the
profile replays, and every generated role gives a reason.

| Role | Model | Base | Why generated |
| --- | --- | --- | --- |
| lab | Catalyst C8500L-8S4X | generated | no recording of this model in the walk library |
| wan | Catalyst C8500-12X | generated | the recording of this family keeps only chassis-keyed sensor and FRU tables once scrubbed |
| firewall | PA-5450 | `pack-firewall-paloalto-pa5000.walk` | |
| core | Nexus 9508 | generated | the only Nexus 9000 recording is a different model and keeps 24 rows once scrubbed |
| distribution | Catalyst C9606R | generated | the recording is a StackWise Virtual pair whose environment tables describe two chassis, where the pack runs separate switches |
| access | Catalyst C9350-48HX | generated | the recording is a different model and keeps only IP SLA rows, which carry probe targets |
| server-switch | Nexus 93180YC-FX3 | generated | the recording keeps only chassis-keyed sensor and FRU tables and VTP VLAN names once scrubbed |
| ap | Wireless CW9178I | generated | no recording of this model in the walk library |
| ups | Smart-UPS RT 3000 XL | `pack-ups-apc-smart-ups-rt.walk` | |
| nas | DS214se | `pack-nas-synology-ds214se.walk` | |
| pdu | AP8641 | `pack-pdu-apc-rack-pdu.walk` | |
| badge-controller | Aero X1100A | generated | no recording of this model in the walk library |
| conference-room | Room Kit Pro | generated | the recording holds two or three rows |
| hypervisor | PowerEdge R760 | `pack-hypervisor-vmware-esxi.walk` | |
| storage-array | AFF A250 | generated | the recording holds a customer's volume, LUN and initiator names that cannot be scrubbed, and little else |
| backup-server | PowerEdge R760xd2 | generated | the recording keeps only hrDevice rows describing the recorded hardware |
| workstation | OptiPlex 7020 | generated | no recording of this model in the walk library |
| windows-laptop | Latitude 7450 | generated | no recording of this model in the walk library |
| macbook | MacBook Pro | generated | the recording holds two or three rows |
| thin-client | Wyse 5070 | generated | no recording of this model in the walk library |
| nurse-station | OptiPlex 7020 Micro | generated | no recording of this model in the walk library |
| infusion-pump | Sigma Spectrum | generated | no recording of this model in the walk library |
| voip-phone | CP-8841 | generated | no recording of this model in the walk library |
| ip-camera | P3265-LVE | generated | the recording of a related model keeps 10 unnamed rows once scrubbed |
| mr-system | MAGNETOM Vida | generated | no recording of this model in the walk library |
| rugged-handheld | TC58 | generated | no recording of this model in the walk library |
| barcode-printer | ZT411 | generated | the only printer recording of this vendor is a desktop model behind a print server, and what survives is settings, credentials, MACs and job logs |
| label-printer | ZD621 | generated | the only printer recording of this vendor is a desktop model behind a print server, and what survives is settings, credentials, MACs and job logs |
| office-printer | Color LaserJet MFP M480 | `pack-office-printer-hp-m480.walk` | |
| plc | ControlLogix 5580 | generated | no recording of this model in the walk library |
| hmi | PanelView 5510 | generated | no recording of this model in the walk library |
| robot-controller | R-30iB Plus | generated | no recording of this model in the walk library |
| point-of-sale | Engage One Pro | generated | no recording of this model in the walk library |
| receipt-printer | TM-T88VII | generated | the only recording of this vendor is an inkjet, not a receipt printer |
| digital-signage | QMC | generated | no recording of this model in the walk library |
| noc-workstation | Precision 3680 | generated | no recording of this model in the walk library |
| olt | E7-2 | `pack-olt-calix-e7-2.walk` | |
| ont | GigaPoint 803G | generated | the recording of a related model keeps 3 rows once scrubbed |
| cpe-router | NetVanta 3140 | generated | no recording of this model in the walk library |
| server | PowerEdge R660 | `pack-server-linux.walk` | |
| controller | Catalyst 9800-L | `pack-controller-cisco-c9800-l.walk` | |
| philips-patient-monitor | IntelliVue MX850 | generated | no recording of this model in the walk library |
| ge-patient-monitor | CARESCAPE B850 | generated | no recording of this model in the walk library |
