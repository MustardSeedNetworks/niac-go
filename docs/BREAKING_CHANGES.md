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

## Starting with v1.0.0

NIAC will follow Semantic Versioning 2.0.0:

- Major releases may contain breaking changes.
- Minor releases add backward-compatible capability.
- Patch releases contain backward-compatible fixes.

Any post-1.0 exception required to correct a security vulnerability will be
documented with its impact and migration steps.
