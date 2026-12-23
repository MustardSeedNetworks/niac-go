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

**After the upgrade NIAC starts without the tokens in an older file.** It accepts
none of them until they are converted, and everything still needs a sign-in: no
request is let through for want of a token. The log and every tab of Settings say
so. `NIAC_API_TOKEN` is not affected. Any other fault in the file still stops the
daemon at start.

Converting keeps each token as it is, so the scripts that use it need no change.
Name the file, and give each token a name and the scope it had. On Linux or macOS:

```bash
F=/etc/niac/tokens.json
sudo sed -n 's/.*"value" *: *"\([^"]*\)".*/\1/p' "$F" |
  sudo niac token hash --name backup-script --scope read-write --save --token-file "$F"
```

In an elevated PowerShell on Windows:

```powershell
$f = "$env:ProgramData\NiAC\tokens.json"
(Get-Content $f -Raw | ConvertFrom-Json).tokens.value | Where-Object { $_ } | Select-Object -First 1 |
  niac token hash --name backup-script --scope read-write --save --token-file $f
```

A token of fewer than 32 characters is refused, since its digest could be
guessed: make a new one with `niac token create` and put it in the scripts.

Each run converts one token; run it again, with the next name, until
`niac token list` shows no token that is not accepted. The daemon accepts a
converted token within seconds, without a restart.

Two limits when going back to an earlier release:

- An update that is undone keeps the older file, without the tokens removed since.
  The earlier release cannot read a token made after the update, so it stops
  working; the outcome in Settings and the host's log name each one.
- A token file outside the data directory, such as `/etc/niac/tokens.json`, is
  not part of an update or of undoing one, and the earlier release cannot read a
  converted one. Keep a copy of the old file until you are sure you will not go
  back, then delete it: it holds the tokens themselves.

Copies NIAC made of the data directory before this change hold them too. The next
update deletes the last one.

## Starting with v1.0.0

NIAC will follow Semantic Versioning 2.0.0:

- Major releases may contain breaking changes.
- Minor releases add backward-compatible capability.
- Patch releases contain backward-compatible fixes.

Any post-1.0 exception required to correct a security vulnerability will be
documented with its impact and migration steps.
