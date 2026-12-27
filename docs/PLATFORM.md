# Platform Support Guide

This document describes platform-specific requirements, capabilities, and limitations for NIAC-Go.

## Platform Support Matrix

| Feature | Linux | macOS | Windows |
| --------- | ------- | ------- | --------- |
| LLDP Discovery | Full | Full | Full |
| CDP Discovery | Full | Full | Full |
| ARP Scanning | Full | Full | Full |
| NDP (IPv6) | Full | Full | Full |
| Raw Packet Capture | Full | Full | Full* |
| Shipped scenario packs (all seven, access and trunk) | Full | Full | Not wire-tested |
| Wire test suite in CI | veth pair | feth pair | — |
| Performance | Best | Good | Good |
| Privilege Required | root/CAP_NET_RAW | root or `access_bpf` group | Administrator |

*Windows requires Npcap installation

NIAC simulates every device in its own userspace stack: it captures and injects
frames through libpcap (BPF on macOS) and never assigns a simulated address to
a kernel interface or creates a network namespace. A pack therefore runs the
same way on Linux and macOS. The merge queue proves it before every backend
change lands (pull requests run the Linux leg only): the `wire-packs` job
serves all seven shipped packs on a veth pair (Linux) and a feth pair (macOS),
and `wire-parity` fails the build if the two platforms' ARP, LLDP, CDP and SNMP
answers, and the router advertisements, differ in any field.

---

## Linux

Linux provides the best performance and most complete feature support.

### Requirements

- **Supported systems**: Ubuntu 24.04 LTS or later, Debian 13 or later, RHEL 10
  and its rebuilds (Rocky, AlmaLinux), and the Fedora releases that Fedora still
  supports; x86_64 and ARM64
- **Go Version**: 1.27.5+
- **Dependencies**: libpcap-dev

### Installation

```bash
# Ubuntu/Debian
sudo apt-get install libpcap-dev

# RHEL/CentOS/Fedora
sudo dnf install libpcap-devel

# Build
go build -o niac ./cmd/niac
```

### Privilege Requirements

NIAC requires raw socket access for packet capture. Options:

1. **Run as root** (simplest):

   ```bash
   sudo ./niac
   ```

2. **Use capabilities** (recommended for production):

   ```bash
   sudo setcap cap_net_raw,cap_net_admin=eip ./niac
   ./niac  # No sudo needed
   ```

### Performance Notes

- Linux uses AF_PACKET sockets for optimal performance
- Best throughput on high-speed networks (10GbE+)
- Lower latency than other platforms for protocol discovery

---

## macOS

macOS runs every scenario Linux does, including the shipped packs, in
`direct`, `access` and `trunk` attachment modes.

### Requirements

- **OS**: macOS 26 on Apple Silicon (the release target; Intel macOS is not built)
- **Dependencies**: libpcap, which ships with macOS

### Privilege Requirements

macOS uses BPF (Berkeley Packet Filter) devices, `/dev/bpf*`. The installed
launchd service runs as root. A daemon run by hand needs root, or an account
in the `access_bpf` group (Wireshark's ChmodBPF installer creates it).

### Serving a pack from a physical NIC

Approve the NIC for the mode the far end expects, then start the pack on it:

- **Access port** (the switch port is untagged in the attachment VLAN):
  `sudo niac attachment-policy add en10=access:200`
- **Trunk** (the switch port carries tagged VLANs): `trunk:200,210,...`

Do not create a macOS VLAN interface (`vlan0`) on the same NIC: the kernel then
takes tagged frames for that VLAN before NIAC sees them. The NIC's own address
does not matter as long as it is not inside a simulated network.

### A pack with no cable: the feth demo bed

A feth pair is two fake-ethernet interfaces peered back to back, the macOS
equivalent of a veth pair. NIAC serves on one end; a tester or capture tool
uses the other.

```bash
sudo ifconfig feth0 create
sudo ifconfig feth1 create
sudo ifconfig feth0 peer feth1
sudo ifconfig feth0 up
sudo ifconfig feth1 up
sudo niac attachment-policy add feth0=access:200
# then restart the daemon so it reads the policy, start the pack on feth0, and
# watch feth1 with Wireshark or `sudo tcpdump -eni feth1`
```

Remove the pair with `sudo ifconfig feth0 destroy; sudo ifconfig feth1 destroy`.
feth interfaces do not survive a reboot.

### Known Limitations

1. **Performance**: slightly higher per-frame latency than Linux AF_PACKET. A
   sweep of all 389 SNMP agents in the 543-device pack answers in one burst
   with no BPF drops on an M2.
2. **Client-kernel SLAAC**: the wire tests assert NIAC's router advertisements
   on both platforms, but that the _client kernel_ accepts one (installs the
   default route, forms the SLAAC address) is asserted on Linux only. The macOS
   kernel does not act on advertisements heard on a feth: router discovery
   there belongs to configd, which does not manage it
   (`internal/wiretest/ra_client_darwin_test.go`).

---

## Windows

Windows provides full functionality with Npcap dependency.

### Requirements

- **Minimum OS**: Windows 10 version 1903 or later, Windows 11
- **Architecture**: x86_64 (AMD64)
- **Go Version**: 1.27.5+
- **Dependencies**: Npcap (https://npcap.com)

### Installation

1. **Install the MSI** (`niac-<version>-windows-amd64.msi`) from the release.
   It starts the official Npcap installer when Npcap is missing; keep
   **"Install Npcap in WinPcap API-compatible Mode"** checked.

2. **Silent install**: `msiexec /i niac-<version>-windows-amd64.msi /qn`, with
   Npcap installed separately from https://npcap.com/#download.

3. **Or build from source**:

   ```powershell
   go build -o niac.exe ./cmd/niac
   ```

### Privilege Requirements

Run as Administrator:

- Right-click Command Prompt/PowerShell → "Run as administrator"
- Or use elevated terminal in Windows Terminal

```powershell
# Run NiAC
.\niac.exe
```

### Known Limitations

1. **Npcap Required**: WinPcap is deprecated; use Npcap
2. **Interface Names**: Use adapter names from `ipconfig /all` or NIAC's interface list
3. **Firewall**: Windows Defender Firewall may block some traffic; add exceptions if needed
4. **Performance**: Good but slightly behind Linux on high-speed networks

### Windows 11 Specific Notes

- Npcap 1.60+ recommended for Windows 11 compatibility
- Some older NICs may have driver compatibility issues
- Virtual adapters (Hyper-V, WSL) may not support all capture features

### Troubleshooting

**"No interfaces found" error:**

1. Verify Npcap is installed: Check Programs and Features
2. Reinstall Npcap with WinPcap compatibility mode
3. Run as Administrator

**"Access denied" error:**

1. Ensure running as Administrator
2. Check Windows Defender Firewall settings
3. Temporarily disable antivirus to test

---

## Release Architecture Support

| Architecture | Linux | macOS | Windows |
| -------------- | ------- | ------- | --------- |
| x86_64 (AMD64) | ✓ | - | ✓ |
| ARM64 | ✓ | ✓ (Apple Silicon) | ✓ |

### Cross-Compilation

```bash
# Linux AMD64
GOOS=linux GOARCH=amd64 go build -o niac-linux-amd64 ./cmd/niac

# Linux ARM64
GOOS=linux GOARCH=arm64 go build -o niac-linux-arm64 ./cmd/niac

# macOS ARM64 (Apple Silicon)
GOOS=darwin GOARCH=arm64 go build -o niac-darwin-arm64 ./cmd/niac

# Windows AMD64
GOOS=windows GOARCH=amd64 go build -o niac-windows-amd64.exe ./cmd/niac
```

---

## Feature Comparison by Platform

### Protocol Support

All protocols are supported on all platforms:

- LLDP (Link Layer Discovery Protocol)
- CDP (Cisco Discovery Protocol)
- ARP (Address Resolution Protocol)
- NDP (Neighbor Discovery Protocol for IPv6)

### Performance Characteristics

| Metric | Linux | macOS | Windows |
| -------- | ------- | ------- | --------- |
| Packet capture latency | Lowest | Low | Medium |
| High-speed capture (10GbE) | Excellent | Good | Good |
| CPU efficiency | Best | Good | Good |
| Memory usage | Lowest | Low | Medium |

### Debug Features

Debug verbosity is one global level and behaves the same on every platform:

```bash
sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct   # 0 quiet .. 3 trace
```

---

## Release Artifacts

GitHub Actions owns every release build. GoReleaser Cross produces Linux and
Apple Silicon macOS artifacts on Linux; native GitHub Windows runners produce
the CGO-enabled Windows artifacts. Local builds are development-only, and Intel
macOS is not a release target. GitHub Releases is the canonical distribution
channel.

---

## Getting Help

For platform-specific issues:

1. Check this document first
2. Review `docs/TROUBLESHOOTING.md`
3. Run with `--debug` flags to gather diagnostic info
4. Report issues at: https://github.com/MustardSeedNetworks/niac-go/issues

Include in bug reports:

- Platform and OS version
- NIAC version (`niac --version`)
- Go version (`go version`)
- Npcap version (Windows only)
- Full error message and debug output
