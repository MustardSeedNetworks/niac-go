# Code capability index

This index records shared capabilities that must be checked before adding a
parallel implementation. It is intentionally organized by purpose.

## Authentication

Credential storage, setup codes, recovery, login lockout, password policy,
sessions and TOTP come from roots (`pkg/credstore`, `pkg/setupcode`,
`pkg/recovery`, `pkg/lockout`, `pkg/passwordpolicy`, `pkg/session`,
`pkg/totp`, `pkg/authlog`; roots ADR 0005). Do not add a NIAC copy.

## Configuration loading and validation

| Capability | Canonical location | Notes |
| --- | --- | --- |
| YAML authoring DTO | `internal/converter/types.go` | Source for generated YAML schema |
| YAML field validation | `internal/converter/validate.go` | Shape validation using YAML field names |
| DHCPv4 authoring validation | `internal/converter/validate_dhcp.go` + `internal/config/validator_dhcp.go` | Shared contiguous-mask and paired ordered-pool checks; IPv4-only option values rejected before conversion or startup |
| Runtime config loading | `internal/config/yaml_load.go` | One file/bytes conversion pipeline |
| Daemon runtime recovery | `internal/daemon/runtime_generation.go` + `runtime_state.go` | Generation-qualified snapshots are staged before the launch manifest commit; replacement cannot recover a previous run's faults |
| Daemon state-file containment | `internal/daemon/state_file.go` + `inline_config.go` | Atomic state writes and staged rollback use directory capabilities; request paths never select cleanup roots |
| Certificate location and install-ca trust | `internal/api/tls_fingerprint.go` `CertLocator` + `cmd/niac/cli_client.go` `daemonCertSearch` + `cmd/niac/cert_trust_*.go` | One roots `httpserver.Locator` for daemon and CLI; NIAC's owner walk, service-account rule and fd read on top; trust-store writes are roots `pkg/truststore` |
| Vendor-authored MAC identity | `internal/converter/types.go` + `internal/config/yaml_device.go` | `vendor` plus optional `mac_suffix` is resolved through the embedded IEEE registry while preserving the authored form on export |
| Routed YAML adapters | `internal/config/yaml_fabric.go` | Converts authoring DTOs into runtime config |
| Complete-config validation | `internal/config/validator.go` | Existing device validation; not routed semantics |
| Deterministic scenario generation | `internal/scenario` | Typed sites and repeat controls produce validated portable YAML plus parity manifests; extend its role profiles and topology rules instead of adding fixture generators |

## Routed fabric and topology

| Capability | Canonical location | Notes |
| --- | --- | --- |
| Routed semantic compiler | `internal/fabric/compiler.go` | Pure config plus binding to immutable topology |
| Routed device compilation | `internal/fabric/compiler_devices.go` | Interfaces, routes, and DHCP ownership |
| Fabric domain and diagnostics | `internal/fabric/types.go` | Physical binding is distinct from virtual networks |
| Device/link UI graph | `internal/topology/topology.go` | Projection only; preserves parallel endpoint pairs and authored interface telemetry, not a forwarding compiler |
| Physical VLAN engines | `internal/protocols/stack_init.go` | ADR 0008 segments; not routed virtual networks |
| Per-server DHCPv4 ownership | `internal/protocols/stack_dhcp.go` + `dhcp_selection.go` | Device-keyed lease, decline and option registries; ingress/attachment-scoped dispatch, selected-server requests and exact-address renewal; scoped FDB learning |
| Effective interface addresses | `internal/config/interface_address.go` | Shared explicit-prefix/indexed-IP resolution and usable IPv4 host checks for authoring and runtime |
| Routed reply Ethernet identity | `internal/protocols/stack.go` | One source for gateway/device source MAC, requester destination MAC, and ingress VLAN |
| Final wire egress policy | `internal/protocols/stack_threads.go` | Last enforcement point for direct/access untagged frames and observer-visible bytes |
| Operator attachment authorization | `internal/fabric/types.go` + `internal/daemon/daemon.go` | Exact interface/mode/access-VLAN policy; browser input cannot grant approval |
| IEEE vendor registry | `internal/oui/registry.go` | Embedded IEEE assignment lookup and deterministic isolated-lab MAC allocation; do not add vendor-prefix tables elsewhere |

## SNMP discovery and topology

| Capability | Canonical location | Notes |
| --- | --- | --- |
| Walk parsing and validation | `internal/protocols/snmp/walk.go` + `walk_validator.go` | Shared net-snmp syntax, numeric bounds, continuation, and terminal-marker handling |
| Walk capture and profile inference | `internal/walkcapture` + `internal/walkprofile` + `internal/scenario/profile_store.go` | Bounded request-only SNMP credentials, sanitization-first evidence, reviewed reusable profiles, and exact captured interface/walk reuse |
| Shipped pack walks | `internal/packwalks` + `cmd/niac-packwalk` | Real recordings the scenario packs replay; `Findings` is the ship gate (cut subtrees, credentials, key material, public addresses); `library.Open` installs them and replaces a stale copy; `config.validateWalkFilePath` resolves a bare name into the library |
| MIB facts | `internal/mibfacts` + `cmd/niac-mib-facts` | Declared syntax, range, access and INDEX of the standard modules, used only to check walks (`snmp.CheckWalkDeclarations`) and never to supply a value; see `docs/MIB_FACTS.md` |
| Content library root | `internal/libraryroot` | `Default()` and `Walks()`; the one resolution of NIAC_LIBRARY_ROOT and its fallbacks, shared by daemon, API, CLI and the config loader |
| IF-MIB identity resolution | `internal/protocols/snmp/mib_if.go` + `peer_topology.go` | Authored interface metadata and every topology table resolve through the walk's real ifIndex |
| LLDP/CDP synthesis | `internal/protocols/snmp/mib_discovery.go` + `peer_topology.go` | Infrastructure neighbor rows with authored peer addresses; `fdb_only` attachments are intentionally excluded |
| Bridge/FDB synthesis | `internal/protocols/snmp/peer_topology.go` | Fleet-resolved MAC to bridge-port to ifIndex chain used for endpoint placement |
| IP and route MIB synthesis | `internal/protocols/snmp/mib_ip.go` | MIB-II addresses, routes, ARP, and explicit next-hop identity |
| Per-device MIB-II and interface telemetry | `internal/protocols/stack_protocol_telemetry.go` + `internal/protocols/snmp/protocol_telemetry.go` | One atomic event source per simulated device and authored interface, shared by its SNMP agents; protocol, IF-MIB, IF-X, and bridge counters advance from packet events |

## Stateful device management

| Capability | Canonical location | Notes |
| --- | --- | --- |
| Authoritative mutable device state | `internal/devicestate` + `internal/protocols/stack_device_state.go` | The stack owns one concurrency-safe store per simulated device; management protocols consume that shared store rather than owning mutable copies |
| Typed address fault outcomes | `internal/devicestate/store_address_fault.go` + `internal/protocols/stack_address_fault.go` | Duplicate DHCP offers name a peer-owned IPv4 address without changing canonical ownership or committing conflicting leases; explicit clearing preserves unrelated faults |
| Interface-address fault state | `internal/devicestate/store_interface_address_fault.go` | Independently keyed interface/address outcomes persist through recovery and checkpoints without changing canonical network ownership; numeric faults remain separate |
| Host mask fault state | `internal/devicestate/store_prefix_fault.go` | Typed interface mask lengths persist independently; explicit effective host-network projection changes only the host prefix and connected route, never canonical ownership or fabric routing |
| Faulted host reply egress | `internal/protocols/host_egress.go` + `host_egress_queue.go` + `host_neighbor_probe.go` | Explicit generated-host provenance applies effective mask decisions to attachment-local IPv4 replies; shared bounded neighbor queues revalidate delayed packets and retry sources, leaving healthy and raw replay traffic unchanged |
| Host notification routing | `internal/protocols/state_notifications_host.go` + `state_notifications_retry.go` | Queued notification intent follows the current host mask and source; attachment scope, reload-safe retries and explicit recovery preserve canonical device ownership |
| Mask fault authoring | `internal/config/behavior_mask.go` + `internal/behavior/schedule_prefix.go` + `internal/api/handlers_draft_behaviors.go` | Explicit prefix lengths from 0 through 32 survive YAML and draft conversion; typed scheduler actions distinguish active /0 from clearing |
| Explicit duplicate-IP responders | `internal/protocols/stack_interface_address_fault.go` + `duplicate_ip_preflight.go` | Add an ARP responder only on an eligible active interface and peer-owned address; canonical ownership stays unique and selected-attachment preflight rejects remote conflicts |
| Address fault authoring and preflight | `internal/config/behavior_address.go` + `internal/protocols/behavior_validation.go` | Typed payload validation, effective peer ownership and selected attachment eligibility; live peer availability is checked at application/response time, not as a recovery prerequisite |
| Observable interface faults | `internal/devicestate/store_fault.go` + `internal/protocols/stack_fault.go` + `internal/protocols/snmp/fault_telemetry.go` | One stack-owned fault catalog and state source drives API/TUI controls plus monotonic IF-MIB, IF-X, and EtherLike-MIB counters |
| IOS-like command profile | `internal/devicecli` | Stateful command modes, help, operational rendering, configuration mutations, running/startup/checkpoint lifecycle, and explicit configuration events |
| Virtual TCP byte streams | `internal/virtualtcp` | Buffered in-memory and packet-backed `net.Conn` implementations used by simulated stream protocols |
| Simulated SSH transport | `internal/devicecli/ssh_server.go` + `internal/protocols/tcp_ssh.go` | Explicit per-device credentials, isolated command sessions, and SSH termination through the virtual IPv4/TCP packet path |
| Shared-state SNMP projection | `internal/protocols/snmp/device_state*.go` | Dynamic hostname, discovery identity, interface status/alias, IP address, and route values derived from authoritative state |
| Device resource fault projection | `internal/devicestate/store_device_fault.go` + `internal/protocols/snmp/resource_fault.go` | CPU, memory and disk percentages override eligible HOST-RESOURCES values; clearing restores captured or custom dynamic baselines, including final MIB override precedence |
| State notification output | `internal/protocols/state_notifications.go` | Authoritative transitions drive RFC 5424 SYSLOG plus SNMPv2c coldStart/linkUp/linkDown notifications; nonfunctional synthetic threshold traps are not part of the schema |
| Management syslog | `internal/protocols/syslog.go` | RFC 5424 link/fault filtering and safe authored-hostname messages |
| One-shot device operations | `internal/devicestate/store_device_action.go` + `internal/behavior/runner_actions.go` | Consumed operation identities survive recovery and checkpoint rollback; phase reset does not rearm them |
| Reboot and STP telemetry | `internal/protocols/snmp/device_action.go` + `internal/protocols/state_device_action_notifications.go` | Shared device reboot epoch, retained STP baselines and event-driven notifications; SNMPv3 engine lifetime remains separate |
| Draft behavior authoring | `internal/api/handlers_draft_behaviors.go` | Revision-checked replacement shares config validation and preserves one-shot operations without fault values |
| Device operation eligibility | `internal/config/snmp_availability.go` + `internal/protocols/behavior_validation.go` | Shared served-protocol checks and actual scalar inventory validation before capture, startup and reload |
| Segmented discovery advertisements | `internal/protocols/discovery_helpers.go` | Shared explicit-segment VLAN identity for discovery frames and STP operations |

## Packet filtering

| Capability | Canonical location | Notes |
| --- | --- | --- |
| Offline BPF compilation | `internal/capture/bpf_compile_darwin.go` + `bpf_compile_other.go` | Shared validation and replay compiler; macOS releases compiler handles directly without interrupting a nonexistent reader |
| Filtered frame matching | `internal/capture/playback_filter.go` | Link-type-aware pure Go VM for replay and Ethernet capture export |

## Simulation lifecycle API

| Capability | Canonical location | Notes |
| --- | --- | --- |
| Simulation request contract | `internal/api/server.go` | Shared start and preflight request fields |
| Simulation request validation | `internal/api/validation.go` | Interface/config source boundary validation |
| Simulation lifecycle handlers | `internal/api/handlers_simulation.go` | Strict decoder and standard error envelope |
| Scenario generation API | `internal/api/handlers_scenario.go` | Profile catalog and CSRF-protected deterministic generation boundary; generated YAML remains a draft input and does not mutate runtime |
| Draft topology mutations | `internal/drafttopology` + `internal/api/handlers_draft_topology.go` | Typed add, connect, disconnect, move, and link-property edits; reciprocal peer ports and draft revisions remain authoritative |
| Route security policy | `internal/api/routes.go` | Methods, rate limits, and CSRF are registered here |
| Config preparation and start | `internal/daemon/daemon.go` | Preflight must not persist or open capture |

## Modern UI reuse points

| Capability | Canonical location | Notes |
| --- | --- | --- |
| Shell rail controls | `ui/src/components/RailControls.tsx` | Shared desktop/mobile presentation; state is owned by AppShell |
| Daemon reachability | `ui/src/hooks/useConnectionStatus.ts` | Timed health check with request and timer cleanup; AppShell shares the result between rail surfaces and network settings |
| Guided simulation flow | `ui/src/pages/NewSimulationWizardPage.tsx` | Extend instead of creating another lab builder |
| Draft topology composer | `ui/src/components/wizard/DraftTopologyComposer.tsx` + `draft-topology.ts` | Visual-first, revision-safe device/link/position editing; YAML remains the advanced source view |
| Walk profile review | `ui/src/components/walk/WalkProfileCreator.tsx` | Import or cancelable direct capture, request-only credential clearing, inferred evidence review, and explicit profile creation |
| Physical binding preflight | `ui/src/components/wizard/PreflightStep.tsx` | Review direct/access attachment and gate start on server diagnostics |
| Config source picker | `ui/src/components/simulation/ConfigPicker.tsx` | Templates, saved networks, and uploads |
| API request boundary | `ui/src/api/client.ts` | Add typed sibling functions here |
| API response types | `ui/src/api/api-response-types.ts` | Handwritten; generated types do not yet exist |
| Runtime topology view | `ui/src/pages/TopologyPage.tsx` | Authored/observed device and link projection |
