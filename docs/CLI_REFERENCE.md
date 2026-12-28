# NIAC CLI Reference

Complete command-line reference for NIAC-Go.

## Table of Contents

- [Global Flags](#global-flags)
- [Commands](#commands) — generated from the command tree
- [Platform-specific commands](#platform-specific-commands)
- [Commands that need root](#commands-that-need-root)
- [Direct Invocation Mode](#direct-invocation-mode)
- [Examples](#examples)

## Global Flags

```bash
--help, -h      Show help for any command
--version       Show version information
```

<!-- BEGIN GENERATED COMMANDS -->

## Commands

- [`niac analyze-pcap`](#niac-analyze-pcap) — summarise a packet capture by protocol
- [`niac analyze-walk`](#niac-analyze-walk) — analyze an SNMP walk file: device, interfaces, and LLDP/CDP neighbors
- [`niac attachment-policy`](#niac-attachment-policy) — approve the host interfaces simulations may bind
- [`niac attachment-policy add`](#niac-attachment-policy-add) — approve an interface in the policy file
- [`niac attachment-policy list`](#niac-attachment-policy-list) — list the policies in the policy file
- [`niac attachment-policy remove`](#niac-attachment-policy-remove) — withdraw an approval from the policy file
- [`niac backup`](#niac-backup) — archive the content library
- [`niac completion`](#niac-completion) — generate completion script
- [`niac config`](#niac-config) — configuration management tools
- [`niac config diff`](#niac-config-diff) — compare two configurations
- [`niac config edit`](#niac-config-edit) — open a configuration in $EDITOR and validate the result
- [`niac config export`](#niac-config-export) — export configuration to YAML
- [`niac config generate`](#niac-config-generate) — interactive configuration generator
- [`niac config interface`](#niac-config-interface) — manage device interface metadata
- [`niac config interface set`](#niac-config-interface-set) — set speed, duplex, and status for a device interface
- [`niac config merge`](#niac-config-merge) — merge two configurations
- [`niac content`](#niac-content) — install and inspect the on-disk content library
- [`niac content install`](#niac-content-install) — install a content bundle into the library
- [`niac content list`](#niac-content-list) — list what's installed in the library
- [`niac daemon`](#niac-daemon) — run NIAC in daemon mode with web UI control
- [`niac dump`](#niac-dump) — dump captured packets from a running NIAC simulation
- [`niac init`](#niac-init) — interactive scenario wizard for quick configuration setup
- [`niac install-ca`](#niac-install-ca) — trust NIAC's certificate in the OS trust store
- [`niac list`](#niac-list) — list interfaces and demo content
- [`niac list captures`](#niac-list-captures) — list packet captures
- [`niac list interfaces`](#niac-list-interfaces) — list available network interfaces
- [`niac list scenarios`](#niac-list-scenarios) — list runnable scenarios
- [`niac list walks`](#niac-list-walks) — list SNMP walk files
- [`niac logs`](#niac-logs) — view and stream simulation logs
- [`niac logs tail`](#niac-logs-tail) — stream logs from a running simulation
- [`niac man`](#niac-man) — generate man pages
- [`niac mibzip`](#niac-mibzip) — convert SNMP walk files to and from MibZip format
- [`niac mibzip compress`](#niac-mibzip-compress) — compress a text SNMP walk file
- [`niac mibzip expand`](#niac-mibzip-expand) — expand a MibZip file to text
- [`niac mibzip inspect`](#niac-mibzip-inspect) — inspect a file for MibZip format
- [`niac monitor`](#niac-monitor) — stream real-time statistics from a running NIAC simulation
- [`niac neighbors`](#niac-neighbors) — display neighbor discovery table from LLDP/CDP protocols
- [`niac neighbors watch`](#niac-neighbors-watch) — watch neighbor table for live updates
- [`niac open`](#niac-open) — open the running NIAC in the default browser
- [`niac restore`](#niac-restore) — restore a content library from a backup
- [`niac sanitize`](#niac-sanitize) — sanitize SNMP walk files with NIAC branding
- [`niac scenario`](#niac-scenario) — manage built-in scenarios
- [`niac scenario apply`](#niac-scenario-apply) — validate and display scenario information
- [`niac scenario generate`](#niac-scenario-generate) — generate a scenario pack
- [`niac scenario list`](#niac-scenario-list) — list available scenarios and scenario packs
- [`niac scenario show`](#niac-scenario-show) — show scenario contents
- [`niac scenario use`](#niac-scenario-use) — copy scenario to a new file
- [`niac setup`](#niac-setup) — create the administrator account without the web setup page
- [`niac setup link`](#niac-setup-link) — print or open the first-run link for the installed service
- [`niac setup reset`](#niac-setup-reset) — remove the installed service's setup-code directory
- [`niac simulation`](#niac-simulation) — control scenarios through the running NIAC daemon
- [`niac simulation forget`](#niac-simulation-forget) — forget a simulation that did not restart
- [`niac simulation preflight`](#niac-simulation-preflight) — validate a scenario through the daemon
- [`niac simulation select`](#niac-simulation-select) — select the scenario used by global status views
- [`niac simulation start`](#niac-simulation-start) — start a scenario through the daemon
- [`niac simulation stop`](#niac-simulation-stop) — stop one running scenario
- [`niac status`](#niac-status) — query the status of a running NIAC simulation
- [`niac support-bundle`](#niac-support-bundle) — collect redacted diagnostics for support
- [`niac token`](#niac-token) — manage API tokens for scripts
- [`niac token create`](#niac-token-create) — make a token, print it once and add it to the token file
- [`niac token list`](#niac-token-list) — list the tokens in the token file by name and scope
- [`niac token revoke`](#niac-token-revoke) — remove a token from the token file
- [`niac topology`](#niac-topology) — network topology management commands
- [`niac topology export`](#niac-topology-export) — export current network topology
- [`niac update`](#niac-update) — install the newest NIAC release in place, or set the update mode
- [`niac validate`](#niac-validate) — validate a NIAC configuration file
- [`niac version`](#niac-version) — print the version, commit and build metadata

### `niac analyze-pcap`

Summarise a packet capture by protocol.

```text
niac analyze-pcap <pcap-file> [flags]
```

```text
Parse a PCAP file and emit protocol counters for rapid troubleshooting.
The tool classifies packets into ARP, LLDP, CDP, STP, IPv4, IPv6, TCP, UDP,
and generic application protocols.
```

Flags:

```text
      --output string          Output format (text, json, yaml) (default "text")
      --packets[=true|false]   List every packet, the same rows the web packet list shows
```

Examples:

```bash
# Summarise a capture (text output)
niac analyze-pcap capture.pcap

# Machine-readable JSON output
niac analyze-pcap --output json capture.pcap

# YAML output (handy for diffing two captures)
niac analyze-pcap --output yaml capture.pcap

# Every packet, the same rows the web packet list shows
niac analyze-pcap --packets capture.pcap
```

### `niac analyze-walk`

Analyze an SNMP walk file: device, interfaces, and LLDP/CDP neighbors.

```text
niac analyze-walk <walk-file> [flags]
```

```text
Analyze an SNMP walk file and extract device identity, the interface
inventory, and LLDP/CDP neighbor adjacencies.

The tool parses these standard SNMP MIBs:
  • SNMPv2-MIB        (system identity)
  • IF-MIB + ifXTable (interfaces: index, name, type, speed, status, MAC)
  • LLDP-MIB          (LLDP neighbors)
  • CISCO-CDP-MIB     (CDP neighbors)
```

Flags:

```text
      --graphviz string               Write Graphviz (DOT) neighbor graph to file (use '-' for stdout)
      --output string                 Output format (yaml, json, text) (default "yaml")
      --show-neighbors[=true|false]   Show neighbor relationships only
```

Examples:

```bash
# Analyze and output as YAML
niac analyze-walk device.walk

# Output as JSON
niac analyze-walk --output json device.walk

# Show only neighbor relationships
niac analyze-walk --show-neighbors device.walk

# Write a Graphviz (DOT) neighbor graph
niac analyze-walk --graphviz topology.dot device.walk
```

### `niac attachment-policy`

Approve the host interfaces simulations may bind.

```text
niac attachment-policy
```

```text
Manage the root-owned policy file listing the physical attachments the daemon
approves: which host interface a simulation may bind, in which mode, on which
VLANs. A scenario that routes through a host interface fails preflight with
attachment_policy_denied until its interface is approved. An administrator
approves, changes and removes approvals in the web UI under Settings >
Interfaces, or approves one when starting on it (the Simulation page, or
'niac simulation start --approve-interface'); the daemon records each in this
same file. These commands edit the file directly, as root, for scripted
installs and for a host where the daemon cannot reach the root helper; a
--attachment-policy flag approves for one daemon run.

The file is attachment-policy.conf in the daemon's configuration directory:
/usr/local/niac on macOS, /etc/niac on Linux, %ProgramData%\NiAC on Windows.
It holds one policy per line in the --attachment-policy syntax
(INTERFACE=direct, INTERFACE=access:VLAN, or INTERFACE=trunk:VLAN,...); blank lines and lines starting with # are ignored.
The running daemon checks it every two seconds (and on SIGHUP) and applies a
change without a restart, so running scenarios keep running. It merges with
--attachment-policy flags: the same policy in both counts once; a contradiction
stops the daemon at start and is ignored, with the reason in the log, on a live
reload. A file
anyone but root (SYSTEM or Administrators on Windows) could have written is
ignored. Only an administrator can edit approvals through the daemon. A
daemon running as root (SYSTEM on Windows) writes the file itself; the Linux
package's daemon, which runs as the account niac, writes it through the root
helper behind niac-attachment-approve.socket.
```

Examples:

```bash
# Approve a directly connected tester on en16; the daemon applies it live
sudo niac attachment-policy add en16=direct

# See what the file approves
niac attachment-policy list
```

### `niac attachment-policy add`

Approve an interface in the policy file.

```text
niac attachment-policy add <POLICY> [flags]
```

```text
Add one policy to the policy file, creating the file if needed. Run as root
(an elevated shell on Windows). Adding a policy the file already holds changes
nothing. A policy that cannot sit beside the interface's existing ones (direct
beside anything else) is refused with the command that replaces them;
--replace switches the interface instead: direct and the tagged modes replace
each other, access moves to the new VLAN, and a trunk widens to carry it. The running
daemon picks the change up within a few seconds; no restart.
```

Flags:

```text
      --replace[=true|false]   Replace what this policy contradicts: direct and tagged modes swap, access moves, a trunk widens
```

Examples:

```bash
sudo niac attachment-policy add en16=direct
sudo niac attachment-policy add eth0=access:200
sudo niac attachment-policy add eth0=trunk:200,201,202
sudo niac attachment-policy add --replace en10=trunk:200
```

### `niac attachment-policy list`

List the policies in the policy file.

```text
niac attachment-policy list
```

```text
List the policies in the policy file. Policies passed to the daemon as flags
are not in the file; 'GET /api/v1/attachment-policies' lists what the running
daemon actually approved. On Linux the package makes /etc/niac readable only
by root and the account niac, so run it with sudo there.
```

Examples:

```bash
niac attachment-policy list
```

### `niac attachment-policy remove`

Withdraw an approval from the policy file.

```text
niac attachment-policy remove <POLICY|INTERFACE>
```

```text
Remove a policy from the policy file: one line exactly as 'list' prints it,
or every policy for an interface given by name alone. Run as root (an elevated
shell on Windows). A policy the daemon was given as a flag is not in the file
and is removed by dropping the flag. The running daemon picks the change up
within a few seconds; a scenario already running on the interface keeps
running until it stops.
```

Examples:

```bash
sudo niac attachment-policy remove en16=direct
sudo niac attachment-policy remove en10
```

### `niac backup`

Archive the content library.

```text
niac backup <archive.tar.gz> [flags]
```

```text
Archive the content library -- networks, walks, captures, drafts and
device profiles -- into a single compressed file.

The archive holds authored content and nothing else. Certificates, the run
history database and the daemon token stay behind: they are the identity of
this host, not authored truth, and a backup carrying them would move a private
key onto whatever machine restores it. Anything else in the library's directory is
left out too, and named.

The archive begins with backup.json, which says which versions of NIAC can
restore it. A device profile that this version cannot use is backed up as it is.

Two backups of an unchanged library are byte-identical, so a diff of the
archives is a diff of the content.

A link or any other non-regular file in the library fails the backup rather
than being left out, and so does a library larger than a restore accepts:
100,000 files, 1 GiB each, 16 GiB in all.

The installed service has a library of its own, which this backs up when it is
run with sudo or, on Windows, from an elevated prompt.

In the web UI: Settings > Daemon > Back up library.
```

Flags:

```text
      --library string   Content library directory (default: the installed service's for an administrator, else your own)
```

Examples:

```bash
# Back the library up
niac backup niac-library.tar.gz

# Back up the installed service's library (Linux)
sudo niac backup niac-library.tar.gz

# Back up a library somewhere other than the default
niac backup niac-library.tar.gz --library /var/lib/niac/.niac/library
```

### `niac completion`

Generate completion script.

```text
niac completion [bash|zsh|fish|powershell]
```

```text
Generate shell completion script for NIAC.

To load completions:

Bash:
  $ source <(niac completion bash)

  # To load completions for each session, execute once:
  # Linux:
  $ niac completion bash > /etc/bash_completion.d/niac
  # macOS:
  $ niac completion bash > $(brew --prefix)/etc/bash_completion.d/niac

Zsh:
  # If shell completion is not already enabled in your environment,
  # you will need to enable it.  You can execute the following once:
  $ echo "autoload -U compinit; compinit" >> ~/.zshrc

  # To load completions for each session, execute once:
  $ niac completion zsh > "${fpath[1]}/_niac"

  # You will need to start a new shell for this setup to take effect.

Fish:
  $ niac completion fish | source

  # To load completions for each session, execute once:
  $ niac completion fish > ~/.config/fish/completions/niac.fish

PowerShell:
  PS> niac completion powershell | Out-String | Invoke-Expression

  # To load completions for every new session, run:
  PS> niac completion powershell > niac.ps1
  # and source this file from your PowerShell profile.
```

### `niac config`

Configuration management tools.

```text
niac config
```

```text
Tools for exporting, comparing, and merging NIAC configurations.
```

Examples:

```bash
# Export configuration to new file
niac config export input.yaml output.yaml

# Compare two configurations
niac config diff config1.yaml config2.yaml

# Edit a configuration in $EDITOR and validate it
niac config edit config.yaml

# Merge configurations
niac config merge base.yaml overlay.yaml merged.yaml
```

### `niac config diff`

Compare two configurations.

```text
niac config diff <file1> <file2>
```

```text
Compare two NIAC configuration files and show differences.

The whole scenario is compared: devices, networks, attachments, segments,
behavior timelines, the capture playback and discovery defaults. Entries are
paired by name (a segment by its tag). Each difference is one line:
- "-" is only in the first file
- "+" is only in the second file
- "~" changed; a password or community is named without its value
```

Examples:

```bash
# Compare two configs
niac config diff prod.yaml staging.yaml

# Check for drift
niac config diff baseline.yaml current.yaml

# Compare before/after changes
niac config diff config.yaml config.new.yaml
```

### `niac config edit`

Open a configuration in $EDITOR and validate the result.

```text
niac config edit <config-file>
```

```text
Open a NIAC configuration file in $EDITOR (falling back to $VISUAL, then vi)
and validate it once the editor exits.

An edit that leaves the file unparseable or invalid is reported; the file is
left as the editor wrote it so the mistake can be corrected.
```

Examples:

```bash
# Edit and validate a scenario
niac config edit clinic.yaml

# Use a specific editor for one invocation
EDITOR=nano niac config edit clinic.yaml
```

### `niac config export`

Export configuration to YAML.

```text
niac config export <input-file> <output-file>
```

```text
Export a NIAC configuration file to normalized YAML format.

This command:
- Loads and validates the input configuration
- Normalizes all fields and structures
- Exports to clean YAML format
- Useful for converting legacy .cfg to YAML
```

Examples:

```bash
# Export to new file
niac config export config.yaml normalized.yaml

# Convert legacy .cfg to YAML
niac config export legacy.cfg new-config.yaml

# Validate and normalize
niac config export messy.yaml clean.yaml
```

### `niac config generate`

Interactive configuration generator.

```text
niac config generate [output-file]
```

```text
Interactive configuration generator for NIAC.

Prompts you for all configuration details and generates a complete YAML
configuration file. More detailed than 'niac init' scenario wizard.

The generator will ask you for:
  - Network name and subnet
  - Number of devices
  - Device details (type, name, IP, MAC)
  - Protocols to enable (LLDP, CDP, SNMP, DHCP, DNS, etc.)
  - Protocol-specific configuration
```

Examples:

```bash
# Generate configuration interactively
niac config generate

# Generate with specific output file
niac config generate my-network.yaml

# Validate and run
niac config generate network.yaml && niac validate network.yaml
```

### `niac config interface`

Manage device interface metadata.

```text
niac config interface
```

```text
Manage device interface metadata in a NIAC configuration.

Interface metadata controls simulated speed, duplex, administrative status,
operational status, descriptions, and VLAN hints used by runtime and topology
views.
```

Examples:

```bash
# Set speed and duplex in place
niac config interface set network.yaml switch-a Ethernet1/1 --speed 1000 --duplex full

# Write the updated config to a new file
niac config interface set network.yaml switch-a Ethernet1/1 --admin-status down --output updated.yaml
```

### `niac config interface set`

Set speed, duplex, and status for a device interface.

```text
niac config interface set <config-file> <device> <interface> [flags]
```

```text
Set speed, duplex, and status for a device interface in a NIAC config.

If the named interface does not exist on the device, it is created. By default
the input file is updated in place; pass --output to write to a separate file.
```

Flags:

```text
      --admin-status string   Admin status: up or down
      --duplex string         Interface duplex: full, half, or auto
      --oper-status string    Operational status: up, down, or testing
      --output string         Output config path; defaults to updating input in place
      --speed int             Interface speed in Mbps
```

Examples:

```bash
niac config interface set network.yaml switch-a Ethernet1/1 --speed 1000 --duplex full
niac config interface set network.yaml switch-a Ethernet1/1 --admin-status down --oper-status down
```

### `niac config merge`

Merge two configurations.

```text
niac config merge <base-file> <overlay-file> <output-file>
```

```text
Merge two NIAC configuration files.

Every device, network, attachment, segment, behavior timeline, capture
playback and discovery default of both files is kept. The overlay file takes
precedence:
- An entry with the same name (a segment: the same tag) is replaced, and listed
- New entries are added after the base's, in the overlay's order
- Base entries not in the overlay are kept

Files that do not combine, such as two devices with one address, are refused
with the reason and nothing is written.
```

Examples:

```bash
# Merge overlay into base
niac config merge base.yaml overlay.yaml merged.yaml

# Apply environment-specific overrides
niac config merge common.yaml prod-overrides.yaml prod-config.yaml

# Combine device configs
niac config merge routers.yaml switches.yaml network.yaml
```

### `niac content`

Install and inspect the on-disk content library.

```text
niac content
```

```text
Manage the content library that the daemon serves to the UI.

The library lives at ~/.niac/library by default. The installed service keeps its
own in its data directory: /var/lib/niac/.niac/library on Linux,
/usr/local/niac/.niac/library on macOS, %ProgramData%\NiAC\library on Windows.
With sudo the commands work on that one, as the service's account. The library
contains three sibling directories:

  networks/   YAML network configs
  walks/      SNMP walk files
  pcaps/      packet captures

Content ships as local bundles (embedded essentials, the niac-content
deb/rpm package, or a bundle uploaded through the UI) — there is no
network fetch. Use 'niac content install --bundle path.tar.gz' to
install one.
```

Examples:

```bash
# Show what's in the library right now
niac content list

# Install a local bundle
niac content install --bundle /tmp/niac-content.tar.gz
```

### `niac content install`

Install a content bundle into the library.

```text
niac content install [flags]
```

```text
Install a versioned content bundle (gzip-tar) into the local library
from a local file — no network access is made.

The bundle's top-level directories must be one of: networks, walks,
pcaps. Anything else is rejected. Each entry is re-rooted under
<library>/<kind>/ before any file is touched, so a malicious bundle
cannot escape the library.

A running daemon owns its library, so the bundle is handed to it over
its API and installed there; --root cannot be honoured in that case.
With no daemon running, the install happens here, holding the same
single-instance lock a daemon takes, so one cannot start into a
half-installed library.
```

Flags:

```text
      --bundle string          Local bundle file to install (required)
      --dry-run[=true|false]   Print what would be installed without writing files
      --force[=true|false]     Overwrite your own files and any bundle file you have edited (default: preserve them)
      --root string            Library root when no daemon is running (default: the installed service's for an administrator, else your own)
```

Examples:

```bash
# Install from a local bundle
niac content install --bundle ./niac-content-v0.66.41.tar.gz

# Install into a custom root
niac content install --bundle ./niac-content.tar.gz --root /var/lib/niac/.niac/library

# Preview what would be installed
niac content install --bundle ./niac-content.tar.gz --dry-run
```

### `niac content list`

List what's installed in the library.

```text
niac content list [flags]
```

```text
Print every kind (networks / walks / pcaps) currently in the library
along with the file count and on-disk size for each, plus a TOTAL row.
```

Flags:

```text
      --root string   Library root (default: the installed service's for an administrator, else your own)
```

Examples:

```bash
# List the default library
niac content list

# Inspect a non-default library
niac content list --root /var/lib/niac/.niac/library
```

### `niac daemon`

Run NIAC in daemon mode with web UI control.

```text
niac daemon [flags]
```

```text
Start NIAC as a daemon process that serves the web UI and allows
starting/stopping simulations dynamically without restarting the daemon.

The daemon runs the API server and web UI independently from the simulation
engine, allowing you to:
  - Start/stop simulations from the web UI
  - Change network interfaces without restarting
  - Switch between different configuration files
  - Stop one scenario and start another without restarting the daemon
  - Run several scenarios at once, one per physical VLAN, on a trunk attachment

The daemon serves HTTPS on 127.0.0.1:8445 by default. Every request needs
authentication, on any address. The web UI signs in with the administrator
account; a new daemon has none and writes a one-time setup code to
<data dir>/auth-setup/setup-code for the setup page (or run 'niac setup').
Automation uses API tokens (NIAC_API_TOKEN, --api-token or --token-file).
Local CLI commands read the credential the daemon publishes in
<data dir>/cli/token, so they need the daemon's account or root. The daemon
publishes it once the administrator exists, replaces it every 12 hours and
after recovery, and a restart ends it.

Physical attachments a simulation may bind come from --attachment-policy flags
and from the root-owned policy file 'niac attachment-policy' manages; the
daemon merges both at start and refuses to start if they contradict. Every
scenario, flat or routed, starts only on an approved interface, loopback
included, and a --once run is no exception. An administrator can also
approve an interface when starting on it (the Simulation page, or 'niac
simulation start --approve-interface'); a daemon running as root records that
in the policy file and applies it at once. A policy file that anyone but root
could have written is ignored with an error in the log.
```

Flags:

```text
      --access-vlan int                 With --once, the VLAN for access or trunk mode
      --api-token string                API bearer token for automation (preferred: NIAC_API_TOKEN).
      --attachment string               With --once, the logical attachment to bind (default: the scenario's only one)
      --attachment-mode string          With --once, the physical binding mode: direct, access or trunk (default "direct")
      --attachment-policy stringArray   Operator-approved physical attachment (repeatable): INTERFACE=direct, INTERFACE=access:VLAN, or INTERFACE=trunk:VLAN,.... Merged with the policy file (see 'niac attachment-policy').
      --cert-dir string                 Directory holding the self-signed cert and key (default: NIAC_CERT_DIR, else the installed service's certs directory, else certs/ in the working directory)
  -d, --debug int                       Simulation log verbosity: 0 quiet, 1 normal, 2 verbose, 3 trace (default 1)
      --duration duration               With --once, how long to run before stopping (0 runs until interrupted)
      --listen string                   Address to listen on for the HTTPS API and web UI (default: 127.0.0.1:8445)
      --once[=true|false]               Run one session in the foreground and exit with a JSON summary
      --public-origin string            HTTPS origin operators browse to, such as https://niac.example.com:8445; passkeys work only there (default: NIAC_PUBLIC_ORIGIN, else https://localhost on the bound port)
      --session-id string               With --once, the session identifier to run under (default "once")
      --storage string                  Path to run history database (use 'disabled' to disable) (default "~/.niac/niac.db")
      --storage-keep int                Run history records to keep, pruned oldest first on start (0 keeps every run) (default 500)
      --tls-cert string                 Operator certificate chain (PEM) to serve instead of the self-signed one; needs --tls-key (default: NIAC_TLS_CERT)
      --tls-key string                  Private key (PEM) for --tls-cert (default: NIAC_TLS_KEY)
      --token-file string               Path to a 0600 JSON file with scoped tokens (overrides --api-token / NIAC_API_TOKEN). Manage it with 'niac token'; a change takes effect within seconds.
      --webhook-allowed-host strings    Hostname allowed as alert webhook destination (repeatable; if any are set, all webhook URLs must match exactly). When unset, the existing private-IP/blocked-hostname filter is used.
```

Examples:

```bash
# Default: HTTPS on 127.0.0.1:8445; open it and complete setup
niac daemon

# Listen on all interfaces
niac daemon --listen 0.0.0.0

# Add an API token for scripts
export NIAC_API_TOKEN=$(openssl rand -base64 32)
niac daemon

# Use a token file with scoped tokens (see 'niac token')
niac daemon --token-file /etc/niac/tokens.json

# Permit routed labs on an operator-managed access port
niac daemon --attachment-policy eth0=access:200

# Permit concurrent scenario VLANs on an operator-managed trunk
niac daemon --attachment-policy eth0=trunk:200,201,202,203,204,205,299

# Permit a directly connected untagged tester
niac daemon --attachment-policy eth1=direct

# Approve an interface permanently instead (root-owned policy file, read at start)
sudo niac attachment-policy add eth1=direct

# Disable run-history persistence
niac daemon --storage disabled
```

### `niac dump`

Dump captured packets from a running NIAC simulation.

```text
niac dump [flags]
```

```text
Dump packets from a running NIAC simulation, read from the daemon's live stream.

This command connects to a running NIAC simulation and retrieves
hex dumps of recently captured packets. The output format is similar
to the standard hexdump or xxd utilities.

Packets can be filtered by device name or interface name. Use the
--count flag to limit the number of packets returned.

Exit codes:
  0 - Success
  1 - Connection failed (no daemon answered)
  2 - Error occurred (request failed, parse error, etc.)
```

Flags:

```text
      --api string          Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string       Daemon certificate to trust (default: the local daemon's own, when visible)
      --count int           Maximum number of packets to display (0 = all)
      --device string       Filter by device name
      --filter string       BPF expression applied to the exported frames (--pcap only)
      --interface string    Filter by interface name
      --json[=true|false]   Output packets as JSON
      --pcap string         Write the session's retained frames to this pcapng file instead of hex-dumping the live stream
      --session string      Session to export with --pcap (default: the only running session)
```

Examples:

```bash
# Dump all captured packets
niac dump

# Dump packets for a specific device
niac dump --device router-1

# Dump packets for a specific interface
niac dump --interface eth0

# Limit output to 10 packets
niac dump --count 10

# Output as JSON
niac dump --json

# Combine filters
niac dump --device router-1 --interface eth0 --count 5

# Read from a daemon on another address
niac dump --api https://10.0.0.5:8445

# Save the session's retained frames as pcapng for Wireshark
niac dump --session hospital --pcap /tmp/hospital.pcapng

# Only the ARP frames, newest 200
niac dump --session hospital --pcap arp.pcapng --filter arp --count 200
```

### `niac init`

Interactive scenario wizard for quick configuration setup.

```text
niac init [output-file]
```

```text
Interactive wizard that writes the basic-network scenario (one router,
one switch) to a configuration file you can edit and run.

Larger, vertical networks are scenario packs: list them with
'niac scenario list' and write one with 'niac scenario generate <pack-id>'.
```

Examples:

```bash
# Start interactive wizard
niac init

# Start wizard with specific output file
niac init my-network.yaml

# Quick workflow
niac init && niac validate config.yaml
```

### `niac install-ca`

Trust NIAC's certificate in the OS trust store.

```text
niac install-ca [flags]
```

```text
Install the certificate that vouches for NIAC into the operating
system's trust store so browsers stop showing the "not secure" warning when
visiting the NIAC UI over HTTPS.

For a browser, the web UI is simpler: Settings > Daemon > Trust this
certificate (or the link under the sign-in form) downloads the certificate for
the computer you browse from, with no sudo, and works for a remote browser.
install-ca is for this host's own system store, which curl, Prometheus and
other command-line clients on it read.

On first launch NIAC generates two certificates (both in certs/server.crt in
the service's directory): the one it serves, and the authority that signed it.
install-ca trusts the authority. Its name constraints limit it to NIAC's own
host names and the loopback addresses, and its private key was discarded once
it had signed, so trusting it cannot vouch for any other site; install-ca
refuses a CA certificate without those constraints.

To replace both, run install-ca --new-certificate, restart the service, and run
install-ca again, which also ends this host's trust in the old authority. The
service keeps its private key. Every other computer goes on trusting the old
authority until you remove it there, and has to trust the new one.

Without --cert, install-ca uses the certificate the local service uses, found
the same way the daemon finds it: NIAC_CERT_DIR, else the installed service's
directory (/var/lib/niac/certs on Linux, /usr/local/niac/certs on macOS,
%ProgramData%\NiAC\certs on Windows). It accepts it only from a directory that
root, this user or the packaged service account owns and nobody else can
write. It never looks in the current directory; name any other certificate
with --cert. If nothing is found, start the NIAC service once so it generates
its certificate.

It prints what it trusted: the path, subject, SANs, SHA-256 fingerprint and
the trust store. An older NIAC root still trusted is removed first, and
--uninstall removes every NIAC root the trust store holds, even after the
service has replaced its certificate. --wait gives the service that long to
write its certificate first, for an installer that starts the service and
trusts its certificate in one step.

Supported platforms:
  macOS    System Keychain (requires sudo)
  Linux    System CA bundle via update-ca-certificates / update-ca-trust
  Windows  LocalMachine\Root (requires elevated shell)

Verification:
  niac install-ca --print-fingerprint
  curl -sk https://localhost:8445/__version | jq -r .tlsFingerprint
The two values must match.
```

Flags:

```text
      --cert string         the PEM certificate to use (default: the one the product's service generated)
      --new-certificate     delete the certificate the service generated, so it makes a new one when it restarts, and stop trusting it on this computer; every computer then has to trust the new one
      --print-fingerprint   print the certificate's SHA-256 fingerprint and change nothing
      --uninstall           remove the certificate from the trust store
      --wait duration       how long to wait for the service to write its certificate before trusting it (default 0s)
```

Examples:

```bash
# Trust NIAC's certificate on this host
sudo niac install-ca

# Print the cert's SHA-256 fingerprint (no trust-store change)
niac install-ca --print-fingerprint

# Remove the trust again
sudo niac install-ca --uninstall

# Start the service and trust its certificate once it is written
sudo systemctl start niac && sudo niac install-ca --wait 30s

# Install a non-default certificate file
sudo niac install-ca --cert /var/lib/niac/certs/server.crt
```

### `niac list`

List interfaces and demo content.

```text
niac list
```

```text
List what this host can simulate with: network interfaces, runnable
scenarios, SNMP walks, and packet captures.

Scenario output includes built-in scenarios and installed library networks.
Walk and capture output reads the on-disk content library.
```

Flags:

```text
      --root string   Library root (default: the installed service's for an administrator, else your own)
```

Examples:

```bash
# List usable network interfaces
niac list interfaces

# List runnable scenarios
niac list scenarios

# List SNMP walks, optionally scoped by vendor/path prefix
niac list walks
niac list walks cisco

# List packet captures
niac list captures
```

### `niac list captures`

List packet captures.

```text
niac list captures
```

```text
List packet captures from the content library. Captures are the
PCAP/PCAPNG/CAP files used by replay, packet inspection, and offline analysis
workflows.
```

Examples:

```bash
# List installed captures
niac list captures
```

### `niac list interfaces`

List available network interfaces.

```text
niac list interfaces
```

```text
List every network interface libpcap sees on this host. Any of them can
carry a simulation: one no attachment policy approves yet is approved by an
administrator when a scenario first starts on it.
```

Examples:

```bash
niac list interfaces
```

### `niac list scenarios`

List runnable scenarios.

```text
niac list scenarios
```

```text
List runnable scenario sources. Built-in scenarios and scenario packs
are always available (generate a pack with "niac scenario generate"). Installed
library networks are shown when the content library can be opened.

Each library network's status is what "niac validate" reports for it; an
invalid one carries its first error. Networks are never rewritten.
```

Examples:

```bash
# List built-in and installed scenarios
niac list scenarios

# Inspect a non-default library
niac list scenarios --root /var/lib/niac/.niac/library
```

### `niac list walks`

List SNMP walk files.

```text
niac list walks [vendor-or-prefix]
```

```text
List SNMP walk files from the content library. If a prefix is
provided, only matching walk paths are shown. This mirrors the Java demo
wrapper's vendor browsing flow while preserving Go's library layout.
```

Examples:

```bash
# List all SNMP walks
niac list walks

# List Cisco walks
niac list walks cisco
```

### `niac logs`

View and stream simulation logs.

```text
niac logs
```

```text
View and stream logs from a running NIAC simulation.

The logs command provides access to simulation logs including device activity,
protocol messages, and error injections. Logs can be filtered by level and
text pattern, and can be streamed in real-time with the tail subcommand.
```

Examples:

```bash
# Show the log lines of the next two seconds
niac logs tail

# Stream logs in real-time
niac logs tail --follow

# Filter by log level
niac logs tail --level warn

# Filter by text pattern
niac logs tail --filter "device"

# Output as JSON
niac logs tail --json
```

### `niac logs tail`

Stream logs from a running simulation.

```text
niac logs tail [flags]
```

```text
Stream logs from a running NIAC simulation in real-time.

The tail command reads the daemon's live log stream over its HTTPS API and
displays log messages. The daemon keeps no earlier ones. Without --follow the
command ends after two seconds, or when it has shown --count messages.

Log levels (from most to least verbose):
  - debug: All messages including detailed debugging information
  - info:  Informational messages about normal operation
  - warn:  Warning messages about potential issues
  - error: Error messages about failures

The --filter option performs case-insensitive substring matching on log messages.
```

Flags:

```text
      --api string            Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string         Daemon certificate to trust (default: the local daemon's own, when visible)
  -n, --count int             Without --follow, end after this many messages (default 100)
      --filter string         Filter logs by text pattern (case-insensitive)
  -f, --follow[=true|false]   Continuously stream new logs (like tail -f)
      --json[=true|false]     Output logs as JSON (one object per line)
  -l, --level string          Minimum log level: debug, info, warn, error (default "info")
```

Examples:

```bash
# Show the log lines of the next two seconds
niac logs tail

# Stream logs continuously
niac logs tail --follow

# Show only warnings and errors
niac logs tail --level warn

# Filter for specific device
niac logs tail --filter "router-1"

# Combine options
niac logs tail --follow --level info --filter "LLDP"

# JSON output for scripting
niac logs tail --json | jq '.message'

# Read from a daemon on another address
niac logs tail --api https://10.0.0.5:8445
```

### `niac man`

Generate man pages.

```text
niac man [flags]
```

```text
Generate Unix man pages for NIAC commands.
```

Flags:

```text
  -o, --output string   output directory (relative paths resolve against the current working directory) (default "docs/man")
```

Examples:

```bash
# Generate man pages to ./docs/man/ (default)
niac man

# Generate to a specific directory
niac man --output /tmp/niac-man

# Install man pages (requires sudo)
sudo cp docs/man/* /usr/local/share/man/man1/
sudo mandb
```

### `niac mibzip`

Convert SNMP walk files to and from MibZip format.

```text
niac mibzip
```

```text
Convert SNMP walk files to and from NIAC MibZip format.

MibZip is the compact binary SNMP walk format used by the legacy Java
implementation. Use this command to preserve legacy walk workflows while
keeping walk conversion available in the modern Go toolchain.
```

Examples:

```bash
# Compress a text snmpwalk file
niac mibzip compress cisco.walk cisco.mz

# Expand a MibZip file back to text
niac mibzip expand cisco.mz cisco-expanded.walk

# Inspect whether a file is MibZip
niac mibzip inspect cisco.mz
```

### `niac mibzip compress`

Compress a text SNMP walk file.

```text
niac mibzip compress <walk-file> <mibzip-file>
```

```text
Compress a text SNMP walk file into NIAC MibZip binary format.

The input file is parsed as a standard snmpwalk-style text file. The output
file is created with owner-only permissions.
```

Examples:

```bash
niac mibzip compress walks/cisco-c9300.walk walks/cisco-c9300.mz
```

### `niac mibzip expand`

Expand a MibZip file to text.

```text
niac mibzip expand <mibzip-file> <walk-file>
```

```text
Expand a NIAC MibZip binary file back into a text SNMP walk file.

The expanded file is useful for validating compressed walks, reviewing legacy
assets, or converting MibZip content back into the shared walk catalog.
```

Examples:

```bash
niac mibzip expand walks/cisco-c9300.mz walks/cisco-c9300-expanded.walk
```

### `niac mibzip inspect`

Inspect a file for MibZip format.

```text
niac mibzip inspect <file>
```

```text
Inspect a file and report whether it uses NIAC MibZip format.

For MibZip files, the command also reports the number of expanded walk entries
so operators can quickly verify the compressed asset is readable.
```

Examples:

```bash
niac mibzip inspect walks/cisco-c9300.mz
```

### `niac monitor`

Stream real-time statistics from a running NIAC simulation.

```text
niac monitor [flags]
```

```text
Monitor a running NIAC simulation in real-time.

This command reads statistics from a running NIAC daemon over its HTTPS API
and displays them continuously, similar to 'top' or 'watch'.

The monitor supports multiple output formats:
  - table: Human-readable table with auto-refresh (default)
  - json:  JSON Lines format (one JSON object per interval)
  - csv:   CSV format with header (suitable for piping)

The table format clears the screen and redraws on each update, while
JSON and CSV formats append new lines for pipe-friendly output.
```

Flags:

```text
      --api string        Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string     Daemon certificate to trust (default: the local daemon's own, when visible)
      --format string     Output format: table, json, or csv (default "table")
      --interval string   Update interval (e.g., 1s, 500ms, 2s) (default "1s")
      --session string    Scenario session to watch (default: whichever the daemon has selected)
```

Examples:

```bash
# Monitor with default settings (table format, 1s interval)
niac monitor

# Monitor with JSON output for piping to jq
niac monitor --format json | jq '.packets_rx'

# Monitor with 2-second interval
niac monitor --interval 2s

# Monitor with CSV output, redirect to file
niac monitor --format csv > stats.csv

# Read from a daemon on another address
niac monitor --api https://10.0.0.5:8445

# Monitor with fast 500ms updates
niac monitor --interval 500ms
```

### `niac neighbors`

Display neighbor discovery table from LLDP/CDP protocols.

```text
niac neighbors
```

```text
Display the neighbor discovery table from a running NIAC simulation.

This command shows network neighbors discovered via LLDP (Link Layer Discovery
Protocol) and CDP (Cisco Discovery Protocol) from simulated devices.

The table displays:
  - Device:    Local device name
  - Interface: Local interface where neighbor was discovered
  - Neighbor:  Remote device name/chassis ID
  - Protocol:  Discovery protocol (LLDP, CDP, EDP, FDP)
  - LastSeen:  When the neighbor was last seen

Without arguments, shows the current neighbor table snapshot.
Use the 'watch' subcommand for continuous live updates.
```

Flags:

```text
      --api string          Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string       Daemon certificate to trust (default: the local daemon's own, when visible)
      --device string       Filter by device name
      --json[=true|false]   Output in JSON format
      --protocol string     Filter by protocol: lldp, cdp, or all (default "all")
```

Examples:

```bash
# Show current neighbors table
niac neighbors

# Show neighbors in JSON format
niac neighbors --json

# Filter by device
niac neighbors --device router-1

# Filter by protocol
niac neighbors --protocol lldp

# Watch for live updates
niac neighbors watch

# Watch with filters
niac neighbors watch --device switch-1 --protocol cdp

# Read from a daemon on another address
niac neighbors --api https://10.0.0.5:8445
```

### `niac neighbors watch`

Watch neighbor table for live updates.

```text
niac neighbors watch
```

```text
Watch the neighbor discovery table in real-time.

This subcommand continuously monitors the neighbor table and displays
updates as neighbors are discovered or expire. Similar to 'watch' command,
the display refreshes periodically to show current state.

Press Ctrl+C to stop watching.
```

Examples:

```bash
# Watch all neighbors
niac neighbors watch

# Watch with JSON output
niac neighbors watch --json

# Watch specific device
niac neighbors watch --device router-1

# Watch only LLDP neighbors
niac neighbors watch --protocol lldp
```

### `niac open`

Open the running NIAC in the default browser.

```text
niac open
```

```text
Find the NIAC running on this computer and open its page in the default
browser, on whichever port it bound (8445, or the next free port up to 8454).
Before the administrator account exists the page is first-run setup.

NIAC's entry in the app menu, Start Menu or Applications folder runs this.

From a terminal it reports what it found. From a menu, where printed output
goes unseen, it always opens the browser: at the running NIAC, or at NIAC's
default address, where the browser shows that the page cannot be reached or
that its certificate is not trusted.

Exit codes:
  0 - Opened, or printed the address when there is no browser to open it in
  1 - NIAC is not running, or the browser did not start
  2 - Could not tell: a service answered with a certificate this computer does
      not trust
```

Examples:

```bash
# Open the web UI
niac open
```

### `niac restore`

Restore a content library from a backup.

```text
niac restore <archive.tar.gz> [flags]
```

```text
Restore a content library from an archive written by 'niac backup'.

Every entry is checked and staged beside the file it replaces before anything
live changes, and a failed swap puts every original back, so a truncated or
refused archive leaves the existing library's files as they were. An archive
holding a link, a path outside the library, or more than a backup can carry
is refused, and so is a restore over a link in the library. So is a backup that
a later version of NIAC made, and one without a backup.json.

Restoring replaces the library's drafts, networks, pcaps, profiles and walks
directories as a whole, and nothing else beside them. A library that has files
in them is refused unless --force is given. With --force, directories of these
names are replaced in whatever directory --library names, a library or not.

Stop the daemon first: a restore under a running daemon replaces content it
holds open. Settings > Daemon > Restore library in the web UI needs no stop,
only that no simulation is running.
```

Flags:

```text
      --force[=true|false]   Replace an existing non-empty library
      --library string       Content library directory (default: the installed service's for an administrator, else your own)
```

Examples:

```bash
# Restore into an empty or missing library
niac restore niac-library.tar.gz

# Replace an existing library
niac restore niac-library.tar.gz --force

# Replace the installed service's library (Linux)
sudo systemctl stop niac
sudo niac restore niac-library.tar.gz --force
```

### `niac sanitize`

Sanitize SNMP walk files with NIAC branding.

```text
niac sanitize <input-walk> <output-walk> [flags]
```

```text
Sanitize SNMP walk files by replacing real network data with consistent
NiAC-Go branded data. IP addresses are mapped deterministically so the
same input IP always produces the same output IP.

What is KEPT (not sensitive):
  • MAC addresses
  • Hardware models and vendor strings, including vendor support URLs
  • Interface counts/types
  • VLAN IDs
  • Subnet masks

What is TRANSFORMED (deterministic):
  • IP addresses → 10.0.0.0/8, one subnet at a time so a device's
    addresses, neighbours and routes still agree with each other
  • IPv6 addresses → 2001:db8::/32, interface identifier preserved
  • Hostnames → niac-core-<type>-<number>, type read from the device's
    own sysDescr/sysServices, numbers allocated so none repeat
  • Serial numbers → a stand-in of the same shape
  • DNS domains the device names → niac-go.com / niac-go.local
  • Contact info → netadmin@niac-go.com
  • Location strings → NiAC-Go - DC-WEST
  • Community strings → public or niac-go-ro
```

Flags:

```text
      --batch[=true|false]    Batch process multiple files
      --check[=true|false]    Report walks that are not safe to ship instead of writing sanitized copies
      --community string      SNMP community string (default "public")
      --contact string        Contact email (default "netadmin@niac-go.com")
      --domain string         Domain for hostnames and DNS (default "niac-go.com")
      --input-dir string      Input directory for batch mode
      --location string       Default location suffix (default "DC-WEST")
      --mapping-file string   JSON file to load/save IP mappings
      --output-dir string     Output directory for batch mode
```

Examples:

```bash
# Sanitize a single walk file
niac sanitize device.walk device-sanitized.walk

# Batch mode - sanitize all walks in a directory
niac sanitize --batch --input-dir walks/ --output-dir sanitized/

# Use persistent mapping file
niac sanitize --mapping-file ip-map.json device.walk output.walk

# Check walks are safe to ship (exit 1 when any is not)
niac sanitize --check internal/library/starter/walks/*.walk
```

### `niac scenario`

Manage built-in scenarios.

```text
niac scenario
```

```text
List, show, and copy the built-in scenarios that ship with NIAC.
```

Examples:

```bash
# List all available scenarios
niac scenario list

# Show scenario contents
niac scenario show basic-network

# Create config from scenario
niac scenario use basic-network office.yaml

# Apply scenario directly (validate and display info)
niac scenario apply basic-network
```

### `niac scenario apply`

Validate and display scenario information.

```text
niac scenario apply <scenario-name>
```

```text
Validate a scenario and display its configuration details.
This command loads the scenario, validates it, and shows what devices
and protocols it contains without creating a file.
```

Examples:

```bash
# Validate basic network scenario
niac scenario apply basic-network
```

### `niac scenario generate`

Generate a scenario pack.

```text
niac scenario generate <pack-id> [flags]
```

```text
Generate the YAML for one scenario pack (see 'niac scenario list').

With no flags the YAML goes to stdout. -o writes it to a file. --save stores it
in the running daemon's library instead and prints the command that starts it;
the daemon must approve the host interface (niac attachment-policy) before that
start will pass preflight.
```

Flags:

```text
      --api string           Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string        Daemon certificate to trust (default: the local daemon's own, when visible)
      --force[=true|false]   With --save, replace a library network of the same name
  -o, --output string        Write the YAML to this file instead of stdout
      --save string          Save into the running daemon's library under this name
```

Examples:

```bash
# Write the hospital pack to a file
niac scenario generate hospital -o hospital.yaml

# Store it in the running daemon's library, then start it
niac scenario generate hospital --save hospital
niac simulation start -i en0 --config hospital.yaml --attachment-mode direct
```

### `niac scenario list`

List available scenarios and scenario packs.

```text
niac scenario list
```

```text
Print every bundled scenario name with a one-line description.
basic-network is the one small, hand-written starting point and the fastest
path to a runnable YAML config. Scenario packs (hospital, campus, retail,
manufacturing, warehouse, service-provider, enterprise-scale) are listed after
it; they are generated with 'niac scenario generate'.
```

Examples:

```bash
# List all scenarios with descriptions
niac scenario list
```

### `niac scenario show`

Show scenario contents.

```text
niac scenario show <scenario-name>
```

```text
Print the YAML body of a named scenario to stdout. Useful for
inspecting what a scenario will produce or piping it into another tool
without writing to disk.
```

Examples:

```bash
# Show basic network scenario
niac scenario show basic-network

# Pipe to file
niac scenario show basic-network > my-config.yaml
```

### `niac scenario use`

Copy scenario to a new file.

```text
niac scenario use <scenario-name> <output-file>
```

```text
Copy a named scenario's body into a new YAML file at the given
output path. The output file becomes the starting point you edit and run
with 'niac daemon --once'; the scenario itself is unchanged.
```

Examples:

```bash
# Create a basic config
niac scenario use basic-network office.yaml

# Quick workflow
niac scenario use basic-network config.yaml && niac validate config.yaml
```

### `niac setup`

Create the administrator account without the web setup page.

```text
niac setup [flags]
```

```text
Create the administrator account for the web UI from the command line.

A new daemon has no account and no default password. It writes a one-time
setup code to a file only its service account can read and asks for it on the
setup page. This command is the headless alternative: run it on the daemon's
host with sudo, or as the account the daemon runs as, while the daemon is
stopped.

Exactly one password source is required:
  --generate-password  generate a strong password and print it once
  --password-stdin     read the password from the first line of standard input

--updates takes the choice the setup page asks for: "on" (the default) lets
NIAC look for new releases and show them in Settings; "off" makes no update
request at all, for an air-gapped network. Change it later in Settings or
with "niac update --mode".

The password must pass the same policy as the setup page (at least 12
characters, not easily guessed). It is never checked against an online breach
list. Once an account exists this command refuses; reset a forgotten password
with the recovery file described in docs/DEPLOYMENT.md.
```

Flags:

```text
      --data-dir niac daemon             NIAC data directory (default: the installed service's, else the one niac daemon uses for this user)
      --generate-password[=true|false]   Generate a strong password and print it once
      --password-stdin[=true|false]      Read the password from the first line of standard input
      --updates string                   Look for new releases ("on") or make no update request ("off") (default "on")
      --username string                  Administrator username (default "admin")
```

Examples:

```bash
# Packaged Linux service (runs as niac; data in /var/lib/niac/.niac)
sudo systemctl stop niac
sudo niac setup --generate-password
sudo systemctl start niac

# macOS package (data in /usr/local/niac/.niac, runs as root)
sudo launchctl unload /Library/LaunchDaemons/com.niac.plist
sudo niac setup --generate-password
sudo launchctl load -w /Library/LaunchDaemons/com.niac.plist

# From a secret store, with a chosen username, on an air-gapped network
printf '%s\n' "$NIAC_ADMIN_PASSWORD" | niac setup --username ops --password-stdin --updates off
```

### `niac setup link`

Print or open the first-run link for the installed service.

```text
niac setup link [--open] [--wait DURATION] [--host HOST] [--port PORT]
```

```text
Print the first-run link, https://localhost:8445/setup#code=<code>, for the
installed service, reading its one-time setup code so the operator never has
to. With --open it shows the page in the browser of the user at the console
instead and prints no code. --wait gives a service that has just started time
to write its code. Run it as the account that can read the code: root, or an
elevated prompt on Windows.

Exit status: 0 done, 2 bad command line, 3 the administrator account already
exists (nothing to open), 4 no current code (the service is not running or its
code expired), 5 nobody is signed in at the console.
```

Examples:

```bash
sudo niac setup link --wait 30s
niac setup link --open --wait 60s   # elevated prompt on Windows
```

### `niac setup reset`

Remove the installed service's setup-code directory.

```text
niac setup reset
```

```text
Remove the installed service's setup-code directory, so the service creates it
afresh, under its own account, when it next starts. The packages run it before
starting the service, which repairs a directory an earlier manual run left with
the wrong owner. The directory holds only the one-time setup code, which the
service replaces when it starts. On Windows it also restores the access of
archives in the data directory and of the certificate, which could be
open to another account that wrote them, as by hand.
```

Examples:

```bash
sudo niac setup reset
```

### `niac simulation`

Control scenarios through the running NIAC daemon.

```text
niac simulation
```

```text
Preflight, start, select, stop, and forget scenarios through the running NIAC daemon.
```

Flags:

```text
      --api string      Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string   Daemon certificate to trust (default: the local daemon's own, when visible)
```

Examples:

```bash
niac simulation start hospital -i eth0
niac simulation start -i eth0 --config clinic.yaml --session clinic
niac simulation stop clinic
niac simulation forget clinic
```

### `niac simulation forget`

Forget a simulation that did not restart.

```text
niac simulation forget <session> [flags]
```

```text
Forget a simulation the daemon could not restore after a restart, for example because its interface is unplugged, so it is no longer retried at every restart. Needs an admin-scoped token. A scenario that is running is stopped with 'simulation stop', not forgotten. One that is not saved anywhere is not forgotten without --save-as or --discard-unsaved.
```

Flags:

```text
      --discard-unsaved[=true|false]   Go on even if the scenario is not saved anywhere; it is lost
      --save-as string                 Save the scenario in the library under this name first
```

Examples:

```bash
niac simulation forget modern
```

### `niac simulation preflight`

Validate a scenario through the daemon.

```text
niac simulation preflight [scenario] [flags]
```

```text
Compile and validate a managed scenario without changing daemon state.
```

Flags:

```text
      --access-vlan uint16       The VLAN for access or trunk mode
      --attachment string        Attachment name from the scenario (default: its only one)
      --attachment-mode string   Physical binding mode: direct, access, or trunk (default: the interface's only approved policy)
      --config string            Managed scenario configuration path
  -i, --interface string         Physical network interface (default: the only one the daemon approves)
      --radio stringArray        Put an access point's radio on air: DEVICE/RADIO=HOST-INTERFACE, once per radio (Linux)
      --scenario string          Scenario, pack or library network name
      --session string           Scenario session ID (default: default)
```

Examples:

```bash
niac simulation preflight hospital -i eth0
niac simulation preflight -i eth0 --config clinic.yaml --session clinic
```

### `niac simulation select`

Select the scenario used by global status views.

```text
niac simulation select <session>
```

```text
Select which running scenario the daemon exposes through global status views.
```

Examples:

```bash
niac simulation select clinic
```

### `niac simulation start`

Start a scenario through the daemon.

```text
niac simulation start [scenario] [flags]
```

```text
Start a managed scenario through the daemon's simulation registry.

Name a scenario, a pack or a library network ("niac list scenarios" shows
them), or give a configuration file with --config. Without --session it runs as
the session "default". Without --interface it runs on the interface the daemon
approves, when that is only one. A scenario with several attachments needs
--attachment with the name of one.

An interface the daemon's attachment policy does not approve yet must be
approved by an administrator first. On a terminal you are asked once; a script
passes --approve-interface. Either way the approval is in the start's mode
(direct unless --attachment-mode names another), the daemon records it in its
policy file, and it holds across restarts. Only the administrator can approve
an interface: this command on the daemon's host (it uses the daemon's own
credential, which only its account or root can read), or the Simulation page
after re-entering the password. An API token cannot approve one.

On Linux, --radio puts a radio of a simulated access point on the air through
a Wi-Fi adapter of the daemon's host. Everyone in range sees the network and can
join it, since it has no password. The adapter must be free and needs the same
approval as an interface. It is given back as it was when the scenario stops.
```

Flags:

```text
      --access-vlan uint16               The VLAN for access or trunk mode
      --approve-interface[=true|false]   Approve the interface for simulated traffic if the daemon does not yet (run on the daemon's host; an API token cannot)
      --attachment string                Attachment name from the scenario (default: its only one)
      --attachment-mode string           Physical binding mode: direct, access, or trunk (default: the interface's only approved policy)
      --config string                    Managed scenario configuration path
  -i, --interface string                 Physical network interface (default: the only one the daemon approves)
      --radio stringArray                Put an access point's radio on air: DEVICE/RADIO=HOST-INTERFACE, once per radio (Linux)
      --scenario string                  Scenario, pack or library network name
      --session string                   Scenario session ID (default: default)
```

Examples:

```bash
niac simulation start hospital
niac simulation start hospital -i en10 --approve-interface
niac simulation start -i eth0 --config clinic.yaml --session clinic
niac simulation start -i eth0 --config clinic.yaml --attachment-mode access --access-vlan 200
niac simulation start -i eth0 --config clinic.yaml --radio clinic-ap-01/Dot11Radio0=wlan1
```

### `niac simulation stop`

Stop one running scenario.

```text
niac simulation stop <session> [flags]
```

```text
Stop one managed scenario by its session ID without restarting the daemon. A scenario that is not saved anywhere is not stopped without --save-as or --discard-unsaved.
```

Flags:

```text
      --discard-unsaved[=true|false]   Go on even if the scenario is not saved anywhere; it is lost
      --save-as string                 Save the scenario in the library under this name first
```

Examples:

```bash
niac simulation stop clinic
niac simulation stop clinic --save-as clinic-changed
```

### `niac status`

Query the status of a running NIAC simulation.

```text
niac status [flags]
```

```text
Query the status of a running NIAC simulation.

This command connects to a running NIAC simulation and retrieves
current status information including:
  - Simulation state (running/stopped)
  - Scenarios that can no longer do everything, and why
  - Network interface in use
  - Configuration file path
  - Device count
  - Uptime
  - Packet statistics (RX/TX)
  - Active error injections
  - Stored files the daemon could not use, and where they are

Exit codes:
  0 - A simulation is running
  1 - No simulation is running, or no daemon answers
  2 - The daemon could not be asked (certificate, credential or server error),
      so whether one is running is not known
```

Flags:

```text
      --api string          Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string       Daemon certificate to trust (default: the local daemon's own, when visible)
      --json[=true|false]   Output status as JSON
```

Examples:

```bash
# Check simulation status
niac status

# Output status as JSON
niac status --json

# Use in scripts
niac status > /dev/null 2>&1
case $? in
  0) echo "a simulation is running, or starting after a restart" ;;
  1) echo "nothing is running" ;;
  *) echo "could not tell" ;;
esac
```

### `niac support-bundle`

Collect redacted diagnostics for support.

```text
niac support-bundle <bundle.tar.gz> [flags]
```

```text
Collect a diagnostics bundle: build metadata, the host's interface
inventory, the library's scenarios and, when named, a tail of the daemon log.

Every credential is removed before anything is written. Scenario files are
stripped over their typed fields -- SNMP communities, SNMPv3 auth and privacy
passwords, FTP passwords -- and the log tail is scrubbed of those same values
plus anything else shaped like a token or a password. Certificates are listed
by name only; no key material is read.

Read the bundle before sending it. It is your content, redacted, not
anonymised: device names, addresses and topology are all still in it.

Settings > Daemon > Download support bundle in the web UI collects the same,
with the end of the daemon's own log.
```

Flags:

```text
      --config stringArray   Scenario file to include, repeatable (default: every scenario in the library)
      --library string       Content library directory (default: the installed service's for an administrator, else your own)
      --log string           Daemon log file to include, scrubbed (default: none)
```

Examples:

```bash
# Bundle the library's scenarios and the host inventory
niac support-bundle niac-support.tar.gz

# Include a log captured from the service (Linux)
journalctl -u niac --no-pager > /tmp/niac.log
niac support-bundle niac-support.tar.gz --log /tmp/niac.log

# Include the service's log file (Windows, elevated)
niac support-bundle niac-support.tar.gz --log C:\ProgramData\NiAC\logs\niac.log

# Bundle one scenario instead of the whole library
niac support-bundle niac-support.tar.gz --config office.yaml
```

### `niac token`

Manage API tokens for scripts.

```text
niac token
```

```text
Manage the API tokens scripts and other programs sign in to the daemon with.

The token file holds the name, scope and SHA-256 digest of each token, never the
token itself. 'niac token create' prints a new token once: keep it where the
script reads it, because NIAC cannot show it again.

Scopes: read-only sees every page without the credentials on it, read-write
also changes scenarios and runs them, admin also replaces the configuration and
the library.

The file is the one --token-file names, else NIAC_API_TOKEN_FILE, else the one
the daemon on this host uses if it is directly in its data directory. The daemon
applies a change within seconds, without a restart. It refuses a file other
accounts can read or write.
```

Flags:

```text
      --token-file string   Token file to use (default: the daemon's)
```

Examples:

```bash
# Make a token that can only read
sudo niac token create --name dashboard --scope read-only

# See which tokens there are
sudo niac token list

# Stop accepting one
sudo niac token revoke --name dashboard
```

### `niac token create`

Make a token, print it once and add it to the token file.

```text
niac token create [flags]
```

```text
Make a random token, add its digest to the token file and print the token.
It is printed this once: NIAC keeps only the digest.
```

Flags:

```text
      --name string    Name to know the token by: letters, digits, dots, dashes, underscores
      --scope string   What it may do: "read-only", "read-write" or "admin"
```

Examples:

```bash
sudo niac token create --name backup-script --scope read-write
```

### `niac token list`

List the tokens in the token file by name and scope.

```text
niac token list
```

```text
List the tokens in the token file by name and scope. The tokens
themselves are not in the file.
```

Examples:

```bash
sudo niac token list
```

### `niac token revoke`

Remove a token from the token file.

```text
niac token revoke [flags]
```

```text
Remove a token from the token file. The daemon stops accepting it within
seconds, without a restart.
```

Flags:

```text
      --name string   Name of the token to remove
```

Examples:

```bash
sudo niac token revoke --name backup-script
```

### `niac topology`

Network topology management commands.

```text
niac topology
```

```text
Network topology management commands for NIAC simulations.

These commands allow you to export and visualize the current network
topology from a running NIAC simulation.
```

Examples:

```bash
# Export topology in DOT format for Graphviz
niac topology export --format dot

# Export topology as JSON
niac topology export --format json

# Export topology to a file
niac topology export --format dot --output network.dot

# Generate a PNG using Graphviz
niac topology export --format dot | dot -Tpng -o network.png
```

### `niac topology export`

Export current network topology.

```text
niac topology export [flags]
```

```text
Export the current network topology from a running NIAC simulation.

Supported output formats:
  dot   - Graphviz DOT format for visualization (can be rendered with Graphviz tools)
  json  - JSON format for programmatic use
  yaml  - YAML format for programmatic use

The topology includes:
  - Devices (nodes): name, type (router, switch, ap, etc.)
  - Connections (links): interfaces, VLANs, link type, speed, status
  - Protocols: discovered neighbors via LLDP, CDP, etc.

Exit codes:
  0 - Success
  1 - Connection failed (simulation not running)
  2 - Error occurred (export failed, invalid format, etc.)
```

Flags:

```text
      --api string      Daemon API address (default: NIAC_API_URL, or the daemon on this host)
      --cacert string   Daemon certificate to trust (default: the local daemon's own, when visible)
  -f, --format string   Output format: dot, json, yaml (default "dot")
  -o, --output string   Output file path (default: stdout)
```

Examples:

```bash
# Export to stdout in DOT format (default)
niac topology export

# Export as JSON
niac topology export --format json

# Export as YAML
niac topology export --format yaml

# Save to file
niac topology export --format dot --output topology.dot

# Read from a daemon on another address
niac topology export --api https://10.0.0.5:8445 --format json

# Generate visualization with Graphviz
niac topology export --format dot | dot -Tpng -o network.png
niac topology export --format dot | dot -Tsvg -o network.svg

# Process with jq
niac topology export --format json | jq '.nodes[] | .name'
```

### `niac update`

Install the newest NIAC release in place, or set the update mode.

```text
niac update [flags]
```

```text
Install the newest NIAC release in place, or set the update mode. Run it
as root (Administrator on Windows).

NIAC makes no update request before first-run setup is complete; setup asks
whether updates are on (check) or off. Afterwards --mode sets one of:
  off         no update request at all: the air-gapped choice
  check       the daemon looks for a newer release every 6 hours and
              Settings > About shows it, with an Install button (the default)
  automatic   as check, and the daily update timer also installs a newer
              release unattended

Every release is verified offline against its signature, checksum and build
provenance before anything is touched; no flag skips a check. The running
version's release is verified too, so a failed update rolls back without the
network: the data directory is copied first and restored with the previous
version if the new one does not report itself healthy within 60 seconds. Only
a newer version is ever installed. An installed niac-content package is
updated to the same release; if that fails, NIAC is still updated, the
content stays as it was, and the outcome says why.

An update never stops a running simulation. Run by hand, it says so and
installs nothing. An Install request or an automatic install waits, and runs
as soon as the last simulation is stopped.

The previous version comes back when an update fails or was cut off, or when an
administrator presses Roll back in Settings > About. The
data directory is then as it was before the update, except for the log, the
administrator's sign-in, the API token file and, on Windows, the approved
interfaces: a password changed or a token removed since the update stays that
way. The next update deletes the copy the last one kept.

--scheduled is what the update triggers run (the niac-update timer and path
units on Linux, com.niac.update on macOS, the scheduled task on Windows). It
acts only when an administrator pressed Install or Roll back or the mode is
automatic, and otherwise exits before any network call.

A power failure can cut an update off. --settle is what the boot trigger runs
after the next start: it finishes the update or puts the previous version back,
installs nothing else and uses no network. "niac update" does the same first, by
hand. --settle exits 0 when the host ends up on one whole version, the previous
one included, and 1 when it could not be settled.

Sources:
  github                  this product's GitHub releases (default)
  https://mirror/niac     a mirror laid out as <base>/vX.Y.Z/<asset>, naming
                          its newest tag in <base>/latest
  /srv/niac-releases      an air-gapped directory with the same layout
```

Flags:

```text
      --mode string               Set the update mode: "off", "check" or "automatic"
      --scheduled[=true|false]    Run as the update triggers do: install only what is due, from the saved source
      --settle[=true|false]       Run as the boot trigger does: finish an update that was cut off, and nothing else
      --source string             Where releases come from: "github", an https:// mirror, or an absolute directory
      --unfinished[=true|false]   Only say whether an update or a rollback was cut off: exit 3 when one has to be finished, 4 when that cannot be told, 0 when none has
```

Examples:

```bash
# Look for new releases and show them in Settings
sudo niac update --mode check

# Also install them automatically, daily
sudo niac update --mode automatic

# Make no update request at all
sudo niac update --mode off

# Install the newest release now
sudo niac update

# Install from an air-gapped directory
sudo niac update --source /srv/niac-releases
```

### `niac validate`

Validate a NIAC configuration file.

```text
niac validate <config-file> [flags]
```

```text
Validate a NIAC configuration file for errors and warnings.

This command performs comprehensive validation including:
- Device name uniqueness
- MAC address format and duplicates
- IP address duplicates
- SNMP trap configurations (thresholds, receivers)
- DNS record formats
- Protocol-specific validation

Exit codes:
  0 - Configuration is valid
  1 - Configuration has errors
```

Flags:

```text
      --json[=true|false]      Output validation results as JSON
  -v, --verbose[=true|false]   Show detailed validation information
```

Examples:

```bash
# Validate a configuration file
niac validate config.yaml

# Verbose output with details
niac validate config.yaml --verbose

# JSON output for CI/CD pipeline
niac validate config.yaml --json > validation-results.json

# Use in a CI/CD script
if niac validate config.yaml; then
  echo "Config is valid, deploying..."
else
  echo "Config validation failed!"
  exit 1
fi
```

### `niac version`

Print the version, commit and build metadata.

```text
niac version [flags]
```

```text
Print the build metadata compiled into this binary.

The fields are the ones the daemon serves at /__version — version, commit,
buildTime, uiBuildHash and releaseTrain — so a deployment check can compare
the binary on disk against the daemon it started.
```

Flags:

```text
      --json[=true|false]   Print version metadata as JSON
```

Examples:

```bash
# Human-readable
niac version

# For scripts
niac version --json
```

<!-- END GENERATED COMMANDS -->

## Platform-specific commands

`niac service` registers only on Windows, so it is absent from the generated
reference above, which is produced on Linux and macOS. It manages the Windows
service: `niac service install`, `uninstall`, `start`, `stop` and `status`.
`install` registers only the binary under `%ProgramFiles%\NiAC`, where the
MSI puts it, and run again it updates the existing registration. `start`, `stop`
and `uninstall` wait until the service manager reports the change, and
`uninstall` leaves the data directory in place. Run them from an elevated
prompt.

## Commands that need root

Owner decision §29 says a normal operator flow needs no terminal and no
`sudo`. Every command in this reference that runs as root (an elevated prompt
on Windows) either has a web UI action that does the same job or a reason it
stays a command:

| Command | In the web UI | Why it stays a command |
| --- | --- | --- |
| `niac attachment-policy add` and `remove` | Settings > Interfaces lists, approves, changes and removes approvals behind the password step-up. The start wizard asks for an approval when a scenario needs one. | It serves scripted installs. It is also the fallback when the root approval helper is not running, for example a Linux install without systemd: the daemon then names this command in its answer. |
| `niac attachment-policy list` | Settings > Interfaces | On Linux, `/etc/niac` is readable only by root and the `niac` account. |
| `niac install-ca` and `--uninstall` | Settings > Daemon > Trust this certificate, or the link under the sign-in form, downloads the certificate for the computer you browse from. | It writes this host's own system trust store, which curl, Prometheus and other command-line clients on the host read. The daemon never installs trust itself. The macOS package and the Windows installer offer it as an optional install step, which runs with the installer's own privileges. |
| `niac setup --generate-password`, with the service stopped | The setup page creates the account. | It is the headless alternative. The page's one host step, reading the one-time setup code from a file only the service account can read, is the security boundary: it proves the operator controls the host. |
| The recovery trigger file (docs/DEPLOYMENT.md) | None, by design | It resets a lost administrator account, so it must need control of the host rather than a browser session. |
| `niac daemon --once` | The Simulation page starts and stops scenarios on the running service. | A one-shot foreground run for development and capture debugging, outside the service the UI talks to. It needs raw-socket access: root on macOS, or the capabilities the Linux package grants. |
| `cp docs/man/* …` and `mandb` (see `niac man`) | None | Developer convenience in a source checkout. No package installs man pages; `niac <command> --help` and this reference carry the same text. |
| `systemctl status` and `stop`, firewall rules the Linux package prints | Settings > Daemon > Restart NIAC restarts the service. | Stopping the service and opening a host firewall port are the host's own administration. NIAC does not change either. |

## Single-shot foreground runs

`niac daemon --once` runs one session in the foreground and exits with a JSON
summary. It is the only foreground runtime: the positional form
(`niac en0 config.yaml`) and `niac run` were removed because each built its own
protocol stack, bypassing the session registry, admission budgets and preflight
that `daemon` enforces.

```bash
niac daemon --once <interface> <config-file-or-scenario> [flags]
```

A config argument that is not a file resolves against the built-in scenarios
and then the installed content library, so a scenario name works in place of a
path.

The run opens a network interface. On macOS that takes `sudo`. The Linux packages
give `/usr/bin/niac` the capabilities for it, so there it also works as the
service's account:

```bash
sudo -u niac niac daemon --once eth0 lab.yaml --attachment-policy eth0=direct
```

That account has to be able to read `lab.yaml`, and it shares the data directory
with the service, so stop the service first (`sudo systemctl stop niac`) or use
`niac simulation start` instead. With plain `sudo`, the run stays root and uses
root's own data directory. If the data directory belongs to another account, the
run is refused (exit code 2) before it reads or writes anything there, and the
message names the command to use.

### Flags

- `--duration <d>` - How long to run before stopping (0 runs until interrupted)
- `--debug, -d <level>` - Log verbosity: 0 quiet, 1 normal, 2 verbose, 3 trace
- `--session-id <id>` - Session identifier to run under
- `--attachment <name>` - Logical attachment to bind; not needed when the scenario has only one
- `--attachment-mode <mode>` - Physical binding mode: direct, access or trunk
- `--access-vlan <id>` - VLAN for access or trunk mode

Exit codes: 0 the run completed, 1 the run failed, 2 the configuration was
refused -- which includes a daemon already running on this data directory,
since a one-shot run cannot share it. Use `niac simulation start` to run
against the daemon instead.

### Examples

```bash
# Basic simulation, stopped with Ctrl-C
sudo niac daemon --once en0 config.yaml --attachment-policy en0=direct

# Bounded run with trace logging
sudo niac daemon --once -d 3 --duration 60s en0 config.yaml

# A named scenario instead of a path
sudo niac daemon --once en0 basic-network --attachment-policy en0=direct

# Validate without running
niac validate config.yaml
```

## Examples

### Complete Workflows

#### 1. Quick Start with a Built-in Scenario

```bash
# Create a router config from a built-in scenario
niac scenario use router my-router.yaml

# Validate the configuration
niac validate my-router.yaml

# Run the simulation
sudo niac daemon --once en0 my-router.yaml --attachment-policy en0=direct
```

#### 2. CI/CD Pipeline Integration

```bash
#!/bin/bash
# validate-config.sh

# Validate all configs
for config in configs/*.yaml; do
  echo "Validating $config..."
  niac validate "$config" --json > "results/$(basename $config .yaml).json"

  if [ $? -ne 0 ]; then
    echo "❌ Validation failed: $config"
    exit 1
  fi
done

echo "✅ All configurations valid"
```

#### 3. Development Workflow

```bash
# 1. Create config from a built-in scenario
niac scenario use complete lab-network.yaml

# 2. Edit configuration
niac config edit lab-network.yaml

# 3. Validate before running
niac validate lab-network.yaml --verbose

# 4. Dry run to check interface
niac validate lab-network.yaml

# 5. Run simulation
sudo niac daemon --once en0 lab-network.yaml --attachment-policy en0=direct
```

#### 4. Debugging Network Issues

```bash
# Run with LLDP and CDP debugging
niac en0 config.yaml --debug-lldp --debug-cdp

# Full debug with log file
niac en0 config.yaml --debug 3 --log-file debug.log

# Verbose validation
niac validate config.yaml --verbose
```

#### 5. Performance Profiling

```bash
# Enable profiling on default port (6060)
niac en0 config.yaml --profile

# Enable profiling on custom port
niac en0 config.yaml --profile --profile-port 8080

# Collect CPU profile (30 seconds)
curl http://localhost:6060/debug/pprof/profile?seconds=30 > cpu.prof
go tool pprof cpu.prof

# Collect memory profile
curl http://localhost:6060/debug/pprof/heap > mem.prof
go tool pprof mem.prof

# Interactive CPU profiling
go tool pprof http://localhost:6060/debug/pprof/profile?seconds=30

# Interactive memory profiling
go tool pprof http://localhost:6060/debug/pprof/heap

# View goroutines
curl http://localhost:6060/debug/pprof/goroutine > goroutine.prof
go tool pprof goroutine.prof

# Available pprof endpoints:
# http://localhost:6060/debug/pprof/          - Index page
# http://localhost:6060/debug/pprof/profile   - CPU profile
# http://localhost:6060/debug/pprof/heap      - Memory heap profile
# http://localhost:6060/debug/pprof/goroutine - Goroutine stack traces
# http://localhost:6060/debug/pprof/block     - Block profile
# http://localhost:6060/debug/pprof/mutex     - Mutex profile
# http://localhost:6060/debug/pprof/allocs    - Allocation profile
```

**Security Note:** The profiling server binds to `127.0.0.1` (localhost only)
for security. Do not expose the profiling port on public networks or in
production environments.

## Environment Variables

NIAC-Go reads the following environment variables:

- `NO_COLOR` - Disable color output (set to any value)
- `NIAC_API_TOKEN` - Bearer token for the daemon's API; preferred over
  `--api-token`, which leaves the value in `ps`
- `NIAC_API_TOKEN_FILE` - Path to a 0600 JSON file of scoped tokens; overrides
  `NIAC_API_TOKEN`
- `NIAC_LISTEN_ADDR` - Default listen address for `niac daemon`
- `NIAC_STORAGE_PATH` - Default run-history database path
- `NIAC_CERT_DIR` - Directory holding the TLS certificate and key
- `NIAC_TLS_CERT` / `NIAC_TLS_KEY` - An operator certificate chain and its key
  (PEM) to serve instead of the self-signed pair; set both or neither
- `NIAC_TRUSTED_PROXIES` - Comma-separated CIDRs whose forwarded-for header is
  believed
- `NIAC_SSH_*` - Per-device SSH passwords, each named by a `devices[].ssh.password_env`

Debug level and interface are flags, not environment variables: `--debug` on
`niac daemon`, and `--interface` on `niac simulation start` and `niac dump`.

Example:

```bash
export NO_COLOR=1
export NIAC_API_TOKEN=$(openssl rand -base64 32)

niac daemon --listen 0.0.0.0:8445
```

## Simulated Device CLI

When a device enables `ssh`, connect to any of its simulated IPv4 addresses
with the configured username. The password is read from the environment
variable named by `password_env`, whose name starts with `NIAC_SSH_`; passwords are never stored in the scenario.
A device with no `username` and `password_env` refuses every login.

The IOS-like profile supports `enable`, `configure terminal`, `show ip interface
brief`, `show ip route`, running/startup configuration display and save,
interface `shutdown`/`no shutdown`, IPv4 address changes, static routes,
hostname and VLAN changes, checkpoints, rollback, reload, and configuration
event display. Type `?` or a command prefix followed by `?` for contextual help.

## Output Formats

### Standard Output

```text
✓ Success message
❌ Error message
⚠️  Warning message
ℹ️  Info message
```

### JSON Output (--json flag)

```json
{
  "file": "config.yaml",
  "valid": false,
  "errors": [
    {
      "file": "config.yaml",
      "line": 0,
      "column": 0,
      "field": "devices[0].mac_address",
      "message": "duplicate MAC address",
      "severity": "error"
    }
  ],
  "warnings": []
}
```

## See Also

- [Configuration schema](schemas/niac.schema.json)
- [Shared Demo Catalog](SHARED_DEMO_CATALOG.md)
- [Troubleshooting](TROUBLESHOOTING.md)
