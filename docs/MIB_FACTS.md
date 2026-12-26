# MIB facts

NIAC checks walks against the standard MIB modules. A MIB says what syntax,
range, access and table index an object has, so it can prove a recorded value
wrong. It cannot say what a device would answer, so nothing here ever supplies
a value.

## What is checked

`internal/mibfacts` holds the declarations and compares one binding at a time:

| Finding | Meaning |
| --- | --- |
| `type` | encoded with a tag the declared syntax does not have |
| `value` | outside the declared enumeration, range or 32-bit limit |
| `size` | octet string shorter or longer than declared |
| `text` | non-ASCII or invalid UTF-8 in an object declared as that text |
| `access` | an object no agent may return, such as a not-accessible index |
| `index` | a scalar without `.0`, or a row index that does not fit the INDEX clause |

Objects in vendor modules are not checked. Unchecked is not the same as clean:
`Check` reports whether it knew the object.

## Names

The facts also hold the names that have no value of their own: table and group
branches, notifications and conformance groups. With them a walk taken without
`snmpwalk -On` loads as numbers. A vendor module's names are not known, and the
rows that use them are left out and counted.

## Where it runs

- `niac snmp-walk validate` and the walk upload API report each finding as a
  warning on its line. A walk is never refused for one, because real devices
  break their MIBs and a faithful capture records that.
- `TestStarterWalksMatchTheirMIBs` and `TestPackWalksMatchTheirMIBs` gate the
  shipped walks. What a captured device really answers is listed with a count in
  `internal/protocols/snmp/testdata/mib-deviations.tsv`. A generated walk may not
  be listed; fix the walk.
- `TestPackDevicesMatchTheirMIBs` sweeps one pack device of each type and model
  through the agent, and `TestEveryModelMatchesItsMIBs` checks every synthesised
  walk.
- `docs/design/mib-module-coverage.md` scores each starter walk per module.

## Regenerating the facts

`internal/mibfacts/facts.jsonl` is generated and checked in:

```bash
go run ./cmd/niac-mib-facts
```

The command downloads each module in `cmd/niac-mib-facts/sources.json` from its
publisher (rfc-editor.org, iana.org, ieee802.org), refuses any document whose
SHA-256 differs from the pin, and writes only the declarations. No MIB text is
stored in the repository. To add a module, add its URL and digest.

IANA revises its modules in place, so a changed digest there means a new
revision: read the difference, then update the pin.

A `rewrite` in `sources.json` replaces text the compiler cannot follow with an
equivalent. `retaggedInteger` marks IEEE802dot11-MIB, whose later editions
declare as Unsigned32 what earlier ones declared INTEGER under the same OID;
both tags are accepted there.

## The compiler

[gosmi](https://github.com/sleepinggenius2/gosmi) v0.4.4 (MIT) parses the
modules. Only the generator imports it; the `niac` binary does not. It drops
what it cannot resolve without an error, so the generator fails when an object
in the module text is missing from the result. Four more behaviours are handled in
`cmd/niac-mib-facts/compile.go`:

- `accessible-for-notify` comes back as unknown access.
- A ranged `INTEGER` is classed as Unsigned32.
- A textual convention over `BITS` is classed as an enumeration.
- A second module under an OID arc spelled out by an earlier one is not placed,
  so each module gets a fresh compiler.
