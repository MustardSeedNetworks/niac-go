# Compatibility Policy

NIAC is pre-1.0. Until the `v1.0.0` tag, releases may replace configuration,
API, CLI, storage, and protocol behavior without a compatibility shim or
deprecation period. Active callers and documentation are migrated in the same
change.

Every breaking change must still be explicit in the changelog and release
notes. Silent behavior changes are not acceptable.

## Saved scenarios follow the schema

NIAC reads the current schema only. A saved scenario with a key that a release
renamed or removed does not load, and the error names the key. Change it in the
file.

| Release | Change |
| ------- | ------ |
| v0.144.0 | `dhcp.domain_name_server` (one address) became the list `dhcp.domain_name_servers` |
| next | A device whose `interfaces` name one interface twice does not load. The error names the device and the interface |
| next | `sntp_servers_v6`, `ntp_servers_v6`, `sip_servers_v6` and `sip_domains_v6` under `dhcp` are gone. Nothing read them. Use `sntp_servers`, `ntp_servers`, `sip_servers` and `sip_domains` under `dhcpv6` |

`ssh.password_env` accepts only names that start with `NIAC_SSH_`. Put the
password in a variable with such a name in the daemon's environment, for example
`NIAC_SSH_EDGE_ROUTER_PASSWORD` in place of `NIAC_EDGE_ROUTER_PASSWORD`, and name
that in each scenario. If a scenario named `NIAC_API_TOKEN`, leave that variable
as it is and give the device a password of its own. A scenario with another name
does not load. The daemon still runs the others, and the error names the device
and the new name to use.

## Refused since

These had no effect before, or hid one. The error names the field.

| Change | Now refused | Instead |
| ------ | ----------- | ------- |
| #3768 | `segments` next to `networks` or `attachments` | Move the segments' devices to the top level to route them, or run the segments as their own scenario |
| #3767 | An advertisement interval below 1 or above 3600 seconds | An interval in that range |

`advertise_interval` and `discovery_protocols` now take effect (#3767). A device saved by an
earlier release can carry the 30 or 60 second interval it wrote and never used; remove
`advertise_interval` to return to one advertisement every 15 seconds.

## A device is saved as YAML

`POST /api/v1/config/devices` and `PUT /api/v1/config/devices/{name}` take the device
as YAML in `rawYaml` and nothing else. Until now they also took single JSON fields,
and a block sent that way replaced the saved one: a `dhcp` block lost the leases and
options it did not repeat. A request with such a field is refused and names it.

Before:

```json
{ "dhcp": { "enabled": true, "poolStart": "10.0.0.100", "poolEnd": "10.0.0.200" } }
```

Now, with the `rawYaml` that a `GET` of the device answers and the change made in it:

```json
{ "rawYaml": "name: core1\ntype: router\nmac: \"02:00:00:00:00:01\"\ndhcp:\n  pool_start: 10.0.0.100\n  pool_end: 10.0.0.200\n" }
```

YAML whose `name` is not the device's is refused as well; before, the name was ignored.

## Open ports are the ones a device names

Until now every simulated device accepted connections on TCP 80, 389, 443, 445,
554, 636, 1433, 3306, 4840 and 5432. Now each port is closed unless the device
names it, so a port check against a device without these settings fails:

- Port 80 needs `http: {enabled: true}`.
- The others need their name in `services`, for example `services: [https, smb]`
  ([names](PROTOCOL_GUIDE.md#services-without-settings)).

Saved scenarios keep loading. The built-in scenarios name what the real devices
have. A copy of one that was saved earlier has to be created again or edited.

## Stopping an unsaved scenario is refused

`niac simulation stop` and `niac simulation forget`, and the `DELETE` requests on
`/api/v1/simulation`, `/api/v1/simulation/recovery` and `/api/v1/sessions/{id}`, no longer delete the
only copy of a scenario. A scenario is unsaved if it was started inline or changed while it ran, and
no scenario file or shipped example has the same content. The command then fails, the API answers
`409`, and the simulation keeps running.

A script that starts scenarios inline and stops them has to add `--discard-unsaved`, or
`discardUnsaved=true` in the API.

## API tokens are kept as digests

The API token file (`--token-file`, `NIAC_API_TOKEN_FILE`) holds the name, scope
and SHA-256 digest of each token instead of the token itself.

An entry that holds the token itself, as releases before 0.160.0 wrote it, does
not work: the log, Settings and `niac token list` name it. Delete the entry, so
that the token does not stay readable, and make a new one with
`niac token create`.

A token file outside the data directory, such as `/etc/niac/tokens.json`, is not
part of an update or of undoing one.

## Updating from 0.161.0 or earlier

These releases cannot install the next one themselves. What to do is in
[its upgrade note](upgrade-notes/install-this-release-by-hand.md), and for the
Windows service also in [this one](upgrade-notes/windows-data-directory.md).

## Starting with v1.0.0

NIAC will follow Semantic Versioning 2.0.0:

- Major releases may contain breaking changes.
- Minor releases add backward-compatible capability.
- Patch releases contain backward-compatible fixes.

Any post-1.0 exception required to correct a security vulnerability will be
documented with its impact and migration steps.
