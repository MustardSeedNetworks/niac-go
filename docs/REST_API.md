# REST API & Web UI

NIAC exposes a REST API, Prometheus metrics endpoint, and bundled Web UI over its HTTPS daemon listener.

## Enabling the API

```bash
export NIAC_API_TOKEN="$(openssl rand -base64 32)"
niac daemon
```

Flags:

| Flag | Description |
| - | - |
| `--listen` | HTTPS address for REST API & Web UI (default: `127.0.0.1:8445`) |
| `--api-token` | Daemon bearer token (prefer `NIAC_API_TOKEN`) |
| `--cert-dir` | Directory containing the generated HTTPS certificate and key |
| `--tls-cert` / `--tls-key` | Operator certificate chain and key (PEM) to serve instead; both or neither (`NIAC_TLS_CERT` / `NIAC_TLS_KEY`) |
| `--public-origin` | HTTPS origin operators browse to (prefer `NIAC_PUBLIC_ORIGIN`); passkeys work only there (default: `https://localhost` on the bound port) |
| `--storage` | BoltDB location for run history (default: `~/.niac/niac.db`, set to `disabled` to opt out) |

Prometheus metrics share the daemon's HTTPS listener at `/metrics`; there is no separate metrics listener.

## Endpoints

| Method | Path | Description |
| - | - | - |
| `GET` | `/api/v1/api-tokens` | What in the token file does not work: why it does not load, or the entries NIAC cannot use. Administrators only |
| `GET` | `/api/v1/stats` | Live packet counters, interface info, NIAC version |
| `GET` | `/api/v1/devices` | Device inventory (type, IPs, enabled protocols) |
| `GET` | `/api/v1/history` | Recent runs persisted to BoltDB |
| `GET` | `/api/v1/config` | Active YAML config plus file metadata |
| `PUT` | `/api/v1/config` | Validate + persist new YAML config content |
| `GET` | `/api/v1/replay` | Current PCAP replay status |
| `POST`/`DELETE` | `/api/v1/replay` | Start or stop packet replay |
| `GET` | `/api/v1/alerts` | Current alert threshold + webhook |
| `PUT` | `/api/v1/alerts` | Update alert threshold/webhook |
| `GET` | `/api/v1/files?kind=walks\|pcaps` | List available SNMP walk or PCAP files |
| `GET` | `/api/v1/topology` | Topology graph: links, and each node's name, type, IPs, protocols and pack site |
| `GET` | `/api/v1/sessions` | Running simulation sessions a client can address |
| `GET` | `/api/v1/sessions/{id}/{resource}` | One session's runtime state — see below |
| `DELETE` | `/api/v1/sessions/{id}` | Stop that session. Answers `409` if its scenario is saved nowhere (see below) |
| `GET` | `/api/v1/scenario/packs` | Versioned presentation presets (hospital, warehouse, manufacturing, campus, retail, service-provider) plus the `enterprise-scale` stress preset |
| `GET` | `/api/v1/library/networks` | Library networks plus the scenarios shipped in the binary, listed with `source: example` (read-only; packs are generated on demand) |
| `POST` | `/api/v1/library/networks` | Save a network, or `{"copyFrom": "<example>", "name": "<optional>"}` to save an editable copy of a shipped example |
| `GET` | `/api/v1/scenario/profiles` | Reusable vendor, model, role, and discovery profiles |
| `POST` | `/api/v1/scenario/generate` | Generate deterministic validated YAML from sites and repeat controls |
| `PATCH` | `/api/v1/library/drafts/{name}/topology` | Apply one revision-safe topology edit to an isolated draft |
| `PUT` | `/api/v1/library/drafts/{name}/behaviors` | Replace a draft's deterministic behavior timelines |
| `GET` | `/api/v1/behaviors` | Current saved-timeline replay status |
| `GET` | `/api/v1/version` | Version information |
| `GET` | `/api/v1/errors` | Available error types and active error injections |
| `POST` | `/api/v1/errors` | Inject an interface fault or a device-service fault |
| `DELETE` | `/api/v1/errors` | Clear specific or all error injections |
| `GET` | `/metrics` | Prometheus metrics endpoint (see [Monitoring Guide](MONITORING.md)) |

Include `Authorization: Bearer <token>` or append `?token=<token>` when authentication is enabled.

### Scenario generation

`GET /api/v1/scenario/packs` returns the versioned composer presets with their
frozen manifests. The count is not restated here because it drifts: the packs
themselves are the list, and `/api/v1/scenario/packs` is how to read it. `GET /api/v1/scenario/profiles` returns
`profiles`, the role profiles used by the visual authoring flow, and `unread`, the
files of captured profiles that this version cannot use. `POST
/api/v1/scenario/generate` accepts camelCase sites, infrastructure counts,
endpoint repeat counts, a domain, an SNMP community, and an attachment name. It
returns portable YAML plus a manifest containing device, network, and link
counts and deterministic SHA-256 fingerprints over the device names, the
networks, the links, and the ifTable truth a collector polls.

Generation is side-effect free: it does not replace the active configuration,
start a simulation, or save a draft. The returned `content` can be reviewed and
then stored through the draft API. The generate route requires a read-write
token and a CSRF token.

Scenario packs carry only the logical attachment name used by the composer.
They cannot select a host interface, attachment mode, or access VLAN. Starting
the generated draft still runs the normal preflight against the current
operator-approved attachment policy.

### Draft behavior timelines

`PUT /api/v1/library/drafts/{name}/behaviors` replaces the named draft's saved
behavior timelines. Send the current quoted draft revision in `If-Match`.
Each timeline supplies a name, `startOffsetMs`, `repeatCount`, and bounded
phases with `startOffsetMs`, `durationMs`, and reset behavior. A phase carries
`traffic`, `faults`, one-shot `actions`, and `roams`; a roam names a `station`
MAC, the `from` and `to` access points, and optionally a `cause`
(`radio_down`, or `tx_power_drop` with `txPowerDbm`). The request replaces
every phase, so a field it omits is removed from the draft. The server
validates every device/interface target, every roam, and rejects overlapping
phases before persisting a new revision.

When that draft starts, NIAC replays the same transitions through authoritative
device state on every simulation restart. `GET /api/v1/behaviors` reports the
current replay state, active phases, and applied/total transition counts.

### Draft topology mutations

`PATCH /api/v1/library/drafts/{name}/topology` applies one `add_device`,
`connect`, `disconnect`, `move_device`, or `update_link` operation. Send the
current quoted draft revision in `If-Match`; the response contains the updated
draft and its new `ETag`. A stale revision answers `409 conflict` (reload the
draft and apply the change again); a missing `If-Match` answers `400
invalid_input` naming the `revision` field.

Connections name both device/interface endpoints. NIAC refuses missing,
non-physical, or already occupied ports and writes reciprocal `trunk_ports`
records so the local and remote interface identities cannot drift. Link VLAN,
native VLAN, and FDB-only properties are updated on both endpoints together.

```json
{
  "operation": "connect",
  "link": {
    "source": { "device": "core-1", "interface": "Ethernet1/1" },
    "target": { "device": "dist-1", "interface": "Ethernet1/49" },
    "properties": { "vlans": [200, 210], "native_vlan": 200 }
  }
}
```

The route requires a read-write token and CSRF protection. It replaces only the
named draft; it does not apply or restart the running simulation.

## Errors

Every failed request, whatever the endpoint, answers one JSON body (the fleet's
error shape, roots `pkg/apierr`):

```json
{
  "code": "interface_not_approved",
  "message": "interface \"feth0\" is not approved for direct attachment",
  "hint": "Approve it on the daemon host, then restart the daemon: `sudo niac attachment-policy add feth0=direct`",
  "field": "interface",
  "requestId": "4YISHTPNUXU2N6EWDI4ZNBP5UD",
  "details": [{ "field": "devices[1].mac (line 7)", "reason": "duplicate MAC address" }]
}
```

- `message` says what happened and why; `hint` is the next step, with the
  exact command in backticks when there is one.
- `field` names the input at fault. A refused CSRF token names the
  `X-CSRF-Token` header: fetch a fresh token from `/api/v1/csrf-token` and
  retry once.
- `details` lists each finding of an input-class failure (at most 50); a
  finding's `field` carries its source position, `field (line N, column M)` or
  `line N`, when the parser reported one.
- `text`, beside `message` and in a finding of `details`, names the sentence by
  `code` with its `values`, for a client that words it in another language. The
  English text is always there too.
- `requestId` matches the `X-Request-ID` response header and the `request_id`
  of the daemon log line that holds the cause. The cause itself is never sent.
- `retryAfter` (seconds, with a `Retry-After` header) accompanies
  `rate_limited`.

`code` is one of a closed set, and the status follows from it:

| `code` | Status | Meaning |
| --- | --- | --- |
| `invalid_input`, `config_invalid` | 400 | The request or the configuration it carries is wrong; fix the input. A body over an endpoint's limit is `invalid_input` on `body` (413 when the server's route cap refuses it first). |
| `unauthenticated` | 401 | No session or token, or it ended; a wrong username or password reads the same as a locked account. |
| `permission_denied`, `interface_not_approved` | 403 | The token's scope, a CSRF token, the Host header, the OS, or the attachment policy refused the action. |
| `not_found`, `interface_not_found` | 404 | The named thing does not exist. |
| `conflict`, `session_conflict` | 409 | The action collides with existing state (a name in use, a stale draft revision, a port held by another client). |
| `precondition`, `interface_down` | 422 | The daemon is not in the state the action needs (no simulation running, not a daemon, a full disk). |
| `rate_limited` | 429 | Too many requests; wait `retryAfter` seconds. |
| `internal` | 500 | A fault inside the daemon. The message says what could not be done; report the request ID. |
| `unreachable` | 502 | A peer the daemon talked to (an SNMP agent) did not answer. |
| `unavailable` | 503 | A subsystem did not start (the content library failed to open at startup). |

A method an endpoint does not serve answers `405` with code `invalid_input`.
The CLI prints the same text: the message, each finding, `Next step:` with the
hint, and the request ID, then exits non-zero.

## What a read-only token sees

A read-only token can read every route a read-write token can, without the
credentials on it. SNMP communities, SNMPv3 and FTP passwords, and device
properties named like a secret read `[REDACTED]` in scenario text and device
views. Scenario text also loses its comments. Captured packets, `capture/export`
and the live streams have the same values overwritten with `*`, along with every
SNMP community, FTP password and HTTP `Authorization` header. SNMPv3
authentication and privacy parameters, encrypted SNMPv3 payloads and the
transport checksum of an overwritten packet are zero. A filter on
`capture/export` applies to the overwritten bytes. Revisions, `ETag`s and the
sizes in the scenario and draft lists are left out.

One limit: a password that a client splits across two packets is recognized in
neither, so part of it can show.

NIAC refuses to save or start a scenario in which a credential is `[REDACTED]`,
so a copy made this way cannot replace the real one.

## Session-scoped runtime

NIAC can run several scenarios at once, one per physical VLAN behind a shared
trunk. Each is a _session_ with its own ID. The unscoped runtime endpoints
(`/api/v1/topology`, `/api/v1/devices`, `/api/v1/stats`, …) report whichever
session is currently selected, which is ambiguous once more than one is
running. Address a session explicitly instead:

```text
GET /api/v1/sessions                        list running sessions
GET /api/v1/sessions/{id}/topology          that session's topology graph
GET /api/v1/sessions/{id}/devices           its device inventory
GET /api/v1/sessions/{id}/interfaces        its simulated devices' interfaces
GET /api/v1/sessions/{id}/segments          its VLAN segments
GET /api/v1/sessions/{id}/neighbors         its LLDP/CDP neighbours
GET /api/v1/sessions/{id}/clients           the client MACs seen on its wire
GET /api/v1/sessions/{id}/notifications     what its simulated collectors received
POST /api/v1/sessions/{id}/pins             pin a client to a pool port
GET /api/v1/sessions/{id}/stats             its live counters
GET /api/v1/sessions/{id}/runtime           its runtime summary
GET /api/v1/sessions/{id}/capture/export    its retained frames as pcapng
GET /api/v1/sessions/{id}/checkpoints       the checkpoints it can restore
POST /api/v1/sessions/{id}/checkpoints      save one under {"name": "..."}
POST /api/v1/sessions/{id}/checkpoints/restore  return to {"name": "..."}
DELETE /api/v1/sessions/{id}                stop that session
```

A stop deletes the session's own copy of its scenario. If that is the only copy, because the
scenario was started inline or changed while it ran, the stop answers `409` and the session keeps
running. Save it first with `POST /api/v1/library/networks` and
`{"name": "clinic-changed", "fromSession": "clinic"}`, or give it up with
`?discardUnsaved=true`. The same holds for `DELETE /api/v1/simulation` and for
`DELETE /api/v1/simulation/recovery`. `GET /api/v1/simulation/unsaved?sessionId=clinic` asks
beforehand.

Naming a session that is not running answers `404 not_found` rather
than falling back to another session — a silent fallback is how one client
ends up driving a scenario it did not ask for.

`GET /api/v1/sessions/{id}/interfaces` lists the interfaces of the _simulated
devices_. The unscoped `/api/v1/interfaces` lists the **host's** capture NICs,
which is a different thing and is not session-scoped: it reports the same NICs
whatever session a client is looking at, and carries no `current_interface`.
To learn which NIC a session runs on, read that session's entry in
`GET /api/v1/sessions`.

`GET /api/v1/sessions/{id}/neighbors` lists at most 1,024 neighbors per simulated
device, over LLDP, CDP, EDP and FDP together. A device with that many entries has
reached its limit: those it knows stay until they expire or say that they leave,
and frames from further ones are counted in `niac_unlisted_neighbor_frames_total`.

`GET /api/v1/sessions/{id}/clients` also says where each client is plugged in
when the session's attachment is a port pool: `device` and `interface` name the
pool port it was given. A pinned MAC always gets its pin; every other client
takes the first free port in the pool's order, in the order the clients were
first seen, and keeps it until the session stops. Both fields are absent for a
network-scoped attachment, and for a client that arrived after every port was
taken.

`GET /api/v1/sessions/{id}/notifications` lists the syslog and SNMP
notifications the session's simulated devices sent to one another: in a pack,
every managed device reports to its site collector (`<SITE>-NMS01`), which is
itself simulated. Only the attachment network is physical, so a notification
sent from any other network never appears on the wire; its receiver records it
instead. Each entry names the `receiver`, the `sender`, the `source` address the
sender used, the `protocol` (`syslog` or `snmp`), the syslog `message`, and
`receivedAt`. An SNMPv2c notification also carries its `pdu` (`trap` or
`inform`), its `trapOid` and its `variables` (`oid`, `type`, `value` each); an
SNMPv3 one carries none of the three, since the collector holds no credentials
for the sender. The collector answers an inform, so the sender does not resend
it. Pack devices trap linkDown and linkUp as an interface changes, a `link_down`
or `poe_loss` fault included, and coldStart on a reboot.
`?device=<name>` returns one receiver's entries in arrival order;
a name the session does not run answers `404 not_found`. A collector
keeps its newest 256 entries, and the list empties when the session stops.

`POST /api/v1/sessions/{id}/pins` moves one client to another port of the
pool, with `{"mac": "...", "device": "...", "interface": "..."}`. The pin is
written into the scenario file the session runs — the same
`attachments[].pins` the editor authors, replacing any earlier pin of that MAC
— and the client moves on the running session. The session is not
restarted: every other client keeps its port and lease, the session keeps
its binding and wire tag, and other sessions are not touched. The pool
switch's forwarding table reports the MAC on the new port, the port it left
returns to `notconnect` while the new one comes up, and its LLDP
advertisement follows the move when the moved client is the one it names.
A port outside the pool, or one another MAC is pinned to, answers
`400 config_invalid` with the compiler's diagnostic. A port another client
is plugged into, an administratively shut port, and a network-scoped
attachment each answer `409 conflict`, with a message naming the port and the
client and a hint saying what to do. Either way
the scenario file and the running session are left as they were.

Live streams take the session as a query parameter:
`/api/v1/stream/packets?sessionId={id}`.
A stream subscribed without `sessionId` receives the selected session only.

### Starting a simulation: refusals

`POST /api/v1/simulation` and `POST /api/v1/simulation/preflight` answer a
start the operator can fix with a 4xx in the error body described under
[Errors](#errors):

| Status | `code` | When |
| --- | --- | --- |
| 404 | `interface_not_found` | The interface does not exist on the host; the hint lists the ones that do. |
| 403 | `interface_not_approved` | A binding the attachment policy does not approve, for any scenario, flat or routed; the hint is the exact `niac attachment-policy add` command. |
| 422 | `interface_down` | The interface is down or has no link; the hint is the command that brings it up. |
| 403 | `permission_denied` | The OS refused packet capture to the daemon; the hint says how to grant it on this platform. |
| 400 | `config_invalid` | The configuration does not load, validate or compile; `details` names each field (and line). |
| 404 | `not_found` | No scenario has the name given (`field` is `scenarioName`). |
| 409 | `session_conflict` | Another running scenario holds the interface or VLAN, or a scenario with the same `sessionId` is already running; the message names it and the hint says how to stop it. A start never replaces a running scenario. |
| 409 | `conflict` | The daemon already runs its maximum number of scenarios or devices. |
| 422 | `precondition` | The configuration has more devices than this host can simulate, or the server is not a daemon. |

A start that names no `attachmentMode` takes it from the interface's one
approving policy; with none, or with several, it is refused as `config_invalid`
with a finding on `mode` (preflight reports it as an `invalid_attachment_mode`
diagnostic). Preflight reports a missing or down
interface as a `host_interface_unavailable` diagnostic, with the same message
and `hint`. A diagnostic of the scenario's own networks also carries `text`,
which names its message as in [Errors](#errors). `500 internal` is reserved for faults inside the daemon; its hint
names the daemon log, which records the cause under the request ID, scrubbed of
the configuration's secrets.

A preflight that passes can still carry `warnings`, each a diagnostic with a
`hint`: something the operator should know that does not block the session.
`open_network` names the Wi-Fi networks a start with `radios` puts on the air,
which anyone in range can join. `wired_only_services` names the devices whose
`map_to_ip` or DNS forwarders pass packets on to real computers, which such a
start does for wired clients only. `dhcpv6_server_off` names the devices whose
`dhcpv6` settings do nothing because the block lacks `enabled: true`. The
running session reports these too. The last is
`host_ipv6_autoconf`: the bound interface accepts IPv6 router
advertisements and the scenario's routers advertise the attachment network's
IPv6 prefix on it, so the host will take a simulated address and a default
route through the simulation. Once a session runs, `GET /api/v1/simulation`
reports the same code under `warnings` when the interface has actually taken an
address in that prefix, naming the address and how to remove it; it clears
when the address is gone.

`historyAside` in the same answer lists the files of earlier run histories that NIAC
could not use and set aside, while they are there. See
[Files of Another Version](DEPLOYMENT.md#files-of-another-version).

### Checkpointing a scenario

A checkpoint captures every device's running configuration and its active
faults, so an acceptance run can save a healthy scenario, inject a fault,
assert the consumer sees it, restore, and assert it is gone:

```bash
curl -sk -X POST -H "Authorization: Bearer $NIAC_API_TOKEN" \
  -H "X-Csrf-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"name":"healthy"}' \
  https://localhost:8445/api/v1/sessions/hospital/checkpoints
```

A save covers the whole session, and a restore refuses unless every device
holds that name — a half-restored scenario is a state that never existed.
Restoring an unknown name answers `404 not_found`.

Restoring returns device state, not the clock: a timeline action the scenario
has already consumed stays consumed, and the device's uptime keeps running.
Rewinding a scenario completely means stopping the session and starting it
again.

### Exporting a capture

`GET /api/v1/sessions/{id}/capture/export` answers with a pcapng file of the
frames that session has handled recently. The packet stream broadcasts and
keeps nothing, and truncates each frame to 256 bytes for the browser's hex
view; the export reads a bounded per-session ring of whole frames, so an
exchange that happened before anyone connected is still there.

Each frame carries the fabric decision as a pcapng packet comment
(`direction`, `vlan`, `ingress`, `egress`, `route`, `hop`, `rejection`) —
the part of a replay that no sniffer on the wire could reconstruct. Wireshark
shows it in the packet detail pane.

| Parameter | Meaning |
| --- | --- |
| `filter` | libpcap BPF expression applied to the retained frames. An expression that does not compile is a `400`, not a truncated file. |
| `last` | Keep only the newest N frames. |

`last` is applied first and `filter` second, so `?filter=arp&last=200` means
"the ARP frames among the newest 200", not "the newest 200 ARP frames".

The ring is bounded by frame count and by bytes, so the export is a recent
window rather than the whole run. `X-Niac-Frame-Count` reports how many frames
the file holds.

```bash
curl -sk -H "Authorization: Bearer $TOKEN" \
  "https://localhost:8445/api/v1/sessions/hospital/capture/export?filter=arp&last=500" \
  -o hospital.pcapng
```

`niac dump --session hospital --pcap hospital.pcapng` is the same read from
the CLI.

## Web UI

Navigate to `https://localhost:8445/` and sign in (a new daemon asks for its
setup code first; see "Signing in" in [DEPLOYMENT.md](DEPLOYMENT.md)). The
interface displays:

- Live stats (packets, errors, device counts)
- Device inventory table
- Historical runs pulled from BoltDB
- YAML editor that reads/writes the same config file used by the CLI
- An interactive topology graph (ForceGraph)
- Traffic injection controls for error injection and PCAP replay

### Configuration management

`GET /api/v1/config` returns:

```json
{
  "path": "/Users/alice/projects/niac/config.yaml",
  "filename": "config.yaml",
  "modified_at": "2025-01-07T22:18:24Z",
  "size_bytes": 18432,
  "device_count": 42,
  "content": "include_path: walks/\ndevices:\n  - name: core1\n    ...",
  "revision": "9f2c..."
}
```

`PUT /api/v1/config` expects JSON `{ "content": "<yaml here>" }` and the revision the edit
was made from, quoted, in `If-Match`. The `ETag` of the GET is that value. If the file has
changed since, by another tab, another client or an edit on disk, the save answers
`409 conflict` and nothing is written: reload, then make the change again. A missing
`If-Match` answers `400 invalid_input`; `If-Match: *` replaces whatever is there. NIAC runs the same
validation pipeline as `niac validate` before swapping the on-disk file. On success the
response mirrors the GET payload and the Web UI automatically refreshes. Validation errors
(malformed YAML, missing fields, etc.) are surfaced with HTTP 400 and a descriptive message
so editors can fix issues without leaving the browser.

`PUT /api/v1/config/devices/{name}` saves one device in the same way. `GET` on the same path
answers the device's own `revision`, also as the `ETag`, which changes only when that device
does. The revision of the whole configuration is accepted too.

The body is `{ "rawYaml": "<the whole device>" }`: read the device, change its `rawYaml` and
send it back. `POST /api/v1/config/devices` adds a device and takes `hostname` as well. The
other fields that `GET` answers are a summary for reading. A request that sends one of them, or
no `rawYaml`, answers `400 invalid_input` with the field's name. So does YAML whose `name` is
not the device's: a save cannot rename a device.

Saving a config immediately reloads the running simulator—no CLI restart required. If the
reload fails for any reason, the change is rejected and the previous configuration remains
active.

A scenario sent to any endpoint may name files (a segment's `config:`, `include_path`,
walks, a capture) only inside the directories NIAC manages, with symbolic links resolved:

- the content library's `networks/`, `walks/` and `pcaps/`
- `NIAC_CONFIGS_DIR`, or without it `/var/lib/niac/configs`, `~/.niac/configs` and `configs/`
  in the daemon's working directory
- the scenario template directories, including `NIAC_TEMPLATES_DIR`
- the directory of the configuration that is running

A relative path is resolved from the folder the scenario is saved in. A scenario that is
not saved yet (an upload, a draft, a merge or an import) resolves from the library's
`networks/`, so `include_path: ../walks` names the library's walks. So does a relative path
that leads out of these directories from the scenario's own folder, as `../walks` does for
one pasted into the wizard.

A path outside them is refused with the same message whether or not the file exists. The CLI
(`niac validate`, `niac config merge`) reads the files its operator names, wherever they are.

### Packet replay

`GET /api/v1/replay` returns:

```json
{
  "running": true,
  "file": "/captures/bgp-demo.pcap",
  "loop_ms": 0,
  "scale": 1.0,
  "started_at": "2025-01-07T22:45:00Z"
}
```

`POST /api/v1/replay` accepts:

```json
{
  "file": "/captures/bgp-demo.pcap",
  "loop_ms": 10000,
  "scale": 1.0,
  "data": "BASE64_ENCODED_PCAP"
}
```

The CLI's capture engine replays the PCAP immediately, optionally looping (`loop_ms`) or
time-scaling (`scale`). When `data` is provided, NIAC stores the uploaded PCAP in a temporary
directory so the server never needs direct access to the user's filesystem. If `data` is
omitted, the `file` path must exist on the host running NIAC. `DELETE /api/v1/replay` stops
the current playback and cleans up any uploaded file.

### File discovery

`GET /api/v1/files?kind=walks` returns `.walk` files located under the `include_path`
defined in the YAML config. `kind=pcaps` scans the directory that contains the active config
file for `.pcap`/`.pcapng` captures. Both responses include the absolute path, size, and
timestamp so the Web UI (or operators) can copy/paste the correct paths into configs or
replay requests without shelling into the host.

### Alerts

`GET /api/v1/alerts` exposes the current threshold + webhook:

```json
{
  "packetsThreshold": 100000,
  "webhookUrl": "https://hooks.example.com/niac",
  "webhookSet": true,
  "webhookHost": "hooks.example.com",
  "revision": "31e9..."
}
```

A read-only token gets `webhookSet` and `webhookHost`, with `webhookUrl` and
`revision` empty.

`PUT /api/v1/alerts` expects `packetsThreshold` and `webhookUrl`, and `If-Match` as
`PUT /api/v1/config` does, and updates the alert loop at runtime. Setting
`packetsThreshold` to `0` disables alerts.

### Error Injection

NIAC supports runtime error injection for testing and simulation scenarios. The Web UI
provides a Fault injection page with controls for injecting errors on device interfaces.

`GET /api/v1/errors` returns available error types and currently active injections:

```json
{
  "available_types": [
    {
      "type": "FCS Errors",
      "description": "Frame Check Sequence errors (0-100)"
    },
    {
      "type": "Packet Discards",
      "description": "Dropped packets (0-100)"
    },
    {
      "type": "Interface Errors",
      "description": "Generic interface errors (0-100)"
    },
    {
      "type": "High Utilization",
      "description": "Interface bandwidth saturation (0-100%)"
    },
    {
      "type": "Link Down",
      "description": "Drop the link (non-zero takes the interface down)"
    }
  ],
  "info": "Fault injection updates SNMP interface counters",
  "targets": [
    {
      "device": "edge-switch",
      "address": "192.168.1.1",
      "interfaces": ["GigabitEthernet0/1"]
    }
  ],
  "active_errors": {
    "edge-switch": {
      "GigabitEthernet0/1": {
        "FCS Errors": 50,
        "Packet Discards": 25
      }
    }
  },
  "available_device_types": [
    {
      "type": "DHCP No Offer",
      "description": "DHCP server consumes the Discover and sends no Offer"
    },
    {
      "type": "DNS NXDOMAIN",
      "description": "DNS server answers every query with NXDOMAIN"
    },
    {
      "type": "DNS Timeout",
      "description": "DNS server answers nothing at all"
    },
    {
      "type": "Latency",
      "description": "Delay every ICMP echo reply (0-60000 ms)"
    }
  ],
  "device_targets": [
    {
      "device": "site-gateway",
      "address": "192.168.1.1",
      "errorTypes": ["DHCP No Offer", "DNS NXDOMAIN", "DNS Timeout", "Latency"]
    }
  ],
  "active_device_errors": {
    "site-gateway": {
      "DNS NXDOMAIN": 1
    }
  }
}
```

### Two fault axes

Faults come in two scopes and the error type decides which one a request lands
on. **Interface faults** perturb one port's SNMP telemetry and name an
interface. **Device faults** are service outcomes — the device's DHCP or DNS
server stops behaving — and name no interface, because the outage belongs to
the service rather than to a port. A request that mixes the two (an interface
with a device fault type, or a device fault type with no interface) is refused
with `400 invalid_input` naming the field rather than reinterpreted.

`device_targets` lists only the devices that actually run the affected
service, with the fault types each can serve; arming a fault on a device that
does not run that service is refused with `fault_service_absent`. Device
faults change no MIB object: a faulted server keeps its inventory, interfaces
and counters, and only its answers change.

`targets` offers `PoE Loss` only on a port whose POWER-ETHERNET-MIB row NIAC
synthesizes; anywhere else, including a port of a capture that carries its own
PSE table, it is refused with `fault_no_pse_port`.

`POST /api/v1/errors` injects an error on a specific device interface:

```json
{
  "device": "edge-switch",
  "interface": "GigabitEthernet0/1",
  "errorType": "FCS Errors",
  "value": 50
}
```

For FCS, discard, and interface errors, `value` is the counter increment rate
per second. For utilization, it is the percentage of the authored interface
speed applied to both input and output octet counters. Setting a fault to `0`
clears only that fault type.

`POST /api/v1/errors` with no `interface` arms a device fault:

```json
{
  "device": "site-gateway",
  "errorType": "DNS NXDOMAIN",
  "value": 1
}
```

A device fault is an outcome rather than a rate: any non-zero `value` arms it
and `0` clears it, the same way `Link Down` behaves on the interface axis.

`DELETE /api/v1/errors?device=edge-switch&interface=GigabitEthernet0/1&errorType=FCS%20Errors`
clears one fault. Omitting `errorType` clears every fault on that interface.
`DELETE /api/v1/errors?device=site-gateway` (no `interface`) clears that
device's service faults; adding `errorType` clears one of them.

`DELETE /api/v1/errors` (no query parameters) clears all active error injections.

Error injections persist until explicitly cleared or the simulation is explicitly
stopped and started again. Daemon restart recovery restores the last saved fault
state; orderly shutdown flushes final state, while a daemon process crash can lose changes since
the last completed periodic save. See [Daemon Simulation Recovery](DEPLOYMENT.md#daemon-simulation-recovery).
The Web UI displays active errors in real-time and allows clearing individual
interfaces or all errors at once.

FCS faults increment `dot3StatsFCSErrors` and `ifInErrors`; packet discards
increment `ifInDiscards` and `ifOutDiscards`; interface errors increment
`ifInErrors` and `ifOutErrors`; utilization advances the 32-bit and 64-bit
interface octet counters. All counters remain monotonic after a fault clears.

### Link and Fault Syslog

A device's enabled `syslog` configuration sends link transitions, fault
updates/clears and wireless roams to its configured UDP collectors. These are
[RFC 5424](https://www.rfc-editor.org/rfc/rfc5424.html) messages using the
`local0` facility and the device's authored hostname, not the daemon host name.

| Event | Severity | Message ID |
| --- | --- | --- |
| Operational link down | Warning | `LINK_DOWN` |
| Operational link up | Notice | `LINK_UP` |
| Interface or device fault set/changed | Warning | `FAULT_UPDATED` |
| Interface or device fault cleared | Notice | `FAULT_CLEARED` |
| Wireless station associated (the AP a roam moved it to) | Informational | `STATION_ASSOCIATED` |
| Wireless station roamed away (the AP it left) | Informational | `STATION_ROAMED` |
| Real Wi-Fi client left an access point on the air | Informational | `STATION_LEFT` |

Description-only edits and other configuration events do not emit syslog.
The message includes the authoritative event version, kind and quoted target;
it does not infer an old event's fault value from today's state. Timestamps use
UTC with at most six fractional digits. Structured data is `-`; target text is
ASCII-escaped to preserve one message per event. Restored event history is not
resent after recovery, while new transitions continue normally.

## Alerts

Add `--alert-packets-threshold <n>` and optional `--alert-webhook https://...` to receive
webhook notifications when total packets exceed the threshold. Payload format:

```json
{
  "type": "packet_threshold",
  "threshold": 100000,
  "total": 152300,
  "interface": "en0",
  "triggeredAt": "2025-11-13T01:33:00Z"
}
```

## Monitoring & Metrics

NIAC-Go exposes comprehensive Prometheus-compatible metrics at `/metrics`. For complete
monitoring setup instructions, see the [Monitoring Guide](MONITORING.md).

### Quick Start

```bash
# Use -k only until the generated certificate is trusted.
curl -k -H "Authorization: Bearer $NIAC_API_TOKEN" https://localhost:8445/metrics

# Example metrics:
# niac_packets_sent_total 15234
# niac_packets_received_total 12890
# niac_devices_total 10
# niac_uptime_seconds 3600
# niac_memory_usage_bytes 45678912
# niac_goroutines_total 42
# ...
```

### Available Metric Categories

1. **Traffic Metrics**: Packet counts, device counts, error counts
2. **Protocol Metrics**: ARP, ICMP, DNS, DHCP, SNMP activity
3. **System Metrics**: Memory, goroutines, GC runs, uptime

### Grafana Dashboard

A pre-built Grafana dashboard is available at `docs/grafana-dashboard.json` with panels for:

- Overview (devices, packets, errors)
- System health (memory, goroutines, uptime)
- Protocol breakdown (traffic by protocol type)
- Runtime metrics (GC, memory trends)

Import the dashboard into Grafana after configuring Prometheus as a data source.

For detailed setup instructions, metric descriptions, and alert configuration, see the [Monitoring Guide](MONITORING.md).
