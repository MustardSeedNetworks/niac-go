# Walk file catalog

Walk files are sanitized SNMP response fixtures used to model a specific device
profile. The catalog supplements NIAC's simulated MIBs; it does not replace the
authoritative runtime state projected by those MIBs.

## Catalog layout

Store fixtures below `examples/walks/<vendor>/`. That directory is generated
from the shared demo catalog by `./scripts/sync-demo-catalog.sh --sync`, so add
a fixture in the catalog repository rather than committing it here. Use
lowercase names that identify the vendor, model family, and software family:

```text
examples/walks/
  cisco/
    catalyst-9300-ios-xe.walk
  juniper/
    ex-series-junos.walk
```

Do not encode a customer name, site, address, or serial number in a path.

## Source classes

- **Captured:** collected from hardware or a vendor virtual appliance, then
  sanitized and reviewed.
- **Synthetic:** generated from a checked-in profile and reproducible from the
  repository tooling.

The catalog manifest must identify the source class. A synthetic fixture must
not be described as a hardware capture.

## Required content

Include only the trees needed by the profile. Discovery-oriented switch
profiles commonly need:

- system and entity identity;
- IF-MIB and IF-MIB high-capacity counters;
- IP address and route projections;
- BRIDGE-MIB forwarding and bridge-port mappings;
- LLDP-MIB or CDP neighbor data; and
- vendor-specific identity fields required by the target client.

Indexes are a single contract. An interface index referenced by bridge,
neighbor, or vendor tables must resolve to the same interface in IF-MIB.

## Generate and validate

Enumerate supported generators and build a fixture with the CLI:

```bash
niac snmp-walk generate --list-devices
niac snmp-walk generate \
  --device cisco-catalyst-9300 \
  --hostname access-switch-1 \
  --output examples/walks/cisco/catalyst-9300-ios-xe.walk
niac snmp-walk validate \
  examples/walks/cisco/catalyst-9300-ios-xe.walk
```

Use `niac snmp-walk --help` as the source for current flags. Do not copy old
command examples into scripts without verifying them against the installed
binary.

`validate` also compares each binding with the standard MIB modules and warns
where the value, type or table index contradicts them. See
[MIB_FACTS.md](MIB_FACTS.md).

## Sanitization

Run the supported sanitizer before review:

```bash
niac snmp-walk sanitize \
  --input captured.walk \
  --output sanitized.walk
```

Then inspect the result for hostnames, addresses, contacts, locations, asset
tags, serial numbers, community strings, and private enterprise values. A
sanitizer result is evidence, not a substitute for review.

## Configuration

Reference a catalog fixture from the device SNMP configuration:

```yaml
devices:
  - name: access-switch-1
    type: switch
    ip_addresses:
      - 192.0.2.10
    snmp_config:
      community: public
      walk_file: examples/walks/cisco/catalyst-9300-ios-xe.walk
```

The loader rejects unresolved paths and paths outside managed configuration
roots.

## Pack walks

The scenario packs replay real recordings as the base of their firewalls,
hypervisor hosts, rack PDUs, UPSs, NAS units, Linux servers, wireless
controllers, office printers and OLTs. NIAC ships these walks in the binary as
`pack-*.walk` and installs them into the content library's `walks/` directory
every time the library opens. The `pack-` names belong to NIAC: a copy that
differs from the shipped walk, whether from an earlier release or edited by
hand, is replaced, so give a walk of your own another name.

[PACK_WALKS.md](PACK_WALKS.md) lists which pack device roles replay a walk and
why the rest are generated.

A `walk_file` that names a pack walk bare, such as
`pack-firewall-paloalto-pa5000.walk`, resolves to the configuration's own
directory first and to the content library's copy when that directory has
none. Any other name resolves only against the configuration's directory.

A pack walk carries the recorded device's operating data: vendor tables,
storage, processes, sensors and power readings. The scenario authors
everything that identifies a device, so each walk is prepared with these cut:

- the system group, ifTable, ifXTable and the IP, TCP and UDP tables;
- ENTITY-MIB, ENTITY-SENSOR-MIB and POWER-ETHERNET-MIB;
- LLDP and CDP neighbours, BRIDGE-MIB forwarding, the IEEE 802.1 bridge,
  Q-bridge and LLDP-V2 MIBs, and IEEE8023-LAG-MIB aggregators, all keyed by
  the recorded device's ports;
- the SNMP framework subtree (`1.3.6.1.6.3`): engine IDs, USM users, VACM and
  community tables;
- boot and process command lines (`hrSystemInitialLoadParameters`,
  `hrSWRunParameters`); and
- each recording's own vendor objects that name its model, version, serial
  number, contacts or management settings.

The device's walk then answers with the pack's name, description, location,
interfaces and chassis. A walk that carries no interfaces table leaves the
device's ifTable to its authored interfaces, as if it had no walk.

`cmd/niac-packwalk` prepares the walks from the shared demo catalog:

```bash
go run ./cmd/niac-packwalk -catalog ../niac-demo-catalog
```

It applies the cuts, renames the names a recorded site gave its own outlets
and hosts, runs the sanitizer, and refuses a result that still holds a cut
object, a credential, key material or a public address. The same check runs
over every shipped walk in `go test ./internal/packwalks`. A walk's header
holds only its provenance and the device it describes:

```text
# Source: captured
# Device: APC AP8641 metered-by-outlet rack PDU, AOS 6.7.2, sanitized capture
```

## Acceptance

Before merging a fixture:

1. validate its format;
2. verify sanitization;
3. start the profile in NIAC;
4. query it with the target SNMP client;
5. compare identity, interface, bridge, neighbor, and route tables; and
6. record any intentionally omitted trees.

For the routed CyberScope scenario, also confirm that Link-Live reports the
expected nearest switch, port, and VLAN from the same indexed data.

See [SNMP walk workflow](SNMP_WALKS.md) for capture and contribution guidance.
