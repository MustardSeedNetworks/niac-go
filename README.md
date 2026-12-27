# NIAC — Network In A Can

> Single-binary network device simulator for protocol testing, packet capture analysis, and topology modelling.

[![CI](https://github.com/MustardSeedNetworks/niac-go/actions/workflows/ci.yml/badge.svg)](https://github.com/MustardSeedNetworks/niac-go/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/MustardSeedNetworks/niac-go?logo=github)](https://github.com/MustardSeedNetworks/niac-go/releases/latest)
[![CodeQL](https://github.com/MustardSeedNetworks/niac-go/actions/workflows/codeql.yml/badge.svg)](https://github.com/MustardSeedNetworks/niac-go/actions/workflows/codeql.yml)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/MustardSeedNetworks/niac-go/badge)](https://scorecard.dev/viewer/?uri=github.com/MustardSeedNetworks/niac-go)
[![Go Reference](https://pkg.go.dev/badge/github.com/MustardSeedNetworks/niac-go.svg)](https://pkg.go.dev/github.com/MustardSeedNetworks/niac-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/MustardSeedNetworks/niac-go)](https://goreportcard.com/report/github.com/MustardSeedNetworks/niac-go)
[![License: BSL 1.1](https://img.shields.io/badge/License-BSL%201.1-blue.svg)](LICENSE)

NIAC is a network device simulator from **Mustard Seed Networks**. It stands up
configurable layer-2/3 endpoints — routers, switches, servers, workstations,
APs — that respond to ARP, ICMP, DHCP, DNS, LLDP/CDP, SNMP, HTTP, and other
protocols against real interfaces. Use it to exercise discovery tools, generate
test traffic, validate monitoring pipelines, or reproduce field issues in
the lab.

## Features

- **Configurable topology** — declare devices, interfaces, VLANs, and
  neighbours in YAML; start from a built-in scenario or generate interactively
- **Multi-IP per device** — each simulated endpoint can carry multiple v4/v6 addresses
- **Protocol coverage** — ARP, ICMPv4/v6, DHCPv4/v6, DNS, LLDP, CDP, SNMP
  (v1/v2c/v3, walks + traps), TCP, UDP (incl. NetAlly reflector), HTTP, iperf3
- **Flow export** — devices send the load of their interfaces to your collector
  as NetFlow v9, IPFIX or sFlow(R) version 5, worked out from the counters that
  SNMP reports (sFlow is a registered trademark of InMon Corp.)
- **Per-protocol debug levels** — turn verbose logging on/off at the protocol layer without restarting
- **PCAP analysis** — `niac analyze-pcap` summarises captures by protocol;
  `niac analyze-walk` extracts topology from SNMP walks
- **Error injection** — inject latency, loss, jitter, or protocol-specific faults on a running simulation
- **Web UI** — daemon mode exposes a React/TypeScript control plane over HTTPS
  on port 8445
- **Built-in scenarios** — ship YAML scenarios (`niac scenario`) and run them anywhere

## Quick Start

### Install

Each [GitHub release](https://github.com/MustardSeedNetworks/niac-go/releases)
ships:

- **macOS** (Apple Silicon): `niac-<version>-darwin-arm64.pkg`, or the `.tar.gz`
- **Linux**: `niac_<version>_<arch>.deb` and `niac-<version>-1.<arch>.rpm`
  (amd64/arm64), or the `.tar.gz`, for Ubuntu 24.04 LTS or later, Debian 13 or
  later, RHEL 10 and its rebuilds (Rocky, AlmaLinux), and the Fedora releases
  that Fedora still supports
- **Windows**: `niac-<version>-windows-<arch>.zip` (amd64/arm64)

Or build from source (requires Go 1.27+):

```bash
git clone https://github.com/MustardSeedNetworks/niac-go
cd niac-go
make build

# Generate a starter config interactively
./niac init my-lab.yaml

# Validate
./niac validate my-lab.yaml

# Run once on eth0 in the foreground (needs CAP_NET_RAW or sudo)
sudo -H ./niac daemon --once eth0 my-lab.yaml --attachment-policy eth0=direct

# Or start the daemon + web UI (-H keeps the data directory root's own)
sudo -H ./niac daemon
# → open https://localhost:8445 and complete first-run setup
```

## Commands

<!-- BEGIN GENERATED COMMANDS -->

| Command | Description |
| --- | --- |
| `niac analyze-pcap <pcap-file>` | Summarise a packet capture by protocol |
| `niac analyze-walk <walk-file>` | Analyze an SNMP walk file: device, interfaces, and LLDP/CDP neighbors |
| `niac attachment-policy` | Approve the host interfaces simulations may bind |
| `niac backup <archive.tar.gz>` | Archive the content library |
| `niac completion [bash\|zsh\|fish\|powershell]` | Generate completion script |
| `niac config` | Configuration management tools |
| `niac content` | Install and inspect the on-disk content library |
| `niac daemon` | Run NIAC in daemon mode with web UI control |
| `niac dump` | Dump captured packets from a running NIAC simulation |
| `niac init [output-file]` | Interactive scenario wizard for quick configuration setup |
| `niac install-ca` | Trust NIAC's certificate in the OS trust store |
| `niac list` | List interfaces and demo content |
| `niac logs` | View and stream simulation logs |
| `niac man` | Generate man pages |
| `niac mibzip` | Convert SNMP walk files to and from MibZip format |
| `niac monitor` | Stream real-time statistics from a running NIAC simulation |
| `niac neighbors` | Display neighbor discovery table from LLDP/CDP protocols |
| `niac open` | Open the running NIAC in the default browser |
| `niac restore <archive.tar.gz>` | Restore a content library from a backup |
| `niac sanitize <input-walk> <output-walk>` | Sanitize SNMP walk files with NIAC branding |
| `niac scenario` | Manage built-in scenarios |
| `niac setup` | Create the administrator account without the web setup page |
| `niac simulation` | Control scenarios through the running NIAC daemon |
| `niac status` | Query the status of a running NIAC simulation |
| `niac support-bundle <bundle.tar.gz>` | Collect redacted diagnostics for support |
| `niac token` | Manage API tokens for scripts |
| `niac topology` | Network topology management commands |
| `niac update` | Install the newest NIAC release in place, or set the update mode |
| `niac validate <config-file>` | Validate a NIAC configuration file |
| `niac version` | Print the version, commit and build metadata |

<!-- END GENERATED COMMANDS -->

The table is generated from the command tree by `make cli-docs`. On Windows the
binary also carries `niac service` for Windows service management. Run
`niac <command> --help` for flags, or see [docs/CLI_REFERENCE.md](docs/CLI_REFERENCE.md).

## Architecture

```text
ui/src/             → React/TypeScript control plane (Vite)
                          ↓ npm run build
internal/api/ui/    → Built assets (embedded via go:embed)
                          ↓
cmd/niac/           → Cobra-based CLI (subcommands above)
internal/
├── api/            → HTTP/WebSocket handlers
├── protocols/      → Per-protocol simulators (arp, icmp, dhcp, snmp, …)
├── device/         → Device model + simulator loop
├── topology/       → Topology graph + neighbours
├── ipc/            → daemon ↔ runner socket
├── converter/      → YAML ↔ runtime config
└── version/        → Build metadata (injected via ldflags)
```

The frontend builds **directly into `internal/api/ui/`** and is embedded at
compile time — no copy step, no file syncing. One binary, no runtime
dependencies.

Architecture decisions live in [`docs/adr/`](docs/adr/). The
schema-generation pattern used to keep YAML schemas, Go structs, and
(soon) TypeScript types in sync is documented in
[ADR 0001](docs/adr/0001-schema-generation-from-go-structs.md).

## Configuration

YAML topology + per-device behaviour. Generate a starter with `niac init`
or copy a built-in scenario (`niac scenario list`). Schema is documented in
[`docs/schemas/niac.schema.json`](docs/schemas/niac.schema.json) and
regenerated by `make schema`.

```yaml
# minimal example
devices:
  - name: switch-1
    type: switch
    interfaces:
      - name: eth0
        ipv4: 192.168.1.10/24
        protocols: [arp, icmp, lldp, snmp]
```

## Demo Assets

Large example scenarios, walks, and captures are generated from the shared
NIAC demo catalog instead of being committed to this repo. Generation records
the immutable source commit and validates scenarios and walks before updating
the local examples:

```bash
./scripts/sync-demo-catalog.sh --sync
```

Windows:

```powershell
.\scripts\sync-demo-catalog.ps1 -Mode Sync
```

See [`docs/SHARED_DEMO_CATALOG.md`](docs/SHARED_DEMO_CATALOG.md).

## Build

| Command | Purpose |
| --------- | --------- |
| `make build` | Full build (frontend + backend) |
| `make quick` | Backend-only (dev iteration; do **not** ship) |
| `make test` | Go unit + integration tests |
| `make test-e2e` | Playwright UI tests |
| `make lint` | golangci-lint + Biome |
| `make fmt-check` | Format check (Go + TS) |
| `make fmt-all` | Auto-format everything |
| `make schema` | Regenerate JSON schema from `Config` struct |

Verified versions: **Go 1.27.5**, Node.js 26.13.0. golangci-lint is the version
`.github/workflows/ci.yml` pins; `make tools` installs it.
All release artifacts are built in GitHub Actions by the pinned `release.yml`
pipeline after release-please creates a `v*` tag. Linux and Apple Silicon macOS
use GoReleaser Cross; Windows uses native GitHub runners with CGO and the Npcap
SDK. Intel macOS is not a supported release target.

## Versioning & Releases

Conventional commits drive [release-please](https://github.com/googleapis/release-please).
`feat:` → minor bump, `fix:` → patch, `refactor:`/`chore:`/`ci:` →
no bump (use `Release-As:` footer to force). Tags trigger `release.yml`
which builds Linux, macOS, and Windows archives and attaches checksums plus
SLSA provenance to the GitHub release.

## Limits

NIAC ships as one unrestricted binary — no runtime tier, no activation, and no
outbound request unless an operator turns on the update check, which is off by
default ([Updating](docs/DEPLOYMENT.md#updating)). How many devices it simulates is sized to the memory NIAC may use
(in a container, the container's limit): about 1,000 devices per GiB after a
256 MiB reserve, so roughly 1,800 on a 2 GiB host and 16,000 on 16 GiB. Every
running session shares that budget, and at most 16 sessions run at once. These
are technical safety limits, not entitlements.

## License

[Business Source License 1.1](LICENSE) — free for non-commercial use;
commercial use requires a license. Converts to Apache-2.0 on the change
date stated in the LICENSE file. Matches the licensing on seed and stem.

For commercial licensing inquiries: `kris.armstrong@gmail.com`.

## Security

See [SECURITY.md](SECURITY.md) for the vulnerability-disclosure policy.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Related projects

NIAC is the simulator. Two sibling tools complete the Mustard Seed Networks
testing toolkit:

- **[seed](https://github.com/MustardSeedNetworks/seed)** — portable network diagnostic appliance
- **[stem](https://github.com/MustardSeedNetworks/stem)** — RFC-compliant network performance testing
