# Platform matrix

Per-platform evidence for the v1 exit criterion "the platform matrix is
recorded with per-cell command output" (plan row P5-4).

Every cell below was taken against a **release artifact downloaded from the
GitHub release and checked against the signed checksum manifest** — not a local
build. A cell with no recorded output is not a cell that passed; it says
`not taken` and why.

**Release under test:** each section names its own release. The macOS and
Ubuntu cells were taken against `v0.95.53` (commit `45bd8e14`); the Fedora,
Windows and Docker cells were taken later against the releases named in the
summary table and in each transcript. The Windows 11 ARM64 cell was
taken against `v0.152.0` (commit `d6ef151d`).

## Summary

| Platform | Artifact | Runs | Serves HTTPS | Embedded UI | Capture |
| --- | --- | --- | --- | --- | --- |
| macOS 26 (Apple Silicon) | `darwin-arm64.tar.gz` | yes | yes | yes | see the `.pkg` cell |
| macOS 27 (Apple Silicon, `v0.153.1`) | `darwin-arm64.pkg` | yes | yes | yes | simulation on a `feth` pair |
| Ubuntu 24.04 (x86_64) | `linux-amd64.tar.gz`, `.deb` | yes | yes | yes | yes |
| Fedora 44 (`v0.112.1`) | `x86_64.rpm` | yes | yes | yes | simulation on a dummy link |
| Windows 11 (x86_64) | `windows-amd64.zip` | yes | yes | yes | not taken — [no host](#windows-11-x86_64-dev-win11-02); taken on ARM64 |
| Windows 11 ARM64 (`v0.152.0`) | `windows-arm64.zip` | yes | yes | yes | yes — Npcap 1.90, simulation answers ARP and ICMP on the wire |
| Docker (`v0.111.0`) | `deploy/docker` image | yes | yes | yes | simulation on a dummy link |

"Embedded UI" is a non-empty `uiBuildHash` in `/__version`, which is what
proves the artifact came through the make pipeline rather than a bare
`go build`.

## macOS 26, Apple Silicon

```text
$ sha256sum niac-0.95.53-darwin-arm64.tar.gz
0d62781c9a876785ebfa526447dd08cc440cd4104326c2edcfa4b0c0873701e5
$ grep darwin-arm64.tar.gz checksums.txt
0d62781c9a876785ebfa526447dd08cc440cd4104326c2edcfa4b0c0873701e5  niac-0.95.53-darwin-arm64.tar.gz

$ ./niac version
niac 0.95.53 (commit: 45bd8e140896d50db31fa85b206f9b9bd5d382f4, built: 2026-09-11T16:54:53Z)

$ curl -sk https://127.0.0.1:18448/__version
{
    "buildTime": "2026-09-11T16:54:53Z",
    "commit": "45bd8e1",
    "goVersion": "go1.27.0",
    "platform": "darwin/arm64",
    "uiBuildHash": "c5f0f6cb7ab77b7366b26d01c3f27997",
    "version": "0.95.53"
}
```

This run installed the archive. The signed, notarized `.pkg` is the next cell.

## macOS 27, Apple Silicon, `.pkg`

Taken 2026-12-20 against `v0.153.1` (commit `0dc8c8b`). The package, built by
the release workflow's `macos-pkg` job (see [DISTRIBUTION.md](DISTRIBUTION.md)),
is notarized by Apple and matched `checksums.txt`:

```text
$ grep 'darwin-arm64.pkg$' checksums.txt
aaf916c9e85331afc81c17ae5a7b460186243470f9dba442178cd13179886dd4  niac-0.153.1-darwin-arm64.pkg
```

It upgraded an installed `0.146.1` in place:

- the installer reported "The upgrade was successful"
- launchd's `com.niac` was running, on its first run, and had not exited
- `/__version` reported `0.153.1`, commit `0dc8c8b`, with a `uiBuildHash`
- setup status reported `needsSetup: false`, so the account was kept

Capture was exercised the same day on that install. With `feth0` and `feth1`
peered and `feth0` approved as an access port, the Hospital pack started on
`feth0`, and `tcpdump -eni feth1 -c 40` captured 40 of 40 frames with none
dropped: spanning tree from `MED-ACC-SW01` every 2 s, LLDP and CDPv2 every 15 s.

## Ubuntu 24.04, x86_64 (`dev-srv-ubuntu`)

```text
$ sha256sum niac-0.95.53-linux-amd64.tar.gz
500a9c426ab4c863b80149387922c84ea4f4dc1eeca226bb77d8b3734d65c7a2
$ grep linux-amd64.tar.gz checksums.txt
500a9c426ab4c863b80149387922c84ea4f4dc1eeca226bb77d8b3734d65c7a2  niac-0.95.53-linux-amd64.tar.gz

$ ./niac version
niac 0.95.53 (commit: 45bd8e140896d50db31fa85b206f9b9bd5d382f4, built: 2026-09-11T16:54:53Z)
```

The acceptance harness drove this artifact, which covers HTTPS, the embedded
UI, the bearer and CSRF middleware, and capture through a live scenario:

```text
$ NIAC_ACCEPTANCE_BINARY=/tmp/relcheck/niac go test -tags acceptance ./internal/acceptance/harness/...
--- PASS: TestReleasedBinaryReportsItsBuild (0.60s)
--- PASS: TestReleasedBinaryRefusesAnUnauthenticatedMutation (1.97s)
--- PASS: TestReleasedBinaryRefusesACheckpointOnAnAbsentSession (1.36s)
--- PASS: TestReleasedBinaryPreflightsWithoutStarting (4.57s)
ok  	internal/acceptance/harness	8.502s

$ sudo NIAC_ACCEPTANCE_BINARY=/tmp/relcheck/niac \
    go test -tags integration ./internal/wiretest/ -run TestReleasedBinaryCheckpointsMutatesAndResets
--- PASS: TestReleasedBinaryCheckpointsMutatesAndResets (1.46s)
```

### Package install and upgrade

`make deploy-validate` installed the `.deb` over an existing **0.95.38**, so
this is a real cross-version upgrade rather than the same-version no-op that
cannot prove an upgrade path:

```text
$ make deploy-validate HOST=dev-srv-ubuntu RELEASE=v0.95.53
{
  "commitFull": "45bd8e140896d50db31fa85b206f9b9bd5d382f4",
  "platform": "linux/amd64",
  "uiBuildHash": "c5f0f6cb7ab77b7366b26d01c3f27997",
  "version": "0.95.53"
}
PASS /__version still correct after installing over an existing configuration

==> Watching for a restart loop for 30s
PASS niac.service active, NRestarts unchanged at 0
```

That covers the "install must not crash-loop an existing config" clause
directly — the failure seed#377 taught us to check for.

## Fedora 44, x86_64 (`dev-srv-fedora`)

`v0.95.53` could not start here: the binary carried Debian's libpcap SONAME
(#1999), fixed at `cbaad8d3` after that tag. The cell was retaken on
2026-10-07 against `v0.112.1`. The RPM matches the signed manifest, and the
package installed on the host has the same header digest as the verified file:

```text
$ cosign verify-blob --bundle checksums.txt.cosign.bundle \
    --certificate-identity-regexp '^https://github.com/MustardSeedNetworks/niac-go/\.github/workflows/release\.yml@' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
Verified OK
$ sha256sum niac-0.112.1-1.x86_64.rpm
b0b12cfdd4b56ea29a5b9f56296f6e494afe0520758247bef20fcf2fd9c6e7b4  niac-0.112.1-1.x86_64.rpm
$ grep 'x86_64.rpm$' checksums.txt
b0b12cfdd4b56ea29a5b9f56296f6e494afe0520758247bef20fcf2fd9c6e7b4  niac-0.112.1-1.x86_64.rpm
$ rpm -qp --qf '%{SHA256HEADER}\n' niac-0.112.1-1.x86_64.rpm
d5adcbf75a328dad01194de097251d32e98129cf5ea101769d158b36fcfaba54
dev-srv-fedora$ rpm -q --qf '%{SHA256HEADER}\n' niac
d5adcbf75a328dad01194de097251d32e98129cf5ea101769d158b36fcfaba54
```

The binary links libc alone, so no distribution libpcap is involved:

```text
dev-srv-fedora$ ldd /usr/bin/niac
	linux-vdso.so.1
	libc.so.6 => /lib64/libc.so.6
	/lib64/ld-linux-x86-64.so.2
dev-srv-fedora$ niac version
niac 0.112.1 (commit: 9838004238814f59bfb753c76380b6db533cecf9, built: 2026-10-05T23:50:28Z)
```

`make deploy-validate` installed `v0.112.0` over the host's existing `0.109.0`
configuration, started a simulation on a dummy link, then upgraded to
`v0.112.1` with that simulation running:

```text
$ make deploy-validate HOST=dev-srv-fedora RELEASE=v0.112.1
==> Install 1 of 2: v0.112.0 (this host may or may not already carry a configuration)
PASS /__version reports 0.112.0 with a non-empty uiBuildHash
==> Start a simulation on v0.112.0, so the upgrade runs against recovery state
PASS basic-network runs as deploy-validate-pre on niac-dv-pre
==> Install 2 of 2: v0.112.1, over the configuration the first one created
{
  "buildTime": "2026-10-05T23:50:28Z",
  "commit": "9838004",
  "platform": "linux/amd64",
  "uiBuildHash": "f1d267a8a4102d89b122a382451f8b57",
  "version": "0.112.1"
}
PASS /__version reports 0.112.1 after installing over an existing configuration
==> Watching for a restart loop for 30s
PASS niac.service active, NRestarts unchanged at 0
PASS a simulation is running after the upgrade
PASS deploy-validate-pre recovered across the upgrade
PASS basic-network started as deploy-validate-post after the upgrade
deploy-validate: v0.112.1 on dev-srv-fedora
```

The RPM upgrade runs the new `%post` before the old `%preun`; the
scriptlet-ordering defect that stopped the service there (#2085) does not
recur: the service stays active with no restarts.

## Windows 11, x86_64 (`dev-win11-02`)

```text
Microsoft Windows [Version 10.0.26200.9445]

PS> Get-FileHash niac.zip -Algorithm SHA256
3ED245969D1A6081EB65FD6BD365795C98D2C80B5B44720E7C5B6B33931911EB
$ grep windows-amd64.zip checksums.txt
3ed245969d1a6081eb65fd6bd365795c98d2c80b5b44720e7c5b6b33931911eb  niac-0.95.53-windows-amd64.zip

PS> niac.exe version
niac 0.95.53 (commit: 45bd8e140896d50db31fa85b206f9b9bd5d382f4, built: 2026-09-11T17:28:09Z)

PS> curl.exe -sk https://127.0.0.1:18447/__version
{
  "buildTime": "2026-09-11T17:28:09Z",
  "commit": "45bd8e1",
  "goVersion": "go1.27.0",
  "platform": "windows/amd64",
  "uiBuildHash": "c5f0f6cb7ab77b7366b26d01c3f27997",
  "version": "0.95.53"
}
```

Note the Windows artifact has its own `buildTime` — it is built separately from
the goreleaser-cross job, with the Npcap SDK.

**Capture is not verified on x86_64 Windows.** `dev-win11-02` had no Npcap when
this was taken. `dev-win11` has had it since 2026-10-16, but the storage that
holds its disk has been offline since 2026-12-16, so there is no x86_64 Windows
host to take the cell on. The ARM64 cell below covers capture and simulation
through Npcap; the two builds share all of that code and differ in the target
architecture. Until an x86_64 host is back, this cell covers install, start and
serve only.

## Windows 11, ARM64 (`utm-win11`)

Taken 2026-12-17 on a fresh Windows 11 Pro ARM64 VM (UTM on Apple Silicon,
build 26300, nothing else installed) against `v0.152.0`. The checksum manifest
was verified on the Mac and the archive hashed on the VM:

```text
$ cosign verify-blob --bundle checksums.txt.cosign.bundle \
    --certificate-identity-regexp '^https://github.com/MustardSeedNetworks/niac-go/\.github/workflows/release\.yml@' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
Verified OK
$ grep windows-arm64.zip checksums.txt
0d7d87c46832e2c2757013fc004646df7bb5bb24fc4c03e327dcfed8e2c61bfa  niac-0.152.0-windows-arm64.zip

PS> (Get-FileHash niac-0.152.0-windows-arm64.zip -Algorithm SHA256).Hash
0D7D87C46832E2C2757013FC004646DF7BB5BB24FC4C03E327DCFED8E2C61BFA
PS> .\niac.exe version
niac 0.152.0 (commit: d6ef151d20c16a51f290901a4fbd5b262e69d139, built: 2026-12-17T15:49:12Z)
```

Install, first-run setup from an elevated shell, sign-in, and a same-version
reinstall over the configuration the first install left:

```text
PS> .\install.ps1            # exit 0
Service installed successfully. It starts automatically on boot.
  Listener is loopback only; no firewall rule needed.
Service started.
  Updates are off: NiAC makes no update request. ...
Trusted C:\ProgramData\NiAC\certs\server.crt
  SHA-256:     06:88:D0:25:AD:CB:92:2F:AF:66:8F:C1:D1:6C:37:ED:3F:A6:59:0A:64:A3:41:7A:D3:E5:FC:66:00:65:9D:07
Installation complete!

PS> Get-NetTCPConnection -LocalPort 8445 -State Listen
127.0.0.1         8445
PS> curl.exe -sk https://127.0.0.1:8445/__version
{"buildTime":"2026-12-17T15:49:12Z","commit":"d6ef151","platform":"windows/arm64",
 "tlsFingerprint":"06:88:D0:25:…:65:9D:07","uiBuildHash":"de4d7b098ca9061895fe3a01c841c46f","version":"0.152.0"}

PS> niac service stop; niac setup --generate-password; niac service start
Administrator account "admin" created in C:\ProgramData\NiAC.
PS> icacls C:\ProgramData\NiAC\auth\credential.key
NT AUTHORITY\SYSTEM:(F)
BUILTIN\Administrators:(F)
PS> curl.exe … -X POST /api/v1/auth/login        # HTTP 200
PS> curl.exe … /api/v1/auth/scope                # {"scope":"admin","username":"admin"}
PS> curl.exe -sk /api/v1/auth/scope (no cookie)  # HTTP 401
service PID unchanged over 30 s, Running

PS> .\install.ps1            # reinstall, exit 0
  Stopping existing Windows service...
Service started.
version 0.152.0, platform windows/arm64, TLS fingerprint unchanged
service PID unchanged over 30 s, Running; the admin sign-in still works
```

The service binding after `niac setup` is the retake of #3489, fixed by #3494.

Without Npcap, interface listing fails on `couldn't load wpcap.dll` with no
install hint (#3565). The free Npcap installer has no silent mode, so the
owner installed Npcap 1.90 from the VM console in WinPcap API-compatible
mode. Capture and simulation on that Npcap device, with the Mac on the UTM
shared network (`bridge100`, 192.168.66.1) as the peer:

```text
PS> niac list interfaces
\Device\NPF_{AEDEAEBC-C9E5-4FD8-92FE-BB32B5242B8B} Red Hat VirtIO Ethernet Adapter
  IP: 192.168.66.3
\Device\NPF_Loopback     Adapter for loopback traffic capture

PS> niac attachment-policy add '\Device\NPF_{AEDEAEBC-C9E5-4FD8-92FE-BB32B5242B8B}=direct'
PS> curl.exe … -X POST /api/v1/simulation/preflight   # one router, 192.168.66.250, MAC 02:00:5e:66:00:fa
{"safe":true,"topology":{"binding":{"interface":"\\Device\\NPF_{AEDEAEBC-…}","mode":"direct",…},"diagnostics":[]}
PS> curl.exe … -X POST /api/v1/simulation             # HTTP 201
{"running":true,"interface":"\\Device\\NPF_{AEDEAEBC-…}","attachmentMode":"direct","deviceCount":1,…}

mac$ ping -c 4 192.168.66.250
4 packets transmitted, 4 packets received, 0.0% packet loss
mac$ arp -an | grep 192.168.66.250
? (192.168.66.250) at 2:0:5e:66:0:fa on bridge100 ifscope [bridge]

PS> curl.exe … /api/v1/stats
"stack":{"packetsSent":6,"packetsReceived":408,"arpReplies":2,"icmpRequests":4,"icmpReplies":4,"errors":0,…}
PS> curl.exe … -X DELETE /api/v1/simulation           # {"status":"stopped"}
```

The start accepting the `\Device\NPF_{GUID}` name is the retake of #3491,
fixed by #3505. The Windows release ships no built-in scenarios (#3567), so
the session ran inline configuration.

## Docker

Taken 2026-10-05 on `dev-srv-ubuntu` (Docker 29.1.3) against `v0.111.0`,
upgrading from `v0.110.0` on the same volume. Each image installs its
release's `linux-amd64.tar.gz` after checking it against that release's
`checksums.txt`. This host also runs a package install on 8445, hence the
port:

```text
$ scripts/lab/docker-validate.sh --port 8449
==> Validating the NIAC image for v0.111.0 (first run: v0.110.0)
PASS built niac:0.110.0 and niac:0.111.0 from their release archives
==> Run 1 of 2: v0.110.0 on a new volume
PASS /__version reports 0.110.0 with a non-empty uiBuildHash
PASS basic-network runs as docker-validate-pre on niac-dk-pre
==> Run 2 of 2: v0.111.0 over the volume run 1 left
PASS /__version reports 0.111.0 over the existing volume
==> Watching for a restart loop for 30s
PASS container running, RestartCount 0
PASS docker-validate-pre recovered across the upgrade
PASS a new simulation starts after the upgrade
==> Docker deployment validation PASSED for v0.111.0
```

## Browsers

The browser matrix is exercised per-PR by the Playwright suite on Chromium
and WebKit, the fleet policy. Native Safari and Edge acceptance is recorded
separately in the v1 plan and is an owner-run check, not an automated one.

## What is still open

Capture on x86_64 Windows, once a host with Npcap is available.
