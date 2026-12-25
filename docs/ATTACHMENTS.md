# Where testers attach

A tester plugged into a NIAC host should see what it would see plugged into a
real switch port: its own switch as the LLDP neighbour, an address from that
port's VLAN, the right gateway, and its MAC in that switch's forwarding table
on that port. This page explains how a scenario decides where that port is,
and walks through running several testers on one pack.

## Two cables

Every session has two cables, and only one of them moves.

**The real cable** runs from the NIAC host's NIC to a real switch port, or
straight into a tester. An administrator approves how it is used when first
starting on it (the Simulation page or `niac simulation start
--approve-interface`), or the operator does with `niac attachment-policy` or
`niac daemon --attachment-policy` (`direct`, `access:VLAN` or `trunk:VLANS`),
and a session's binding picks one approved policy at start. It is fixed for the
life of the session. A scenario cannot choose a host interface or a wire VLAN.

**The virtual cable** runs, inside the scenario, from whatever arrives on the
NIC to a port on a simulated device. That is the scenario's `attachments`
entry, and it is the only thing that moves.

The two carry separate VLANs:

| | Meaning | Set by | Changes when a tester moves? |
| --- | --- | --- | --- |
| Wire VLAN | the tag the host's frames carry upstream | the operator's attachment policy | No |
| Port VLAN | which network, DHCP scope and gateway the tester lands on | the scenario | Yes |

They never have to match. The generated packs put testers on the data VLAN
(210) whatever wire VLAN the session runs on, and the CT304 presentation packs
run on wire VLANs 200 through 205.

## The attachment pool

An attachment names either a whole network (`connect`) or a pool of free ports
(`at`). Use the pool. Each `at` entry is one device and its free ports, and a
pool may list several devices, so a tester can move from one access switch to
another without a restart. A network-scoped attachment makes every
device with an interface on that network a neighbour of the tester, so its
LLDP neighbour is whichever device owns the network's gateway, usually a core
switch several tiers from the cable.

```yaml
attachments:
  - name: cyberscope
    at:
      - device: MED-ACC-SW01
        ports:
          - GigabitEthernet1/0/43
          - GigabitEthernet1/0/44
          - GigabitEthernet1/0/45
          - GigabitEthernet1/0/46
      - device: MED-ACC-SW02
        ports:
          - GigabitEthernet1/0/43
          - GigabitEthernet1/0/44
    pins:
      - mac: "00:c0:17:00:00:01"
        device: MED-ACC-SW02
        interface: GigabitEthernet1/0/44
```

How a session uses it:

- **Every client gets its own port.** Each distinct source MAC seen on the
  wire takes the first free pool port, in the order the pool lists them
  (first device first) and the order clients are first seen,
  and keeps it until the session stops. A client silent for five minutes ages
  out of the client list.
- **Pins come first.** A pinned MAC always gets its pin, and no other client
  takes a pinned port.
- **The port decides the network.** A pool port's VLAN, followed through the
  switch's uplinks to the device that routes that VLAN, picks the DHCP scope
  and gateway. Every port of one pool must land on the same network: the
  access switches of one site do, so one pool can span them, but two sites
  are two networks, and the compile refuses such a pool with
  `attachment_pool_networks_differ`. A tester moved to another site would keep
  the lease from the first, and the clients share the host's NIC, so there is
  no per-client link to drop that would make it ask for a new one.
- **The switch reports what is plugged in.** A spare port reads `notconnect`
  (up administratively, down operationally) until a client is placed on it.
  The forwarding table of the switch carrying that port then reports the
  client's MAC on it, and no other device reports it.
- **Only one switch speaks discovery at the clients**: the one carrying the
  port of the first client placed. It is the one device that sends LLDP, CDP,
  EDP, FDP or STP at the wire. All clients share that one wire, so they all
  hear the same advertisement, which names that port.
- **When the pool is full**, a further client gets no port: the client list
  shows it without one, and the daemon logs `Attachment pool full`.

Every generated pack offers a four-port pool (`GigabitEthernet1/0/43` to
`1/0/46`, data VLAN 210) on every access switch, and `TenGigabitEthernet1/0/43`
to `1/0/46` on the servers VLAN on every server switch. Its attachment, named
`cyberscope`, lists the pools of every access switch at the first site, first
access switch first, so an unpinned tester lands there and a pin can move it to
any other access switch of that site.

Author the pool in the wizard's **Networks** step (**Spare ports on one or more
devices**, then **Add a device** for each further switch) or in YAML; see the [authoring guide](AUTHORING_GUIDE.md#addressing-networks-interfaces-and-attachments).

## Moving a tester

Moving a client to another port of its pool, on the same switch or another
one, is a pin, and it happens on the running session:

- **Web UI:** **Attached clients** on the Simulation page, or **Tester ports**
  in a pool switch's details on the Topology page. Pick the client and a free
  port, then **Move client**.
- **API:** `POST /api/v1/sessions/{id}/pins` with
  `{"mac": "...", "device": "...", "interface": "..."}`. See the
  [REST API](REST_API.md) for the errors it returns.

The pin is written into the scenario file the session runs, so the client stays
on its new port across restarts. The session is not restarted: every other
client keeps its port and lease, the session keeps its binding and wire tag,
and other sessions on the same NIC are not touched. The port the client left
returns to `notconnect`. A move to another switch also takes the client out of
the old switch's forwarding table, and LLDP then names the new switch if the
moved client was the first one placed.

## Approving an interface

A policy is the operator's decision about which NIC a client may drive. It has
three sources: a root-owned policy file, `--attachment-policy` flags, and an
administrator approving an interface when starting on it. Every scenario needs
an approved binding, a flat one included, and loopback is no exception. A start
on an interface with no matching policy fails preflight and start with
`attachment_policy_denied`, and the message names the interface and the ways to
approve it. A saved session whose interface is no longer approved fails recovery
with the same reason.

### From the Simulation page or `niac simulation start`

The Simulation page lists every interface on the host. Starting a scenario on
one no policy names yet asks an administrator once: "Allow NIAC to send
simulated traffic on en10? This puts simulated devices on that network." The
mode defaults to `direct`; pick `access` or `trunk` and their VLANs in the same
dialog when the scenario needs a tagged or access port. The daemon writes the
approval to its policy file, applies it at once (no restart), and logs
`event=attachment.approved` with the user, interface and mode. The next start
on that interface just runs.

Physical connection offers every mode (direct, access VLAN, trunk), starting on
the interface's approved one. Pick a binding the interface is not approved for
and Start runs preflight first; when the missing approval is all that stands in
the way, the same dialog asks for it, naming the approval it replaces. Direct
and the tagged modes replace each other, an access approval moves to the new
VLAN, and a trunk widens to carry it, so sessions on its other VLANs keep
theirs. The change applies at once. An approval that came from an
`--attachment-policy` flag cannot be replaced this way; remove the flag.

The CLI does the same: `niac simulation start -i en10 ...` asks on a terminal,
and `--approve-interface` approves without asking, in the start's
`--attachment-mode` (direct when none is named). Without a terminal or the flag
the start is refused with `interface_not_approved` and that hint.

Only an administrator can approve. In the web UI the dialog asks for the NIAC
password once more before the approval is recorded (a step-up, ADR 0010): a
signed-in session alone is not enough to put simulated traffic on a new
network. The CLI on the daemon's host needs no password, since reading its
credential already takes the daemon's account or root. An admin-scoped API
token cannot approve. The route is `POST /api/v1/attachment-policies`, behind
admin scope, CSRF and the step-up. Operator and viewer tokens see the interface marked "needs administrator
approval" and the CLI tells them to ask one. The interface must be one the host
really has; the name is checked against the host's interface list.

The daemon records an approval only in a file it would trust on its next start,
which root (SYSTEM or Administrators on Windows) must own. The macOS package and
the Windows service run the daemon as root and SYSTEM and write the file
themselves. The Linux package runs the daemon as the unprivileged `niac`
account. There, a small root helper writes the file for it: systemd starts
`niac-attachment-approve@.service` for each request on
`/run/niac-attachment-approve.sock`, a socket only root and the `niac` group
can open. The helper accepts one request line from the `niac` account and
nothing else: `add`, `replace`, `remove` or `change`, followed by
`INTERFACE=MODE` policies. It checks that an interface it approves exists on the
host and that the result is consistent, edits the file, and journals the
request (`journalctl -u 'niac-attachment-approve@*'`).
[ADR 0011](adr/0011-root-approval-helper.md) explains the design.

A daemon with neither (a foreground daemon run as a user, or the Docker image)
refuses the change with `permission_denied` and the
`sudo niac attachment-policy` line below that makes it. On a Linux host where
`niac-attachment-approve.socket` is stopped, the approval is `unavailable` and
names `sudo systemctl enable --now niac-attachment-approve.socket`. A helper
that fails is `unavailable` too, and points at its journal and at the `sudo`
line.

Stopping or disabling the helper does not last, because NIAC's service starts it
again. To keep it off, also over upgrades, run
`sudo systemctl mask --now niac-attachment-approve.socket`.

### In Settings > Interfaces

An administrator manages every approval in **Settings > Interfaces**, with no
terminal and no restart. The tab lists each approved interface with its mode
and VLANs. **Approve an interface** picks one of the host's interfaces and a
mode. **Change** on a row switches that approval to another mode or other VLANs:
exactly what you pick, so narrowing a trunk narrows it. A change to `direct`
also takes the interface's other approvals with it, since direct owns the whole
port. **Remove** withdraws one approval. Each asks for the NIAC password again
(the step-up, ADR 0010), applies at once, and is logged as
`event=attachment.approved`, `attachment.changed` or `attachment.removed` with
the user. A scenario already running on an interface keeps running; approval is
checked when a scenario starts. An approval that came from an
`--attachment-policy` flag is marked as such and has no Change or Remove: only
the daemon's command line changes it. Operators and viewers see the list
without the actions.

The routes are `PUT /api/v1/attachment-policies` (`{"from": …, "to": …}`) and
`DELETE /api/v1/attachment-policies` (the policy as the list shows it), behind
the same admin scope, CSRF and step-up as an approval.

### With `niac attachment-policy`

Approve an interface with the CLI; the running daemon applies it within a few
seconds:

```bash
sudo niac attachment-policy add en16=direct          # or eth0=access:200, eth0=trunk:200,201
sudo niac attachment-policy add --replace en16=trunk:200   # swap every policy for en16
sudo niac attachment-policy list
sudo niac attachment-policy remove en16=direct       # one policy
sudo niac attachment-policy remove en16              # every policy for en16
```

`add` and `remove` edit the file in place (keeping your comments) and must run
as root, or from an elevated shell on Windows; run as anyone else they print
the `sudo` command to use. `list` reads the file, so it needs whatever access
the directory gives: any user on macOS, root or the `niac` account on Linux,
where the package makes `/etc/niac` private. A policy that cannot sit beside
the interface's existing ones (`direct` beside anything else) is refused with
the `--replace` command that swaps them.

The daemon checks the file every two seconds and on SIGHUP, and applies a
change without a restart, so running scenarios keep running. A file it cannot
trust or parse, or one that contradicts its flags, changes nothing; the reason
is in the daemon log. A scenario already running on an interface the file no
longer approves keeps running until it stops.

| Install | Policy file |
| --- | --- |
| macOS package or `deploy/launchd` | `/usr/local/niac/attachment-policy.conf` |
| Linux package (systemd) | `/etc/niac/attachment-policy.conf` |
| Windows service | `%ProgramData%\NiAC\attachment-policy.conf` |
| Foreground | the path for your OS above |

The installers create the file if it is missing and never overwrite it, so an
upgrade keeps what you approved. The location is fixed per OS and does not
follow `HOME`, `XDG_DATA_HOME` or `NIAC_LIBRARY_ROOT`.

The file holds one policy per line in the flag syntax; blank lines and lines
starting with `#` are ignored:

```text
# lab NICs
en16=direct
eth0=trunk:200,201,202
eth0=access:210
```

**Trust.** The daemon uses the file only if no one but the operator account
could have written it: owned by root, a regular file, and not writable by group
or others (on Windows, owned by SYSTEM or Administrators with no write access
granted to anyone else). Anything else is ignored, with the reason and the fix
in the daemon log, and the daemon starts on its flags alone. A file the daemon
ignores can only approve less, never more.

**Flags and the file merge.** The daemon approves the union of its
`--attachment-policy` flags and the file. The same policy in both counts once.
A contradiction, such as `direct` on an interface the other source gives an
access policy, stops the daemon from starting, with the same message two
contradictory flags give. A file that is itself inconsistent or has a syntax
error is ignored whole rather than half-applied.

The value is `INTERFACE=direct`, `INTERFACE=access:VLAN` or
`INTERFACE=trunk:VLAN,...`, and a start must match the interface, the mode and
the VLAN exactly. One interface may hold a trunk policy plus an access policy
(the native VLAN), never `direct` together with anything else. Flags still work
where the file is awkward, for instance a foreground run:
`niac daemon --attachment-policy eth0=direct`. `GET /api/v1/attachment-policies`
lists what the running daemon approved from every source.

## Deployment shapes

The pool works the same in all three, because the scenario never sees the wire
tag:

1. **Tester straight into the NIC** (`direct`): untagged both ways.
2. **NIC in an upstream access port** (`access:VLAN`): the switch strips the
   tag, so NIAC sees untagged frames, as in shape 1.
3. **NIC on a trunk, several scenarios** (`trunk:VLANS`): each session owns
   one wire tag. Moving a tester inside one scenario changes that scenario's
   internal network, not its tag, so other scenarios never notice.

Two limits follow from the wire tag being how a frame finds its session:
two testers on the same tag always see the same scenario, and one tester
cannot see two scenarios at once.

## Runbook: three testers on one pack, move one to another switch

Runs on the lab: the hospital pack on CT304's wire VLAN 200, testers on pvm01.
It uses only the API and web UI and changes nothing on CT304 itself.

**Status: executed on CT304 2026-10-14 against NIAC 0.113.18; every step 4
pass criterion held.** That run found the two step 3 defects in #2651, both
fixed since.

### 1. Start the pack

From a checkout, with the daemon token for CT304:

```bash
export NIAC_URL=https://10.44.40.22:8445
export NIAC_API_TOKEN=...
scripts/lab/acceptance.sh hospital
```

The session id is `hospital`. Its pool is `GigabitEthernet1/0/43` to `1/0/46`
on each of `MED-ACC-SW01` to `MED-ACC-SW08`, all on `med-data`
(`10.51.210.0/24`). Unpinned clients fill `MED-ACC-SW01` first.

### 2. Attach three testers

Tester one is the CyberScope or the EtherScope on a wired profile for VLAN
200; run an AutoTest so it DHCPs. Testers two and three are network namespaces on pvm01, each with its
own MAC on wire VLAN 200. `vmbr0.200` is a VLAN 200 sub-interface of `vmbr0`;
create it as in the Link-Live runbook's tester rig if it does not exist.

Give each namespace its own `resolv.conf` before `dhclient` runs. A namespace
shares the host's `/etc`, so without one `dhclient` writes the pack's DNS
server into pvm01's own `/etc/resolv.conf`. On 2026-10-14 that cut pvm01 off
from every `msn.lab` name, Proxmox single sign-on included, until it was
restored by hand.

```bash
for n in 2 3; do
  ip netns add tester$n
  mkdir -p /etc/netns/tester$n
  touch /etc/netns/tester$n/resolv.conf
  ip link add link vmbr0.200 name t$n type macvlan mode bridge
  ip link set t$n address 02:00:00:5a:00:0$n netns tester$n
  ip -n tester$n link set t$n up
  ip netns exec tester$n dhclient -v t$n
done
```

### 3. Check where each landed

```bash
curl -sk -H "Authorization: Bearer $NIAC_API_TOKEN" \
  "$NIAC_URL/api/v1/sessions/hospital/clients" | jq '.[] | {mac, ip, device, interface}'
```

Expect each tester on its own pool port, `MED-ACC-SW01` first, and `ip`
holding its `10.51.210.x` lease.

Every station that sends on wire VLAN 200 is a client as far as the pack can
tell, so keep the tag to testers. Spanning tree, LLDP and CDP from the uplink
take no port, but an IP interface on the tag does: in the 2026-10-14 run
pvm01's `vmbr0.200` and a Ubiquiti device each took a port ahead of the
testers. When step 2 creates `vmbr0.200`, run
`sysctl -w net.ipv6.conf.vmbr0/200.disable_ipv6=1` before bringing it up so it
stays silent, and give nothing else an address on the tag. A station that
does arrive first pushes the testers along the pool, so read `device` and
`interface` from this list rather than assuming `MED-ACC-SW01`.

Confirm each switch agrees, from a tester. `MED-ACC-SW01` is `10.51.200.21`,
`MED-ACC-SW02` is `10.51.200.22`:

```bash
ip netns exec tester2 snmpwalk -v2c -c NetAllyDemo 10.51.200.21 \
  1.3.6.1.2.1.17.7.1.2.2.1.2
```

Each tester MAC appears exactly once, on the switch and port the list names. On
the CyberScope, the LLDP neighbour is the switch it landed on.

### 4. Move one to another switch

Move tester three to a switch it is not on. On CT304 that was `MED-ACC-SW03`
`GigabitEthernet1/0/43`, which no client had reached. Use **Attached clients**
or:

```bash
csrf=$(curl -sk -H "Authorization: Bearer $NIAC_API_TOKEN" \
  "$NIAC_URL/api/v1/csrf-token" | jq -r .token)
curl -sk -X POST -H "Authorization: Bearer $NIAC_API_TOKEN" \
  -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
  -d '{"mac":"02:00:00:5a:00:03","device":"MED-ACC-SW03","interface":"GigabitEthernet1/0/43"}' \
  "$NIAC_URL/api/v1/sessions/hospital/pins"
```

Then repeat step 3, and walk `MED-ACC-SW03` too:

```bash
ip netns exec tester2 snmpwalk -v2c -c NetAllyDemo 10.51.200.23 \
  1.3.6.1.2.1.17.7.1.2.2.1.2
```

Pass criteria:

- tester three is on `MED-ACC-SW03` `GigabitEthernet1/0/43`: that switch's
  forwarding table reports its MAC there, and the switch it left no longer
  reports it at all;
- the port it left reads `notconnect` (`ifOperStatus` down);
- tester three kept its `10.51.210.x` lease: both switches sit on `med-data`,
  so the lease is still valid;
- testers one and two kept their ports and addresses;
- the session was not restarted: `packets_sent` in
  `GET /api/v1/sessions/hospital/runtime` kept counting up rather than starting
  again from zero.

### 5. Clean up

```bash
for n in 2 3; do
  ip netns pids tester$n | xargs -r kill
  ip netns del tester$n
  rm -r /etc/netns/tester$n
done
scripts/lab/acceptance.sh hospital
```

Re-running the acceptance script regenerates the pack, which drops the pin
written in step 4.
