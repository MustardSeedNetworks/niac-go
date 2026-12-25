# NIAC Roadmap

NIAC is in pre-1.0 stabilization. Product features are frozen until every exit
criterion below is complete and verified from a release-built artifact.

## What v1.0 Is

An authored or captured network, replayed from the shipped binary on a
supported platform, produces the authored truth in the consuming NMS,
including injected faults, repeatably and from CI.

Every exit criterion below is that sentence made checkable. A criterion is met
only when its verification has actually run and its output is recorded --
merged code is not evidence.

## Approved Delivery Order

Complete and verify a release at each boundary before advancing to the next
phase. Fix defects found during implementation and acceptance; a passing retry
does not close a flaky test.

The closeout also covers all other remaining pre-v1 plan items: routing MIB
content, consumer-demand coverage, capture-backed packs after their prerequisites,
and the final P6 release gate. Recheck recorded completions against their evidence;
do not silently omit a prerequisite because it belongs to an earlier phase.

| Phase | Remaining scope | Completion evidence |
| --- | --- | --- |
| P2 — Faults | Runtime recovery, link/fault syslog, and the remaining device-outcome faults. | Fault/state recovery tests, real-wire assertions, and a verified phase release. |
| P3 — Second consumer | Authenticated release-binary harness, six-pack consumer comparisons, and CI orchestration. | Zero findings plus three consecutive green scheduled runs, followed by a verified phase release. |
| P5 — Product hardening | Install/upgrade paths, authoring and routing content, platform/browser matrix, support materials, and flake closure. | Per-platform evidence, ten consecutive qualifying green merge-queue runs, required owner acceptance, and a verified phase release. |

The v1 readiness plan tracks individual tasks and acceptance evidence. Preserve
human sign-off and new-operator usability requirements; automated checks cannot
stand in for those observations. Deferred v1.1 work remains outside this sequence.
The final v1.0 release remains gated by every exit criterion below.

## Pre-1.0 Exit Criteria

### Replay fidelity

- [x] A walk replayed through the SNMP agent is byte-identical to its source
      except for a signed, documented list of substitutions, and every
      unclassified row fails the build.
- [x] The same comparison holds over the wire, not only in process, so
      datagram-level effects such as the response-size budget cannot hide.
- [ ] The wire suite runs nightly against the merged tree and is green three
      consecutive times.

The nightly wire suite runs from a systemd timer on `dev-srv-ubuntu`, not from
a repository workflow, so no run output is recorded in this repository. The
box stays open until three consecutive nightly results are quoted here.

### Faults

Implementation checkpoint (2026-09-10): resource telemetry is merged in
v0.95.45. Captive-portal authoring and live device-fault controls merged in
PR #2021 and published v0.95.46, with real TCP isolation/clearing and saved-configuration browser
checks. Reboot/STP PR #2025 merged at d94569cb with green merge-group CI,
including actual browser tests. Isolated Linux packet tests verify
notifications, telemetry, no replay of actions recorded in recovered state,
and scenario VLAN tags. Authoring, save and re-import pass Chromium, WebKit,
installed Chrome and Edge checks with zero retries. Native Linux checks also
verify rejection of unsupported actions before capture or reload. DHCP isolation
PR #2027 and authoring-safety PR #2028 are merged.
Duplicate-IP configuration, typed API/UI controls and independent clearing are
implemented. Eight browser tests pass across Chromium, WebKit, installed Chrome
and Edge with no retries. The native Linux ARP test verifies exact healthy and
conflicting identities, other-VLAN isolation and recovery after clearing.
This is implementation evidence, not native Safari or external-tester acceptance.
Bad-mask host routing now has isolated native Linux packet evidence for healthy
replies, gateway selection under a narrow mask, no-route drops and recovery.
Typed configuration, scheduler and API tests preserve an active /0 separately
from explicit clearing. Notification retries re-evaluate current source and
attachment eligibility. Twenty targeted browser cases pass across Chromium,
WebKit, installed Chrome and Edge with zero retries, skips or flakes. They
verify saved mask configuration, /0 and /32 live apply/clear, independent
utilization retention, and 320-pixel light/dark layouts. Native Safari and
final consumer acceptance remain open; this is not a completed phase or an
external-tester acceptance claim.
The phase boxes below track acceptance, not individual implementation merges.

DHCP isolation verification (2026-09-10): per-server configuration, lease
ownership, selected-server replies and VLAN isolation pass native Linux race
and packet tests. The packet test covers four servers on two VLANs, including
fault clearing and healthy-peer behavior. Duplicate-offer implementation now
has typed configuration/API/UI payloads, exact clearing, recovery and selected
attachment preflight. Native protocol race checks passed 1,630 tests and both
DHCP wire tests passed without skips. Twelve browser checks passed with no
retries across Chromium, installed Chrome/Edge and WebKit; this does not verify
native Safari. After integrating the DHCP validation fixes, schema generation,
lint, formatting, security, full tests and build pass; the rebuilt browser run
also passes all twelve checks without retries. PR delivery remains open. No
whole-P2 or consumer-topology acceptance is claimed.

Syslog verification (2026-09-12, `v0.95.56`): a worktree at the released tag
`10c8f2f2` on `dev-srv-ubuntu`, real Linux over a real wire, received the
message for an injected `link_down` carrying the authored hostname --
`TestAuthoredLinkFaultEmitsSyslogOnTheWire` PASS 2.54s, recorded in #2010.
Emission works and no shipped scenario authors syslog, so an operator reaches
it only by authoring one; that gap is #2105 and belongs to pack content.

Recovery stays unticked deliberately. `TestRuntimeStateSurvivesDaemonRestart`
asserts the restored faults and the event sequence position by position, and
PR #2075 added `TestReleasedBinaryRecoversItsSessionAfterAnAbruptExit` to the
wire suite, but that test has no recorded run against a published release
carrying all of P2 -- #2075 says so itself. The criterion is met when that
output exists.

- [x] Injected interface faults are observable through IF-MIB and
      EtherLike-MIB counters while preserving monotonic counter behavior.
- [ ] Every fault type is asserted on the wire, and its MIB effect is named as
      an expected substitution so a fault cannot silently move a row it does
      not own.
- [ ] Fault and runtime state survive checkpoint, restart and recovery with an
      identical event sequence.
- [x] Link and fault events are emitted as RFC 5424 syslog from the same seam
      as the existing traps.

### Second consumer

Harness verification (2026-09-11, v0.95.53): the `linux-amd64` archive was
downloaded from the release, its SHA-256 checked against the signed manifest,
and `internal/acceptance/harness` drove that exact artifact — not a local
build. Four checks pass unprivileged (build identity from `/__version`, an
unauthenticated mutation refused, a checkpoint on an absent session refused, a
preflight that starts nothing), and the full start/checkpoint/mutate/reset/stop
sequence passes on the wire, asserting the reset on an SNMP value rather than
on the API's own account of itself.

Consumer verification (2026-10-08): seed's collectors, topology and alert
consumers read zero findings on all six packs against the v0.107.1 release
(recorded in the program execution ledger, milestone 5, PR #2485 `fea44a6b`).
Seed's scheduled `NIAC Packs` workflow then ran green on three consecutive days:
`37460860105` (2026-10-06), `37616964337` (2026-10-07) and `37774583320`
(2026-10-08), read with `gh run list -R MustardSeedNetworks/seed -w
niac-packs.yml --event schedule`. The scheduled run on 2026-10-05
(`37309188707`) failed on a harness bug (#2505) and does not count toward the
three. Every scheduled run from 2026-10-06 through 2026-10-16 is green.

- [x] A network analyzer discovers all six scenario packs with zero findings,
      recorded with per-pack analysis identifiers.
- [x] An authenticated harness drives start, reset, mutate, checkpoint and
      stop over the API against a release-built binary.
- [x] A second product's collectors, topology and alert consumers run against
      all six packs with zero findings, orchestrated from CI on three
      consecutive green scheduled runs.

### Release candidate

Flake-budget verification (2026-09-14): ten consecutive `merge_group` CI runs,
`34733457607` 09-13T02:36 through `34818457794` 09-14T07:34, each ran `E2E
Browser Tests` to success with `Enforce flake budget` green. The gate is live
rather than vacuous: run `34712743077` failed on that same step with `flaky: 1`.
One CI run in that window failed and it was not the browser suite: run
`34760574344` at 09-13T13:42 failed on `Release Notes`, with its `E2E Browser
Tests` job green.

- [x] Route, schema, output-encoding, token-discipline and i18n gates are
      enforced in CI rather than asserted in review.
- [ ] Lint, formatting, unit, integration, browser, security, package, install
      and deployment validation all pass for the release candidate.
- [ ] Install and first-run succeed on deb, rpm, pkg, Windows and a container
      image, without crash-looping an existing configuration.
- [ ] The platform matrix is recorded with per-cell command output.
- [x] The browser suite holds a zero flake budget across ten consecutive
      merge-queue runs.

### Documentation and authoring

- [x] Stale roadmap, compatibility, licensing and deployment claims are
      removed from active documentation and superseded issues are closed.
- [x] The OpenAPI description is generated from the route registry and drift
      fails the build.
- [x] An authoring guide carries one complete annotated scenario, and the
      schema descriptions carry the rules an author needs.
- [x] Routing MIB content is generated from the authored routes and networks,
      so path analysis in the consuming NMS resolves hops through a replayed
      multi-site pack.

No new product capability enters the pre-1.0 line until these criteria pass.

## v1 Product Boundary

NIAC simulates configurable network devices and protocol behavior for lab,
monitoring, discovery, and troubleshooting workflows. The supported surface
includes the CLI, embedded web UI, API, topology and scenario configuration,
packet capture analysis and replay, and the protocol implementations shipped in
the current binary.

Wired identity, discovery and monitoring surfaces are in v1: SNMP walk replay,
ARP, DHCP, DNS, LLDP and CDP, LLDP-MED with vendor TLVs, POWER-ETHERNET-MIB
with a matching power-loss fault, SNMPv3 traps and informs, and routing MIB
content.

802.1X sign-in on simulated switch ports, with a simulated RADIUS server that
keeps accounting, is in v1 and being built.

## After v1.0

Selected through the project feature-scope and marketability gates, not
precommitted. The following are already scoped and deliberately held back:

| Capability | Why it is not v1 |
| --- | --- |
| Wi-Fi device model: SSIDs, BSSIDs, client tables, authored roams, IEEE802dot11-MIB | The v1 sentence above does not require it, its acceptance spans more than one product, and it is the model the real-radio work is built on -- so the two belong together |
| 802.11 implemented over virtual and then physical radios | Needs hardware and a nightly radio harness; sits directly on the Wi-Fi model above |
| NetFlow v9, IPFIX and sFlow export | Additive to a v1 that already satisfies its own definition |
| Endpoint application banners for the vertical packs | As above |
| Streaming telemetry, NETCONF, gNMI | Held until a buyer names them |

NIAC ships as one unrestricted binary. There is no runtime tier and no
activation, and it makes no outbound request unless an operator turns on the
update check (ADR 0012), which is off by default. Resource ceilings are technical safety limits rather than
entitlements: a device budget sized to the host's memory and shared by every
running session, plus a bound on concurrent sessions.

## Release Process

Release Please owns version selection and creates the release PR. Merging that
PR creates the tag; the release workflow then builds, signs, attests, and
publishes the platform artifacts. See [Distribution](DISTRIBUTION.md) for the
artifact matrix and validation contract.
