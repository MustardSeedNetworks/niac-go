# Compatibility Policy

NIAC is pre-1.0. Until the `v1.0.0` tag, releases may replace configuration,
API, CLI, storage, and protocol behavior without a compatibility shim or
deprecation period. Active callers and documentation are migrated in the same
change.

Every breaking change must still be explicit in the changelog and release
notes. Silent behavior changes are not acceptable.

## Saved scenarios follow the schema

A rename never strands the operator's own files. At start the daemon migrates
every saved scenario it finds (the library under `<data dir>/library`, the
configs directories, and the inline scenario each saved running session
restarts from) through the registry in `internal/schemamigrate`, and copies
each original it changes to `<data dir>/migration-backup/<UTC time>/` at its
own absolute path. The parser itself stays strict; the change that renames a
key adds its migration to the registry.

| Release | Change | Migration |
| ------- | ------ | --------- |
| v0.144.0 | `dhcp.domain_name_server` (one address) became the list `dhcp.domain_name_servers` | `dhcp-domain-name-servers` |

One change needs an edit on the host, because NIAC does not own the variable:
`ssh.password_env` accepts only names that start with `NIAC_SSH_`. Put the
password in a variable with such a name in the daemon's environment, for example
`NIAC_SSH_EDGE_ROUTER_PASSWORD` in place of `NIAC_EDGE_ROUTER_PASSWORD`, and name
that in each scenario. If a scenario named `NIAC_API_TOKEN`, leave that variable
as it is and give the device a password of its own. A scenario with another name
does not load. The daemon still starts and runs the
others; its log names each such scenario, the device and the new name to use.

A scenario that no release ships any more is removed from the library the same
way: the daemon backs up and deletes `<library>/networks/<name>.yaml` (or
`.yml`) for each name in `retiredNetworks` (`internal/daemon/retired_networks.go`).
Only a regular file with exactly that name is touched. A retired name never
ships again.

| Change | Retired | Why |
| ------ | ------- | --- |
| #3435 | `home-network`, `small-office`, `iot-network`, `data-center`, `enterprise-campus`, `test-lab`, `demo-multisite` | No longer shipped; the picker offers the seven packs and `basic-network` |
| #3435 | `modern-hospital` | Merged into `hospital` |
| #3435 | `captured-pair`, `captured-switch`, `resource-pressure` | Test fixtures now |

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

**Tokens in a file from a release before 0.160.0 do not work.** An update
straight from such a release works: NIAC starts without these tokens, and the log,
Settings and `niac token list` name each one. Make new ones with
`niac token create`, which also removes the old entries, and put them in your
scripts. To keep the tokens your scripts have, go through 0.160.0 or 0.161.0 and
convert them there with `niac token hash`.

A token file outside the data directory, such as `/etc/niac/tokens.json`, is not
part of an update or of undoing one.

## Updating from 0.161.0 or earlier

**Install the next release after 0.161.0 by hand.** 0.161.0 and earlier look for the
release's provenance under the file name used until then, and refuse a release that
does not have it. This holds for Install in Settings and for automatic updates, on
every system. NIAC keeps running, nothing is changed, and Settings shows a
`404 Not Found` for `niac-slsa-provenance.intoto.jsonl`.

Download the package for your system from the release page and install it over the
old one. The data and settings stay. From then on updates install themselves again.

## Starting with v1.0.0

NIAC will follow Semantic Versioning 2.0.0:

- Major releases may contain breaking changes.
- Minor releases add backward-compatible capability.
- Patch releases contain backward-compatible fixes.

Any post-1.0 exception required to correct a security vulnerability will be
documented with its impact and migration steps.
