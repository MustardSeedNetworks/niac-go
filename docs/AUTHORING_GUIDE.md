# Authoring a NIAC scenario

This guide is for writing a NIAC configuration by hand. It covers the whole
vocabulary, the rules that are not obvious from the field names, and one
complete scenario you can copy.

Every field's own rule lives in `docs/schemas/niac.schema.json`, generated from
the Go structs in `internal/converter/types.go`. That schema is the single
source: this guide, the YAML editor's completion and the device editor's
per-field help all read from it. If a rule here disagrees with the schema, the
schema is right and this guide is a bug.

## Contents

- [Before you start](#before-you-start)
- [The shortest useful config](#the-shortest-useful-config)
- [The complete example](#the-complete-example)
- [Identity: name, type, mac and vendor](#identity-name-type-mac-and-vendor)
- [Addressing: networks, interfaces and attachments](#addressing-networks-interfaces-and-attachments)
- [Links and topology](#links-and-topology)
- [PoE: who supplies power and who draws it](#poe-who-supplies-power-and-who-draws-it)
- [Services](#services)
- [Faults the scenario starts in](#faults-the-scenario-starts-in)
- [Behaviour timelines](#behaviour-timelines)
- [Rules that cost people a round trip](#rules-that-cost-people-a-round-trip)
- [Validating your work](#validating-your-work)

## Before you start

Point your editor at the schema and it will complete field names and closed
vocabularies as you type. Put this on the first line of your config:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/MustardSeedNetworks/niac-go/main/docs/schemas/niac.schema.json
```

The loader is strict: an unknown key is an error, not a warning. A misspelled
field does not silently do nothing, which is deliberate — silently dropping a
key is how an authored value goes missing at replay time.

## The shortest useful config

One device that answers ping and SNMP:

```yaml
devices:
  - name: lab-sw-01
    type: switch
    mac: "00:1A:2B:00:00:01"
    ips:
      - "10.0.0.2"
    icmp:
      enabled: true
    snmp_agent:
      enabled: true
      community: public
      sysname: lab-sw-01
      sysdescr: "Lab switch"
```

That is a complete, valid scenario. Everything below adds realism to it.

## The complete example

The scenario below is a clinic branch office: one router, one access switch,
two servers, two workstations and an access point. It is kept in the repository
as [`docs/examples/clinic-branch.yaml`](examples/clinic-branch.yaml) and is
validated on every CI run, so it never drifts from the loader.

It is annotated here section by section. Read it top to bottom and you have
seen most of the vocabulary in use.

### Networks

Networks declare the routed IPv4 space. `virtual_vlan` tags a network's frames
when it is carried on a trunk; omit it for an untagged network.

```yaml
networks:
  - name: clinic-lan
    subnet: 10.20.0.0/24
  - name: clinic-mgmt
    subnet: 10.20.99.0/24
    virtual_vlan: 99
```

### Attachments

An attachment is how a network reaches the host. `name` labels the attachment —
it is what a session's binding selects at start time — and `connect` names the
network being exposed. These are easy to read backwards.

```yaml
attachments:
  - name: tester
    connect: clinic-lan
```

### The router

Note `vendor` with `mac_suffix` rather than an explicit `mac`, the `ttl` block
written as an object, and the DHCP pool sitting inside `clinic-lan`.

```yaml
devices:
  - name: clinic-rtr-01
    type: router
    vendor: cisco
    mac_suffix: 1
    ips:
      - "10.20.0.1"
      - "10.20.99.1"
    ttl:
      ttl: 255
    icmp:
      enabled: true
    lldp:
      enabled: true
      system_description: "Cisco ISR 1100 clinic edge"
      port_description: "GigabitEthernet0/0/1"
    snmp_agent:
      enabled: true
      community: msn_public
      sysname: clinic-rtr-01
      sysdescr: "Cisco IOS XE Software, ISR1100 17.9.4a"
      syslocation: "Clinic branch, comms closet"
      syscontact: "netops@clinic.example"
    dhcp:
      pool_start: "10.20.0.100"
      pool_end: "10.20.0.199"
      subnet_mask: "255.255.255.0"
      router: "10.20.0.1"
      domain_name_servers:
        - "10.20.0.10"
        - "10.20.0.1"
    dns:
      forward_records:
        - name: "rtr.clinic.example"
          ip: "10.20.0.1"
    interfaces:
      - name: GigabitEthernet0/0/1
        speed: 1000
        duplex: full
        admin_status: up
        oper_status: up
        network: clinic-lan
        address: 10.20.0.1/24
        description: "to clinic-sw-01 Gi1/0/24"
    trunk_ports:
      - interface: GigabitEthernet0/0/1
        vlans: [99]
        native_vlan: 1
        remote_device: clinic-sw-01
        remote_interface: GigabitEthernet1/0/24
```

### A host-facing switch port

The uplink above is a trunk: it carries VLAN 99 tagged and VLAN 1 untagged. A
port facing a single host is an access port — a `native_vlan` and no `vlans`:

```yaml
devices:
  - name: clinic-sw-01
    type: switch
    vendor: cisco
    mac_suffix: 2
    trunk_ports:
      - interface: GigabitEthernet1/0/1
        native_vlan: 1
        remote_device: clinic-srv-01
        remote_interface: eth0
```

### A server with SSH

The SSH password is never written in the config. `password_env` names an
environment variable whose name starts with `NIAC_SSH_`, which must be set in
the daemon's environment or the device will not start. `username` and `password_env` come as a pair.

`ssh: {enabled: true}` with neither serves SSH with no account: a client
completes key exchange, sees the host key and the `os_fingerprint.ssh_banner`
version string, and every login is refused. The scenario packs serve SSH this
way on their IOS XE devices, so a pack starts with no secret set.

```yaml
devices:
  - name: clinic-srv-01
    type: server
    vendor: dell
    mac_suffix: 16
    ips:
      - "10.20.0.10"
    http:
      enabled: true
      server_name: "nginx/1.24.0"
    ssh:
      enabled: true
      username: "admin"
      password_env: "NIAC_SSH_PASSWORD"
```

## Identity: name, type, mac and vendor

`name` is the device's identity everywhere else in the file — behaviour phases,
`trunk_ports.remote_device` and the topology graph all refer to it. It is
read-only once the device exists: the daemon takes a device's name from the URL,
so renaming through the editor is not supported.

`type` selects the persona: which MIBs it serves, which icon topology draws and
how a scanner classifies it. The vocabulary hyphenates:

```text
router  switch  layer3-switch  ap  access-point  firewall
server  host  workstation  iot  printer  voip-phone
```

`access_point` and `voip_phone` — with underscores — are not in it and are
rejected.

A device needs a MAC address, from exactly one of two sources:

- `mac: "00:1A:2B:20:00:20"` states it outright.
- `vendor: cisco` derives it from a vendor OUI.

They are mutually exclusive; setting both is an error. When using `vendor`, set
`mac_suffix` as well — it supplies the low 24 bits. Without it, every device of
the same vendor collides on the same address, ending `:00:00:00`.

## Addressing: networks, interfaces and attachments

There are two ways to give a device an address, and they are not interchangeable:

- `ips: ["10.20.0.10"]` — bare addresses, for a device you are not modelling
  port by port.
- `interfaces[].address: 10.20.0.1/24` — a prefix, on a modelled port.

An interface address is always written as a prefix. When the interface also
names a `network`, the address must fall inside that network's subnet **and
carry the same prefix length**: a `/32` host address on a `/24` network is
refused.

A network can also carry an IPv6 prefix in `subnet_v6`, and an interface on it
an `address_v6` beside its IPv4 `address`. The same rules apply: a prefix, inside
the network's `subnet_v6`, with the same prefix length. The prefix must be
global or unique-local unicast, and an interface cannot take the all-zero
subnet-router anycast address (a `/127` link may). The fabric validates these
and reports them in the session topology. In a session, neighbour discovery
answers only for addresses on the attachment network (and the link-local
address of a device there). Any other `address_v6` is off-link: it answers
only through a router on the attachment network, over a network that one of
that router's interfaces numbers or an IPv6 static route it carries. An IPv6
route is written like an IPv4 one: an IPv6 `destination` (`::/0` for a
default), and a `next_hop` that is a peer's `address_v6` on the `via`
interface's IPv6 network. Link-local next hops are not supported. IPv6 routes
are reported in the session topology but are not in the device's route table,
its `show ip route` or its SNMP route tables, which are IPv4.

A router that authors `icmpv6.router_advertisement` without `prefix_info`
advertises the prefix of its `address_v6` on the attachment network, so a core
with an SVI per VLAN advertises the tester's VLAN and not its first one. The
scenario packs are dual-stack this way: each site has a `2001:db8:<octet>::/48`
(the site's IPv4 second octet), a `/64` per VLAN and transit, IPv6 host IDs
that repeat the IPv4 ones, router advertisements from the core SVIs, and `::/0`
and site routes from the cores out to the WAN edge.

```yaml
networks:
  - name: clinic-lan
    subnet: 10.20.0.0/24
    subnet_v6: 2001:db8:20::/64
devices:
  - name: clinic-rtr-01
    interfaces:
      - name: GigabitEthernet0/0/1
        network: clinic-lan
        address: 10.20.0.1/24
        address_v6: 2001:db8:20::1/64
    routes:
      - destination: 2001:db8:30::/48
        via: GigabitEthernet0/0/1
        next_hop: 2001:db8:20::2
```

Attachments bind a network to the host. Preflight decides whether the host
interface may actually carry it, and reports `attachment_policy_denied` or
`host_interface_unavailable`. `niac validate` has no host binding and cannot
check those, which is why a file can validate and still fail preflight.

An attachment can instead name a pool of free ports with `at`, which is where
a tester really plugs in. Each entry is one device and its free ports; list
several access switches of one site and a pin can move a tester between them
on the running session. Every port must land on the same network. Each client
MAC seen on the wire takes a port of its own, in first-seen order, and keeps it
until the session stops; `pins` fix a MAC to one port. The port's VLAN decides
which network, DHCP scope and gateway the client gets. Only the switch carrying
the first placed client's port, or the port the next client will get, sends
LLDP, CDP, EDP, FDP or STP at the clients, and it names that port. All clients
share one wire, so they all hear that one advertisement.
[Where testers attach](ATTACHMENTS.md) covers the model, moving a tester, and
a lab runbook.

```yaml
attachments:
  - name: cyberscope
    at:
      - device: MED-ACC-SW01
        ports: [GigabitEthernet1/0/43, GigabitEthernet1/0/44]
      - device: MED-ACC-SW02
        ports: [GigabitEthernet1/0/43, GigabitEthernet1/0/44]
    pins:
      - mac: "00:c0:17:00:00:01"
        device: MED-ACC-SW02
        interface: GigabitEthernet1/0/44
```

## Links and topology

There is no `links:` section. A topology edge exists because a `trunk_port`
names a `remote_device`. There are three shapes:

| Shape | How to author it | Used for |
| --- | --- | --- |
| Trunk | `vlans: [...]`, optionally `native_vlan` | Switch-to-switch, switch-to-router uplinks |
| Access | `native_vlan: N`, no `vlans` | A port facing a single host |
| Routed | neither, on a `router`, `firewall` or `layer3-switch` | Router-to-router links |

A port on a switch that declares neither tagged nor native VLANs is warned
about, because it is almost always an unfinished access port.

`port_channels` bundle member interfaces into a LAG but draw no edge on their
own. The edge comes from a `trunk_port` whose `interface` is
`port-channel<id>`. In SNMP the bundle is its own interface, `ifType` 161
(`ieee8023adLag`), whose speed is the sum of its members, and `ifStackTable`
lists it over each member. LLDP and CDP run per physical link, so the
neighbour tables list the peer on each member port, never on the bundle. A
member pairs with the peer bundle's member at the same position in `members`,
so list both ends in cabling order. The built-in packs join each distribution
switch to each core switch this way, over two members on separate line cards.

## PoE: who supplies power and who draws it

Power is authored in two halves, on two devices, and neither repeats the other.

The switch declares the budget it can supply. That is all it declares: it does
not list which ports are powered, because that follows from what is attached.

```yaml
devices:
  - name: clinic-sw-01
    type: switch
    vendor: cisco
    mac_suffix: 2
    poe:
      budget_watts: 740          # 4-4320; what the PSE can supply in total
      usage_threshold_percent: 80  # optional, 1-99; defaults to 80
    trunk_ports:
      - interface: GigabitEthernet1/0/1
        native_vlan: 1
        remote_device: clinic-phone-01
```

The powered device declares what it draws, in its LLDP-MED power TLV — the same
advertisement a discovery tool decodes off the wire:

```yaml
devices:
  - name: clinic-phone-01
    type: voip-phone
    vendor: cisco
    mac_suffix: 40
    lldp:
      enabled: true
      med:
        device_type: endpoint_class3
        power:
          device_type: pd        # "pd" draws power; "pse" supplies it
          source: pse
          priority: high
          value_tenth_watts: 65  # 6.5 W, the TLV's own unit
```

A tester then walks POWER-ETHERNET-MIB (RFC 3621) on the switch and reads the
budget, the consumption it adds up to, and per port whether power is being
delivered, searching or faulted. `value_tenth_watts` also decides the port's
reported power class.

Two things to know:

- The switch's ports come from `trunk_ports`, so a powered device only shows as
  delivering power when a `trunk_ports` entry names it as the `remote_device`.
- `niac validate` fails a config whose attached devices draw more than the
  budget. A real switch would deny power to the last port rather than power it,
  so an over-subscribed scenario replays a device you meant to be up as one that
  never comes up.

## Wi-Fi: the radios of an access point

An `ap` with no `wifi` block is an Ethernet host with a wireless-sounding
device type: it answers nothing about a radio. The block is what makes it an
access point to an NMS.

```yaml
devices:
  - name: clinic-ap-01
    type: ap
    vendor: cisco
    mac_suffix: 30
    interfaces:
      - name: Dot11Radio0
        type: ieee80211        # required: the dot11 tables are keyed by this
      - name: Dot11Radio1      # interface's ifIndex
        type: ieee80211
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: clinic-corp
          bssid: "00:0c:ce:88:23:c7"   # the radio's own MAC
          band: 2.4GHz                 # 2.4GHz, 5GHz or 6GHz
          channel: 6                   # in the band's own numbering
          tx_power_dbm: 17             # 1-30
        - interface: Dot11Radio1
          ssid: clinic-corp
          bssid: "00:0c:ce:88:23:c8"
          band: 5GHz
          channel: 149
          tx_power_dbm: 20
```

A tester then walks IEEE802dot11-MIB (the `1.2.840.10036` tree, not a mib-2
subtree) and reads the SSID, the radio's address, its PHY type, its transmit
power and its channel — each row at the ifIndex of the radio interface, so the
radio correlates with the port a discovery tool already knows.

Three things to know:

- **One SSID per radio.** The standard MIB carries a single `dot11DesiredSSID`
  per interface and has no BSS table, so a second SSID on one radio has nowhere
  to be reported. Multi-BSS waits for the vendor MIB families.
- **The BSSID is the radio's address everywhere.** It is what IF-MIB reports as
  that interface's `ifPhysAddress` as well, because a radio with two addresses
  is a finding a tester would raise. It must be unique across the scenario.
- **The band decides which object carries the channel**: 2.4 GHz answers
  `dot11CurrentChannel` from the DSSS table, 5 and 6 GHz answer
  `dot11CurrentFrequency` from the OFDM table. That is the MIB's own split, and
  it is what a real AP capture does.
- **The ifIndex is not the radio's position in the list.** A device's trunk
  ports are numbered before its authored interfaces, so an access point with a
  trunked uplink holds ifIndex 1 on that uplink and its radios start at 2. Read
  the ifIndex from IF-MIB rather than counting the `interfaces:` entries.

### The stations associated to a radio

A radio with no `clients` is a radio nobody is on, which is a thing an AP says
all the time. Authoring them is how a tester sees who is there:

```yaml
devices:
  - name: clinic-ap-01
    type: ap
    vendor: cisco
    mac_suffix: 30
    interfaces:
      - name: Dot11Radio0
        type: ieee80211
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: clinic-corp
          bssid: "00:0c:ce:88:23:c7"
          band: 2.4GHz
          channel: 6
          tx_power_dbm: 17
          clients:
            - mac: "02:c0:17:a4:03:6b"      # the station's own address
              ip_address: 10.20.220.51
              associated_seconds: 115286    # how long it has been on
              signal_dbm: -55               # -100 to -20
              signal_quality_pct: 83        # 1 to 100
```

These are read from CISCO-DOT11-ASSOCIATION-MIB (`1.3.6.1.4.1.9.9.273`), not
from IEEE802dot11-MIB: the standard MIB says what a radio _is_ and has no
client table at all, so a vendor family is the only surface that can report a
station. Each row is keyed by the radio's ifIndex, the SSID the station
associated on, and the station's own MAC. A station is authored on one radio
of the whole scenario: it is associated to one at a time, and moving it is what
a [roam](#roaming-a-station) does.

Two things to know:

- **Signal quality, not SNR.** The MIB has `cDot11ClientSigQuality`, a
  percentage, and no signal-to-noise object. SNR is not something this surface
  can say, so it is authored as the quality the MIB defines rather than
  derived from a noise floor nothing measures.
- **Only what the capture proves is served.** The AIR-AP1200 walk in the
  corpus answers the rate sets, the association identifier and the cipher
  columns too. Nothing authors them, and a plausible default in a discovery
  tool's report is worse than a gap.

### The controller an AP joined

A lightweight AP is reported by the controller it joined, not by itself. Name
the controller on the AP:

```yaml
devices:
  - name: clinic-wlc-01
    type: server
    vendor: cisco
    mac_suffix: 21
  - name: clinic-ap-01
    type: ap
    vendor: cisco
    mac_suffix: 30
    interfaces:
      - name: Dot11Radio0
        type: ieee80211
    wifi:
      controller: clinic-wlc-01   # a device of this scenario
      radios:
        - interface: Dot11Radio0
          ssid: clinic-corp
          bssid: "00:0c:ce:88:23:c7"
          band: 2.4GHz
          channel: 6
          tx_power_dbm: 17
```

The controller then answers AIRESPACE-WIRELESS-MIB (`1.3.6.1.4.1.14179`), the
tables an NMS walks on a Cisco controller: `bsnAPTable` holds one row per
joined AP, keyed by the AP's MAC, with its name, location, model, address,
radio count and associated status. `bsnMobileStationTable` holds one row per
client of those APs, keyed by the station's MAC, with its address, SSID, the
AP's MAC and the radio's slot. The slot is the radio's position in `radios`,
counted from 0. A controller nobody names answers none of this, and a
controller whose walk captures the tree keeps the captured rows.

Three things to know:

- **APs on other VLANs still count.** A controller reaches its APs over the
  routed network, so the AP and the controller may sit in different segments.
- **One row per station.** The station table is keyed by the station's MAC
  alone, so a roam moves its row's AP and slot columns rather than adding a
  row.
- **Only what the capture proves is served.** The controller captures in the
  corpus also answer the AP's serial number, boot version and forty more
  columns. Nothing authors them, so they are not served.

### Putting a radio on the air

On Linux, a radio of the scenario can use a real Wi-Fi adapter, so that a tester
sees the access point in a scan with the SSID, BSSID and channel you authored:

```bash
niac simulation start -i eth0 --config clinic.yaml \
  --radio clinic-ap-01/Dot11Radio0=wlan1
```

Give `--radio` once per radio, each with an adapter of its own. Radios you don't
assign stay in the model and in SNMP. `niac simulation preflight` takes the same
option and checks the assignment and the adapter without changing it. Whether the
channel is allowed and the radio is switched on shows at the start.

- **Everyone in range sees the network and can join it.** It has no password, and
  a start warns about that. So the adapter needs the same administrator approval
  as an interface (`wlan1=direct`, see
  [Approving an interface](ATTACHMENTS.md#approving-an-interface)). Use a network
  name that nobody nearby uses: devices join a known open name by themselves.
- **Real clients show in SNMP**, on the access point and on its controller,
  beside the clients you authored, and syslog reports them coming and going.
  Their signal is measured when they join. Their IP address reads as unknown.
- **Clients use the simulated network** as a cabled tester does: they get an
  address from the scenario's DHCP server and reach every device it routes to.
  They keep the address when they roam to another access point of the scenario.
- **They reach nothing real.** What a client sends is only ever answered by the
  simulation. It does not get to the network on the cable, to another Wi-Fi
  client or to a program on this computer, and nothing gets back the other way.
  NIAC checks that this holds while the scenario runs: when another program
  removes what keeps them apart, the access point is taken off the air and the
  status says why. What `map_to_ip` and a DNS forwarder outside the scenario pass
  on to real computers is for wired clients only: a Wi-Fi client gets no answer
  from the first and "server failure" from the second. Nor does such an answer
  go over the air when a Wi-Fi client has taken the address of the wired client
  that asked: nobody gets it then.
- **Their traffic is not rate limited.** Someone in range who floods the access
  point can cost wired clients answers.
- **The access point must be on the network the start is attached to**, with an
  address of its own there. Any other radio is refused, because one session
  carries real traffic for one network.
- **A client belongs where it was last heard.** Plug the same address in by cable
  and it is answered there. Only cabled clients take a port of an attachment's
  port pool.
- **When an adapter is unplugged** or another program takes it, the status turns
  `degraded` and names the radio, at once or within half a minute. Its clients are
  gone, the rest of the session goes on. Stop and start it to get the radio back.
- **Who is turned away:** a client with a MAC address the scenario uses itself.
  An access point takes 64 clients and a scenario 256; then the one that joined
  first makes room. A client not heard for five minutes is
  asked whether it is still there, and removed when it does not answer.
- **NIAC never interrupts the host's own Wi-Fi.** An adapter that is connected,
  has an address or is listening in monitor mode is refused.
- **NetworkManager and systemd-networkd must leave interfaces named `niac*`
  alone.** NetworkManager turns the access point back into a client.
  systemd-networkd configures it when one of the host's `.network` files matches
  Wi-Fi interfaces or every interface. The Linux package installs
  `/usr/lib/NetworkManager/conf.d/90-niac.conf` and
  `/usr/lib/systemd/network/05-niac.network` for that. If you run NIAC another
  way, copy them from `deploy/networkmanager` and `deploy/networkd`, then run
  `systemctl reload NetworkManager` or `networkctl reload`. Your own adapter can
  stay managed. A start whose access point is taken over is refused with this
  reason.
- **The adapter comes back as it was**: same mode, address and link state, after
  a stop, after a start that fails, and at the next start after a crash.
- **NIAC never sets a Wi-Fi country.** Channels 1, 6 and 11 work everywhere. On
  5 GHz the kernel refuses to send until the host has a country that allows it;
  `iw reg get` shows it. Channels 52 to 144 are refused: they need a check for
  radar that NIAC does not do.
- **Transmit power** follows the scenario when the driver can set it for one
  interface. Otherwise the adapter keeps its own power, and the log says so.
- **Tested with virtual radios only so far**, not with a physical adapter.
- **6 GHz radios can be seen, not joined.** The access point announces Wi-Fi 6 on
  20 MHz, for indoor use, and scanners list it. A client that tries to join is
  turned away: 6 GHz needs WPA3 or enhanced open, and NIAC has neither. The host's
  country must allow an access point there, which that of the United States, for
  one, does not in Linux. Use channel 5, 21, 37 or another 16 further up, since
  many clients look only on those.
- **On macOS and Windows** a start with `--radio` is refused, since neither lets
  a program be an access point this way. The rest of the Wi-Fi model works there.

## Services

Each service is a block on the device. They are independent — a device can
serve any combination.

| Block | Serves | Note |
| --- | --- | --- |
| `snmp_agent` | SNMP v1/v2c | `walk_file` supplies every OID not overridden here; a bare `pack-*.walk` name resolves to the content library's copy ([pack walks](WALK_FILES.md#pack-walks)) |
| `snmpv3` | SNMP v3 USM | Independent of `snmp_agent` |
| `dhcp` | DHCP | Pool must sit inside a declared routed network; `scopes` serve relayed networks |
| `dns` | DNS A and PTR records | Records key the address as `ip` |
| `http`, `ftp`, `ssh` | Application listeners | Banners are what a scanner identifies; author one only from a capture or vendor documentation |
| `services` | Listeners without settings: `https`, `ipp`, `ldap`, `ldaps`, `mssql`, `mysql`, `opcua`, `postgresql`, `rtsp`, `smb` | A port that no block and no service names is closed ([ports](PROTOCOL_GUIDE.md#services-without-settings)) |
| `lldp`, `cdp`, `edp`, `fdp` | Discovery advertisement | Overrides the fleet-wide default |
| `mdns`, `netbios` | Name advertisement | How a host gets named without SNMP |
| `sip` | SIP `OPTIONS` on UDP 5060 | `user_agent` is how a scanner identifies a phone |
| `onvif` | WS-Discovery `Probe` on UDP 3702 | `name` and `hardware` are how a video system lists a camera |
| `jetdirect` | Raw printing on TCP 9100 | `pjl_id` is how a scanner identifies a PJL printer |
| `dicom` | DICOM association and `C-ECHO` on TCP 104 and 11112 | How a PACS and its modalities verify each other |
| `hl7` | HL7 MLLP acknowledgement on TCP 2575 | How an interface engine checks a clinical system is listening |
| `modbus` | Modbus/TCP register reads on TCP 502 | How a SCADA master or historian polls a controller; registers read zero |
| `ethernet_ip` | EtherNet/IP List Identity on TCP and UDP 44818 | How a commissioning tool or asset inventory names a controller |
| `icmp`, `icmpv6` | Ping, neighbour and router discovery | `icmp.enabled` is what makes a device pingable; `icmpv6.router_advertisement` advertises every `period` seconds from the device's link-local address |
| `stp` | Spanning tree | Bridge priority drives the root election |
| `iperf3`, `reflector` | Throughput testing | `reflector` has no enable flag — presence enables it |
| `os_fingerprint` | TCP/IP stack shaping | For fingerprinting scanners |
| `syslog` | RFC 5424 state messages | Needs at least one receiver |
| `flow_export` | NetFlow v9, IPFIX or sFlow(R) to a collector | Needs SNMP and at least one collector ([flow export](#flow-export)) |

Fleet-wide discovery defaults go at the top level. A device without its own
`lldp`, `cdp`, `edp` or `fdp` block takes the default for that protocol; its
own block overrides the default whole, `enabled: false` included:

```yaml
discovery_protocols:
  lldp:
    enabled: true
    interval: 30
```

`interval`, and `advertise_interval` in a device's block, is the seconds between
advertisements, from 1 to 3600. Without one, LLDP and CDP advertise every 15
seconds, EDP every 30 and FDP every 60. A `ttl` or `holdtime` that is not set
grows with the interval, so a neighbor does not drop the device in between.

### Flow export

A device with `flow_export` sends its traffic as flows to a collector on your
network. It is off until you turn it on, and flows go only to the addresses you
list: at most four a device, each a single host. At every start and reload the
log says for each device where its flows go.

```yaml
devices:
  - name: edge-1
    type: router
    mac: "02:00:00:00:00:01"
    ips: ["10.10.0.1"]
    snmp_agent:
      community: public
    flow_export:
      enabled: true
      collectors: ["10.10.0.9:2055"]
      format: netflow9        # or ipfix, which collectors usually take on 4739
      flows_per_second: 10
```

The flows are made from the interface counters that SNMP serves, once a minute,
and sent during the following minute. The first arrive about a minute after the
start. What to expect in the collector:

- **No such packets on the wire.** NIAC simulates the load of an interface in
  its counters and sends no traffic for it. The flows describe that load.
- **Incoming traffic only,** as most routers are set up, so a collector counts
  nothing twice. Per input interface the packets equal the change in
  `ifHCInUcastPkts`. The octets are lower than `ifHCInOctets` by the broadcast
  and multicast share and by 18 octets of Ethernet framing per packet.
- **Outgoing totals are close, not equal.** The output interface of a flow is
  chosen by how busy each interface is.
- **The two ends of a link differ.** Each device has its own load, so the same
  link shows different conversations on each side.
- **Addresses are those of the devices behind an interface,** as `trunk_ports`
  wire them. Where nothing is wired, they come from the documentation ranges
  198.51.100.0/24, 203.0.113.0/24 and 2001:db8::/32.
- **A port channel** is reported on its member interfaces.

`flows_per_second` says into about how many flows the traffic is split, not how
much traffic there is: fewer flows are larger ones. An interface with traffic
gets at least one. All devices of a simulation together send at most 1000 a
second, averaged over a minute and shared evenly. A flow counts once, however
many collectors the device sends it to. If a device has more busy
interfaces than its share of the limit allows flows, its quietest interfaces are
left out of the export. If the computer is too busy to keep up, flows that have
waited for more than a minute are dropped. NIAC logs each of these once: that the
limit applies, that interfaces are left out, that flows are dropped, and that a
collector cannot be reached.

For whoever sets up the collector:

- **Templates** are sent once a minute, ahead of the flows.
- **The export time** in every header is the end of the minute it covers, not
  when the datagram was sent.
- **After a reboot action** a device starts its numbering again, and the traffic
  since its last export is not reported.

#### sFlow(R)

With `format: sflow5` a device sends sFlow(R) version 5 instead: samples of its
packets, and its interface counters.

```yaml
devices:
  - name: access-1
    type: switch
    mac: "02:00:00:00:00:02"
    ips: ["10.10.0.2"]
    snmp_agent:
      community: public
    flow_export:
      enabled: true
      collectors: ["10.10.0.9:6343"]
      format: sflow5
      sampling: 1000          # one packet in a thousand
```

- **Packet totals are estimates,** as with a real switch: a collector multiplies
  the samples by the sampling rate. The interface counters are exact. They are
  what SNMP answers at that moment, and come about every 20 seconds for each
  interface.
- **A sample shows the headers of a packet** from one of the conversations behind
  the interface, or of a broadcast or multicast packet. The packets themselves
  are not on the wire. Where a broadcast or multicast packet left the device is
  given as unknown.
- **Samples leave within a second.** If the computer is too busy for that, older
  ones are dropped, and the samples say how many.
- **The limit** of 1000 a second for all devices together holds for samples too,
  but not for the counters. Each device that exports gets an even share. When a
  device would send more, it samples half as many packets, one in 2000 instead of
  one in 1000, until it fits. Every sample says the rate it was taken at. The
  device goes back to your setting when it reboots, at a reload or a new start.
  Switching a device from NetFlow or IPFIX to sFlow also changes the even share
  of the others, as all of them are counted together.
- **The settings are only here.** The device does not offer the sFlow(R) MIB, so
  a collector cannot turn sampling on or change it with SNMP.

sFlow is a registered trademark of InMon Corp.

### One DHCP server for several networks

A site usually runs one DHCP server and has each router interface relay its
network to it (`ip helper-address`). Author the relay on the router interface
as `dhcp_relay`, and the pool on the server as a `dhcp.scopes` entry:

```yaml
devices:
  - name: CORE-SW01
    type: router
    interfaces:
      - name: Vlan10
        network: data
        address: 10.1.10.1/24
      - name: Vlan220
        network: wifi-corp
        address: 10.1.220.1/24
        dhcp_relay: 10.1.10.5
  - name: DHCP01
    type: server
    interfaces:
      - name: eth0
        network: data
        address: 10.1.10.5/24
    dhcp:
      server_identifier: 10.1.10.5
      pool_start: 10.1.10.100
      pool_end: 10.1.10.199
      router: 10.1.10.1
      scopes:
        - pool_start: 10.1.220.100
          pool_end: 10.1.220.199
          router: 10.1.220.1
```

The top-level pool serves the server's own network, and each scope serves a
network the server has no interface on. A tester on `wifi-corp` gets an offer
from the `wifi-corp` scope with that network's mask. The offer arrives from
the relay's interface, carries the relay's address as `giaddr` and names
the server in option 54. The relay must be on a routing device, and the
scenario is refused when a scope has no relay or a relay names a server with no
scope on that network. When the relay's link, the route to the server or the
server's own link is down, the client gets no answer.

Every scope offers the server's `domain_name_servers`, primary first. Name two
resolvers that hold the same records so a tester's DNS test can fail over from
one to the other; the shipped packs give each site `DNS01` and `DNS02` for this.

## Faults the scenario starts in

A timeline describes a network that breaks on a schedule. Most of the time what
you want is a network that is _already_ broken — the condition a tool is meant
to find is true before anything is polled, with no operator action and no
waiting. Those are authored where they live.

An interface carries its own conditions:

```yaml
devices:
  - name: clinic-sw-01
    interfaces:
      - name: GigabitEthernet1/0/24
        address: 10.20.0.24/24
        speed: 1000
        faults:
          - type: fcs_errors
            value: 25
          - type: link_down
```

`fcs_errors`, `packet_discards`, `interface_errors` and `high_utilization` are
rates and take a `value` of 1 to 100. `link_down` and `poe_loss` take none: a
dead link has no magnitude, and writing a number there would invent one.

`high_utilization`, and the `utilization` of a timeline's traffic, say how busy
the interface is: they replace its `in_utilization` and `out_utilization` until
they are cleared. The octet and packet counters then go on from where they are,
and an interface that is down counts no traffic and no errors.

`link_down` and `poe_loss` take the whole cable down. The port at the far end
reads `ifOperStatus` down as well, both ends drop the LLDP or CDP neighbour and
the MAC address learned there, and each sends its own linkDown trap. A device
with no other path to the tester falls silent on every protocol, so an access
point that loses PoE stops answering. A device with a second uplink stays
reachable. Cables are read from `trunk_ports`; a device that names none is never
cut off. Clearing the fault brings both ends back together.

`poe_loss` arms only on a port whose POWER-ETHERNET-MIB row NIAC synthesizes:
an Ethernet port of a device with `poe:` that has no capture, or whose capture
carries no POWER-ETHERNET-MIB of its own. A port that supplies no power is
refused, because cutting it would read as `link_down`. So is a port of a
capture that carries its own PSE table: those rows are the capture's and do
not change, and no capture states how its vendor-numbered PSE port maps to an
interface. The refusal is `fault_no_pse_port`.

A device carries the service outcomes, which have no interface to be keyed by:

```yaml
devices:
  - name: clinic-dhcp-01
    faults:
      - type: dhcp_no_offer
        value: 100
```

`latency` is milliseconds and reaches 60000; every other device fault is a rate
and stops at 100.

Authored faults meet the same eligibility rules as an injected one: a counter
fault on an interface no agent reports, a PoE fault on a port supplying no
power, or a DNS fault on a device serving no DNS is refused and logged rather
than silently armed. They are the starting state, not a lock — an operator can
override or clear any of them at runtime, and a reload restores what the file
says.

## Behaviour timelines

A timeline drives traffic and faults on a schedule after the session starts.
Phase offsets are relative to the timeline, not to the previous phase, and
`repeat_count` is finite — there is no infinite repeat.

```yaml
behavior_timelines:
  - name: morning-load
    repeat_count: 3
    phases:
      - name: busy
        start_offset_ms: 0
        duration_ms: 60000
        traffic:
          - device: clinic-sw-01
            interface: GigabitEthernet1/0/24
            utilization: 80
        faults:
          - device: clinic-sw-01
            interface: GigabitEthernet1/0/6
            type: fcs_errors
            value: 5
```

A fault's scope is whether it names an `interface`. Named, it is one
interface's SNMP telemetry: `fcs_errors`, `packet_discards`,
`interface_errors` and `high_utilization`, each a rate of 1..100.

Omitted, it is a device-service outcome — the device answers differently
rather than counting differently — and the vocabulary is `dhcp_no_offer`,
`dns_nxdomain`, `dns_timeout` and `latency`. The first three are armed by any
value of 1 or more; `latency` is a delay in milliseconds, up to 60000.

```yaml
behavior_timelines:
  - name: dhcp-outage
    repeat_count: 1
    phases:
      - name: no-offer
        duration_ms: 15000
        reset: true
        faults:
          - device: clinic-dhcp-01
            type: dhcp_no_offer
            value: 1
```

Naming an interface on a device-scoped fault, or omitting one on an
interface-scoped fault, is refused when the config loads. A device fault
needs a device that runs the service it suppresses — a `dns_nxdomain` on a
device with no DNS records has nothing to make fail.

### Roaming a station

A roam moves an authored station from one access point to another that serves
the same SSID. With `reset`, the station roams back when the phase ends, so a
repeating timeline is a station going back and forth — here, 15 s of every
30 s on the second AP. The wizard's behaviour composer authors the same roams
with **Add station roam**, offering only stations that have a second access
point on their SSID:

```yaml
behavior_timelines:
  - name: ward-roaming
    repeat_count: 10
    phases:
      - name: on-ap-01
        duration_ms: 15000
        traffic:
          - device: clinic-sw-01
            interface: GigabitEthernet1/0/24
            utilization: 20
      - name: on-ap-02
        start_offset_ms: 15000
        duration_ms: 15000
        reset: true
        roams:
          - station: "02:c0:17:a4:03:6b"   # a client authored under a radio
            from: clinic-ap-01
            to: clinic-ap-02
```

Each half is reported where it happened. The new AP adds the station to its
association table under the radio serving that SSID, with its association time
restarted, and logs `STATION_ASSOCIATED`; the old AP drops it and logs
`STATION_ROAMED`. Both are syslog at informational, as Cisco logs
`%DOT11-6-ASSOC` and `%DOT11-6-ROAMED`, with the station's MAC as the target.
A controller both APs joined reports the station on the new AP.

A roam can name its cause. `cause: radio_down` takes down the radio the
station is on, before the station leaves it, so the old AP reports
`FAULT_UPDATED` and `LINK_DOWN` for the radio ahead of `STATION_ROAMED`, and
IF-MIB shows the radio down for the phase:

```yaml
behavior_timelines:
  - name: ward-radio-failure
    repeat_count: 1
    phases:
      - name: radio-down
        duration_ms: 15000
        reset: true
        roams:
          - station: "02:c0:17:a4:03:6b"
            from: clinic-ap-01
            to: clinic-ap-02
            cause: radio_down
```

With `reset`, the radio comes back up before the station returns, and the
station returns to that radio rather than to whichever of the AP's radios
serves the SSID first. The old AP must serve SNMP, which is checked when the
config loads: a radio that goes down where no poller can see it is not a
cause anyone could find. Only the stations a phase roams move. Roam every
station on the radio you take down, or the others stay listed on a radio that
is down.

`cause: tx_power_drop` keeps the radio up and lowers its transmit power to
`tx_power_dbm` before the station leaves, which is how a radio whose clients
drift away looks to a poller: IEEE802dot11-MIB's `dot11TxPowerLevel1` reports
the lower power, in milliwatts, for the phase. The power must be below every
radio on the old AP that serves the station's SSID, since which of them the
station is on decides at run time. `reset` restores the authored power before
the station returns. No syslog message is sent for the change, because no
captured AP logs one.

```yaml
behavior_timelines:
  - name: ward-radio-fade
    repeat_count: 1
    phases:
      - name: power-drop
        duration_ms: 15000
        reset: true
        roams:
          - station: "02:c0:17:a4:03:6b"
            from: clinic-ap-01
            to: clinic-ap-02
            cause: tx_power_drop
            tx_power_dbm: 8
```

Three things to know:

- **Where the station is decides at run time.** Both APs must serve the
  station's SSID, which is checked when the config loads. Whether the station
  is on `from` when the phase starts depends on the phases before it, so a
  roam from an AP the station has already left stops the timeline instead.
- **A station is one thing wherever it is.** Two timelines moving the same
  station at the same time are refused when the config loads, even when they
  name different APs.
- **No trap yet.** The corpus has no captured roam trap to read the
  notification's objects off, so roams are reported through syslog and the
  tables only.

## Rules that cost people a round trip

These are the ones that are not guessable from the field name.

| Rule | Wrong | Right |
| --- | --- | --- |
| `ttl` is an object, not an integer | `ttl: 64` | `ttl:` then `ttl: 64` |
| DNS records key the address as `ip` | `address: 10.0.0.1` | `ip: 10.0.0.1` |
| `mac` and `vendor` are exclusive | both set | one or the other |
| `vendor` needs a per-device suffix | `vendor: cisco` alone, twice | add `mac_suffix: 1`, `2` |
| Interface addresses are prefixes | `address: 10.20.0.1` | `address: 10.20.0.1/24` |
| Prefix length must match the network | `/32` on a `/24` network | `/24` |
| Access-point type is hyphenated | `type: access_point` | `type: ap` |
| Attachment `name` is a label | `name: clinic-lan` | `name: tester`, `connect: clinic-lan` |
| An SSH login needs a username and an env var | `username` alone | add `password_env`, or drop both to refuse every login |
| A DHCPv6 server has to be switched on | `dhcpv6:` without `enabled` | `enabled: true` |
| NetBIOS names are short | a 20-character name | 15 characters or fewer |
| Only one capture playback | two entries | one |
| `segments` and `devices` are exclusive | both populated | one or the other |
| Segments are not routed | `segments` next to `networks` or `attachments` | move the devices to the top level to route them, or run the segments as their own scenario |
| A segment's `config:` file is not routed | it declares `networks`, `attachments` or `segments` | run that scenario as its own session |
| A scenario holds one of each default | a segment's file states a different capture, discovery default or timeline of the same name | state it once |

## Validating your work

```bash
niac validate my-scenario.yaml
```

Validation runs the same fabric compile the daemon runs, so a file that
validates will load. What it cannot check is anything that depends on the host
binding — attachment policy and host interface availability — because it has no
binding. Those are reported by preflight instead:

```bash
curl -sk -X POST https://localhost:8445/api/v1/simulation/preflight \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  --data-binary @request.json
```

Both surfaces report the same diagnostic codes for anything config-scoped, so a
code you see in one means the same thing in the other.
