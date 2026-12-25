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

`ssh.password_env` accepts only names that start with `NIAC_SSH_`. Put the
password in a variable with such a name in the daemon's environment, for example
`NIAC_SSH_EDGE_ROUTER_PASSWORD` in place of `NIAC_EDGE_ROUTER_PASSWORD`, and name
that in each scenario. If a scenario named `NIAC_API_TOKEN`, leave that variable
as it is and give the device a password of its own. A scenario with another name
does not load. The daemon still starts and runs the
others; its log names each such scenario, the device and the new name to use.

## Refused since

These had no effect before, or hid one. The error names the field.

| Change | Now refused | Instead |
| ------ | ----------- | ------- |
| #3768 | `segments` next to `networks` or `attachments` | Move the segments' devices to the top level to route them, or run the segments as their own scenario |
| #3767 | An advertisement interval below 1 or above 3600 seconds | An interval in that range |

`advertise_interval` and `discovery_protocols` now take effect (#3767). A device saved by an
earlier release can carry the 30 or 60 second interval it wrote and never used; remove
`advertise_interval` to return to one advertisement every 15 seconds.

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
