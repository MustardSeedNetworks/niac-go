# Deployment Guide

NIAC is distributed as native binaries and packages, and as a Docker image
built from the same release archive. The image runs on the host network,
because packet capture and network simulation need direct host interface
access.

## Linux

Download the Linux archive for your architecture from the GitHub release,
extract it, and install the binary:

```bash
tar -xzf niac-linux-amd64.tar.gz
sudo install -m 0755 niac-linux-amd64/niac /usr/local/bin/niac
```

The released Linux binaries and packages link libpcap statically, so there is
no capture library to install. They are built for version 2.39 or later of the
C library: Ubuntu 24.04 LTS or later, Debian 13 or later, RHEL 10 and its
rebuilds (Rocky, AlmaLinux), and the Fedora releases that Fedora still
supports. Building from source still needs the development headers
(`libpcap-dev` / `libpcap-devel`).

For service operation, use the bundled `systemd/niac.service` as a starting
point and adjust paths, user, interface, and config locations for the host.
A daemon run as an unprivileged user records an administrator's interface
approvals through the root helper: install `systemd/niac-attachment-approve.socket`
and `systemd/niac-attachment-approve@.service` beside it, create the `niac`
group, keep `/etc/niac` owned `root:niac` mode `0750`, and run
`systemctl enable --now niac-attachment-approve.socket`
([ADR 0011](adr/0011-root-approval-helper.md)). The packages do all of this.

Installing a newer `.deb` or `.rpm` leaves the service as you set it: a running one runs
the new version, and one you stopped, disabled or masked stays so. The update units you
disabled stay disabled too. After you remove NIAC, the next install starts them all again.
An update that you start with `sudo niac update` or in Settings starts a stopped service,
and so does finishing one that was cut off. To keep the service down, use
`sudo systemctl mask niac`.

Installed into a system image, the service starts at the first boot. To keep it down there,
use `systemctl mask niac` in the image: the first boot may enable a disabled unit again.

The DEB and RPM packages do not open TCP 8445 by default. Set
`NIAC_OPEN_FIREWALL=1` during installation to add a UFW or firewalld rule. The
package records ownership only when it creates that rule; purge removes a
package-created rule but preserves any matching rule that existed beforehand.
Removing the RPM removes a package-created rule too.

`sudo apt remove niac` and `sudo dnf remove niac` keep the data in
`/var/lib/niac`, the settings in `/etc/niac` and the logs in `/var/log/niac`,
and a later install picks them up again. To delete them too:

```bash
# Debian / Ubuntu
sudo apt purge niac

# RHEL / Fedora: rpm has no purge, so after `sudo dnf remove niac`
sudo rm -rf /etc/niac /var/lib/niac /var/log/niac
sudo env LC_ALL=C find /var/lib -regextype posix-extended -mindepth 1 -maxdepth 1 -user 0 \
  -type d -regex '.*/\.niac-(rollback|updating|update-([A-Z2-7]{26}|replaced-data(\.new)?))' \
  -exec grep -q / /proc/self/mountinfo \; ! -exec grep -q ' {}[/ ]' /proc/self/mountinfo \; \
  -exec rm -rf --one-file-system --preserve-root=all {} +
sudo userdel niac
```

NIAC refuses to be removed while an update or a rollback is unfinished, because only
the installed version can finish it. It names the command that does, and says how to
remove NIAC anyway.

## macOS

Apple silicon: download `niac-<version>-darwin-arm64.pkg` from the GitHub
release and double-click it. The package is signed and notarized. It installs
`/usr/local/niac/niac` and the `com.niac` launchd service, and puts
`NiAC.app` in `/Applications`. It links `/usr/local/bin/niac` to the binary, so
`niac` works in a terminal; a file you put there yourself stays.

`NiAC.app`, the app-menu entry from the `.deb` and `.rpm`, and its
Windows Start Menu shortcut each run `niac open`, which opens the web UI in the
default browser on whichever port the daemon bound. Removing NIAC removes the
entry.

Installing a newer `.pkg` leaves the service as you set it: a running one runs the
new version, and one you stopped or disabled stays so. The update jobs you disabled
stay disabled too. After you remove NIAC, the next install starts them all again.

To remove NIAC from macOS, run `sudo /usr/local/niac/uninstall.sh`. It keeps your
data, certificates and settings in `/usr/local/niac`; add `--purge` to delete
them. An update that was cut off is finished first; if that fails, nothing is removed
and the script says what to do.

The `.tar.gz` is the alternative. Download the macOS archive for your architecture from the GitHub release:

```bash
tar -xzf niac-darwin-arm64.tar.gz
sudo install -m 0755 niac-darwin-arm64/niac /usr/local/bin/niac
```

Install libpcap through the operating system or Homebrew if your environment
requires a newer package:

```bash
brew install libpcap
```

The archive includes launchd helper files under `launchd/` for users who want
NIAC to run as a service.

### Approving an interface

Neither the package nor the archive approves a host interface. An
administrator approves one in the web UI, with no terminal: when starting a
scenario on it from the Simulation page, or in **Settings > Interfaces**, which
also changes an approval's mode and removes one. Each asks for the password
again and applies at once, with no restart. The approval goes to the
attachment-policy file, which survives upgrades.

From a shell, the same file is edited with:

```bash
sudo niac attachment-policy add en16=direct     # or en16=access:200, en16=trunk:200,201
sudo niac attachment-policy list
```

The running daemon picks up a change to `/usr/local/niac/attachment-policy.conf`
within a few seconds. A `--attachment-policy` argument in the plist's
`ProgramArguments` works too, but it is lost when the plist is replaced, is not
shown by `niac attachment-policy list`, and cannot be changed from Settings;
prefer the file. See "Approving an interface" in [ATTACHMENTS.md](ATTACHMENTS.md).

## Signing in

NIAC has no default password. Every request needs authentication, on any
listen address: the web UI signs in with the one administrator account, and
scripts use API tokens.

### First start

A new daemon has no account. It writes a one-time setup code to a file only
its service account (and root or Administrators) can read, logs the path, and
shows it on the setup page. Read the code on the host, open the web UI, and
enter it with a username and password. A code works once and for 15 minutes; a
new one is written when the setup page is next opened.

The data directory is the parent of the content library, so it depends on
the install:

| Install | Data directory |
| --- | --- |
| Linux package or Docker image (service user `niac`) | `/var/lib/niac/.niac`, or `/var/lib/niac` once `/var/lib/niac/library` exists |
| macOS package (launchd, `HOME=/usr/local/niac`) | `/usr/local/niac/.niac` |
| Windows service | `%ProgramData%\NiAC` (read it from an elevated shell) |
| `niac daemon` in a terminal | `~/.niac` |

Do not back up the data directory by copying it with hard links (`cp -al`): NIAC does
not start while such a copy exists, and names the file. Remove the copy, or make a
real one.

The Linux and macOS services keep to the package's directory and do not start with
another one (`HOME` or `NIAC_LIBRARY_ROOT` in the service's own settings): an
update copies and restores the package's directory, and would miss theirs. To keep
the data on another disk, mount the disk at `/var/lib/niac`, or bind a directory
there with `sudo mount --bind /your/directory /var/lib/niac` and this line in
`/etc/fstab`:

```text
/your/directory /var/lib/niac none bind,nofail,x-systemd.requires-mounts-for=/your/directory 0 0
```

The disk needs a line of its own in `/etc/fstab`.
The last option lets the bind wait for the disk: without the disk NIAC does not start,
instead of starting on an empty directory. `nofail`, here and in the disk's own line,
lets the rest of the system start without it. Once the disk is back, run
`sudo systemctl start niac`. A symbolic link in
place of the directory is not supported.

On macOS, changes to `/Library/LaunchDaemons/com.niac.plist` are
replaced by the next update.

The setup code is `<data directory>/auth-setup/setup-code`; the setup page and
the daemon log (`event=auth.setup.code_issued`) name the exact file. On a
Linux package install:

```bash
sudo cat /var/lib/niac/.niac/auth-setup/setup-code
```

On a host nobody will open a browser on, stop the service and create the
account with `niac setup` instead, as the account the daemon runs as:

```bash
sudo systemctl stop niac
sudo niac setup --generate-password   # prints the password once
sudo systemctl start niac
```

API tokens that were there before the account keep working. The setup page and
`niac setup` say how many there are and how to remove them.

`--data-dir` must be the daemon's data directory from the table above. On
Windows, run it from an elevated PowerShell with the service stopped; it writes
the credential store so that only SYSTEM and Administrators can reach it, which
is what the service trusts:

```powershell
niac service stop
niac setup --generate-password   # prints the password once
niac service start
```

`--password-stdin` reads the password from standard input for provisioning
scripts. Passwords need at least 12 characters and must not be easy to guess.
NIAC never sends them to an online breach service.

### Sessions and lockout

A sign-in sets HttpOnly, Secure, SameSite=Strict cookies. The browser refreshes
the 15-minute access cookie on its own; a session lasts at most 12 hours, and a
daemon restart ends every session. Five wrong passwords lock sign-in for 15
minutes, and the per-address rate limit applies on top.

### Forgotten password

With a passkey, press **Forgot password?** on the sign-in page (at the address
passkeys work on), use the passkey and choose a new password. The passkeys and
authenticator app stay, and every session ends.

Without one, recovery needs the host. Create the trigger file in the recovery directory,
then reload the sign-in page:

```bash
sudo -u niac touch /var/lib/niac/.niac/auth-recovery/recover   # Linux package
```

The page then offers "Forgot password?" and names the token file
(`auth-recovery/recovery-token`, valid for 15 minutes). Recovery sets the new
password, removes any second factors and ends every browser session.

Neither way stops the API tokens, because scripts use them. The page says at the
end how many still work. If one may be in the wrong hands, remove it on the host:

```bash
sudo niac token list                  # the names
sudo niac token revoke --name <name>
```

A token given as `NIAC_API_TOKEN` or `--api-token` is not in that list. Change it
there and restart the daemon.

### API tokens and the local CLI

API tokens (`NIAC_API_TOKEN`, `--api-token` or `--token-file`, with their
read-only, read-write and admin scopes) are for automation and work as before.
A configured token file that does not load (missing, malformed, or with
permissions anyone else could change) stops the daemon at start, on any listen
address, rather than running without the tokens.

The token file holds each token's name, scope and SHA-256 digest, not the token.
`niac token create` makes one and prints it once, `niac token list` shows the
names and scopes, and `niac token revoke --name <name>` removes one. The running
daemon applies a change within seconds. If the file is deleted, or no longer
loads, while the daemon runs, no API token works until it loads again; the log
and Settings say so. An entry NIAC cannot use does not stop it: its token does not
work, and the log and Settings name it. For files from before 0.160.0 see
[BREAKING_CHANGES.md](BREAKING_CHANGES.md#api-tokens-are-kept-as-digests).

`niac status`, `niac simulation` and the other commands that talk to a running
daemon use `NIAC_API_TOKEN` when it is set, and otherwise, for a daemon on
this host only, the credential the daemon writes to `<data dir>/cli/token`.
Reading that file needs the daemon's account or root, so on a packaged install
run them with `sudo` or `sudo -u niac`. The file also names the certificate the
daemon serves, and the commands send the credential only to a daemon serving
that certificate, so they work unchanged when the daemon serves an operator
certificate (`--tls-cert`/`--tls-key`, or `NIAC_TLS_CERT`/`NIAC_TLS_KEY`) that
names the host rather than the loopback address. A renewed certificate needs
no restart: the daemon serves the new pair within a few seconds of both files
changing on disk, or at once on `SIGHUP`, and republishes the credential to
name it. A pair that does not load is logged and the previous one keeps
serving. On Windows, replacing a file by rename can be refused while the daemon
is reading it, so a renewal there should retry. The credential is never sent to a daemon
on another host. It speaks for the administrator, so a daemon publishes it only
once the administrator is set up: before that, these commands are refused with
the next step (stop the service, run `niac setup --generate-password`, start
it). The daemon replaces the credential every 12 hours and after recovery, and
a restart ends it; a running command re-reads the file when it is refused.

A request that reaches the daemon on a loopback address is refused unless its
`Host` header is `localhost`, `127.0.0.1`, `[::1]` or that address, on the port
it reached, so a web page cannot drive the daemon through DNS rebinding.

### Upgrading from a release without sign-in

Earlier releases let any request on a loopback daemon act as admin without a
token, and honoured `NIAC_AUTH_DISABLED`. Both are gone. After upgrading, open
the web UI and complete setup (or run `niac setup`). Scripts that called the
API on loopback without a token must now send `NIAC_API_TOKEN` or the local
CLI credential. Existing API tokens and token files keep working unchanged.

## Files of Another Version

Every file NIAC stores its own data in has a number. NIAC checks it before it changes
anything, and a file that a later version wrote stays as it is.

| File | A later version wrote it | It is damaged, or has no number |
| --- | --- | --- |
| `niac.db` (run history) | NIAC does not start | Set aside; a new one begins |
| `state/active-simulation.json` (saved sessions) | NIAC does not start | Set aside; NIAC starts without it |
| The API token file | NIAC starts; no token in it works | The same |
| `alerts.json` | Alerts are off; saving new settings keeps the old file beside them | The same |
| `library/profiles/*.json` (captured device profiles) | Left out and named | The same |

When NIAC does not start, the log and `niac status` on that host name the file and
what to do: install the later version again, or move the file to another folder and go
on without it.

A run history that was set aside is named in the log, in `niac status` (`notices`
with `--json`) and on the Simulation page while the file is there. NIAC looks for it at
most once a minute. NIAC never changes a token file it cannot use. The log,
`niac status` (as administrator) and Settings name it. Move it away and make new tokens
with `niac token create`.

A file set aside is named `<file>.unread-<time>` and stays in the same folder. It can
hold passwords or tokens. It is not part of a support bundle, and NIAC never uses or
deletes it.

An update that is undone brings back the files in the data directory as they were, and
the API tokens. If NIAC cannot use the current token file, or it was deleted or moved
away, no older token is accepted again: the token file is then empty, and what was in it
is beside it as `<file>.unread-<time>`. The log says so.

A run history that `--storage` or `NIAC_STORAGE_PATH` puts elsewhere is
not brought back: the earlier version goes on with the new one. To get the old runs
back, stop NIAC and give `<file>.unread-<time>` its old name.

A backup has a number too, in its `backup.json`. A backup of a later version, or one
without that file, is refused before anything in the library changes.

## Daemon Simulation Recovery

Daemon mode records the active simulation launch intent in
`<data-root>/state/active-simulation.json`. A graceful service shutdown keeps
this record, and the next daemon start restores the simulation only after the
attachment policy, host interface, configuration, runtime requirements, and
routed preflight all pass.

Recovery also restores running/startup device configuration, active interface
and device faults, named checkpoints, and retained device event history from
the session's runtime record. Restored historical events are not retransmitted
as new traps or syslog messages. Protocol timers and authored behavior timelines
start again; this is not a suspended-process image.

An orderly daemon shutdown stops producers and flushes final device state.
While running, changed state is saved periodically (every two seconds when
the writer is scheduled). A process crash recovers the last completed save, so recent
changes can be lost; slow or failing storage can extend that window. A write
failure is logged rather than silently treated as successful persistence.

Each replacement uses a distinct generation of runtime and inline configuration
files. The launch record selects the committed generation, so an interrupted
replacement cannot combine a new launch with an old run's saved faults.

An explicit simulation Stop removes that session's recovery intent and runtime
record. A subsequent Start begins from the authored configuration with no
previous runtime faults. If recovery fails, NIAC keeps
the API available, leaves the failed session stopped, and reports a `recovery`
object from `GET /api/v1/simulation` that lists each session it could not
restore (`recovery.failed`: session, interface, reason). A failed session never
blocks starting another one. The saved record is kept and retried at every
restart, since the cause is often temporary (an unplugged USB adapter). To stop
retrying it, forget it: the Simulation page offers Forget beside each listed
session, and so does `niac simulation forget SESSION`
(`DELETE /api/v1/simulation/recovery?sessionId=SESSION`). Forgetting needs an
admin-scoped token, removes the session's record and runtime state, and applies
only to sessions listed in `recovery.failed`.

Neither a Stop nor a Forget deletes the only copy of a scenario without being told to: save it with
`--save-as NAME`, or give it up with `--discard-unsaved`. The Simulation page and the Dashboard offer
both. A shutdown, a restart and an update keep
every running scenario and ask nothing.

Writes use a synchronized temporary file followed by an atomic replacement.
An interrupted temporary write is ignored on the next start.
This covers daemon process failure, not host power loss or storage failure;
directory entries are not synchronized for a power-loss durability guarantee.

Recovery files use a validated private schema. Before upgrading from an older
pre-1.0 build that saved only launch intent, stop its simulations and start them
again after the upgrade. Launch-only records cannot recover runtime data that
was never saved and are rejected rather than reported as successful recovery.

## Restarting NIAC

An administrator restarts NIAC from the web UI: **Settings > Daemon > Restart
NIAC**, confirmed with the NIAC password (a step-up, ADR 0010). The daemon
shuts down gracefully, keeping the simulation recovery record above, then
starts again:

- **macOS and Linux:** it re-executes its own binary in place (roots
  `pkg/reexec`). The process ID does not change, so launchd and systemd see a
  service that kept running: no restart is counted (`NRestarts` stays 0) and
  nothing exits non-zero. After a package upgrade the new binary is the one
  that starts.
- **Windows:** a process cannot replace its own image, so the service runs the
  daemon again inside the running service. The service stays RUNNING; a newly
  installed binary starts at the next service restart, which the installer
  does.

Every session ends, including the one that asked: the browser shows that NIAC
is restarting, waits until `/__version` reports a new `startedAt`, then opens
sign-in. Saved simulations come back on their own. The API is
`POST /api/v1/service/restart` (admin scope, CSRF, step-up); an API token
cannot restart NIAC.

## Updating

NIAC can check for a newer release and install it in place. Nothing calls out
before first-run setup is complete, and setup asks whether updates are on:
**on** (the default) checks and shows new releases, **off** makes no update
request at all, so an air-gapped install never calls out. The decision record
is [ADR 0012](adr/0012-in-place-update.md); the mechanism is roots
`pkg/update`.

| Mode | What it does |
| --- | --- |
| Off | No update request at all. |
| Check and notify | Every 6 hours the daemon asks the release source for the newest release and shows it in **Settings > About > Updates**, with its release notes and an **Install** button. The default once setup is complete. |
| Install automatically | As Check and notify, and once a day, around 03:00, the host installs a newer release. |

**Choosing.** Setup asks on or off (the setup page, or `niac setup
--updates on|off` for a headless claim). Installing automatically is a separate
opt-in: the `.deb` asks once at install (debconf, default no; preseed
`niac/automatic-updates` for an unattended install), and the macOS `.pkg` has an
unselected **Automatic updates** choice under Customize. Setup's choice
replaces the installer's: **on** sets Check and notify, so on a new install
choose **Install automatically** in Settings after setup. An upgrade of an
install already set up keeps its saved mode. Afterwards an administrator picks
the mode in Settings, or on the host:

```bash
sudo niac update --mode check       # check, and show new releases
sudo niac update --mode automatic   # also install them daily
sudo niac update --mode off         # no update request at all
sudo niac update --mode check --source https://mirror.example/niac   # or a local directory
```

An `update.json` saved before the update mode existed cannot be read: Settings
then reports the update settings as unreadable, and `sudo niac update --mode
check` (or `off`, or `automatic`) on the host replaces it.

**Installing.** An administrator presses **Install** in the notice and
confirms with the password (a step-up, ADR 0010). The daemon writes
`update-request.json` in its data directory, and a root trigger takes it:
`niac-update.path` on Linux and the `com.niac.update` LaunchDaemon on macOS,
within seconds. On Windows the service starts the `NiAC Update` task itself.
`niac update --scheduled` installs only a release newer than the running one,
from the saved source, after verifying its signature and provenance; it then
checks that `/__version` reports the new version with a non-empty
`uiBuildHash`, and rolls back if not. The result shows as the last attempt in
Settings.

**When Settings says that updates cannot be installed from the page.** What starts
the updater is missing, switched off or failed, so nothing would take the request.
NIAC leaves none behind, and going back to the previous version is refused the same
way. If it is missing, install the newest package again. Otherwise the page shows
the command for this host; on Linux, for one that was switched off:

```bash
sudo systemctl enable --now niac-update.path
```

`sudo niac update` on the host works either way.

**After a failed update.** Automatic updates leave a release alone whose update
failed and was undone: for seven days, or, if it did not get done with its start,
until a newer release is out. **Install** still tries it at once.
`update-undone-log.json` in the data directory holds up to five of the last lines
that release logged (not on Windows). Backups and support bundles leave it out; do
not send it to anyone who may not install updates.

**After a power failure.** An update that lost power is finished, or undone, a few
minutes after the host starts again, whatever the update mode is. A trigger of its
own runs `niac update --settle`: `niac-update-boot.timer` on Linux, two minutes
after a boot and every five minutes from then on, and `com.niac.update-boot` on macOS,
at every start and every five minutes. It installs no other release and
uses no network. While another program is installing packages on Linux it waits for that,
so a stopped service can stay down for longer. Until then NIAC may not start, and says so
in its log. To do it at once, run `sudo niac update`.

**Content.** Where the `niac-content` package is installed, an update brings it
to the same release, verified the same way, before the service starts. The
daemon then takes in the new device packs and keeps every file you added or
edited. If the content cannot be fetched, verified or installed, NIAC is still
updated, the installed content keeps working, and the last attempt in Settings
says what failed. It is tried again with the next release, or install the
package with `sudo dpkg -i <file>` or `sudo dnf install ./<file>` yourself.

**Going back.** NIAC puts the previous version back when an update fails or was
cut off, with its content package and with the data directory as it was before
the update. An administrator can also ask for it, in Settings > About > Roll back,
with the password again, until the next update. No simulation may be running.
Everything saved since the update is discarded, run history and captures
included, except what is named below, and
automatic updates leave out the release you came back from.

**Sign-in.** Going back leaves the administrator's password, passkeys and
authenticator as they are now, and on Windows the approved interfaces too.

**Settings.** Other settings changed since the update, the alert webhook
included, go back to what they were. If you replaced a certificate or a webhook
because it leaked, replace it again.

**API tokens.** Going back leaves a token file in the data directory as it is
now, so a token you removed since the update stays removed. The daemon records
where the file is when it starts: after you point `--token-file` or
`NIAC_API_TOKEN_FILE` at another file, restart NIAC before you update. If the
file cannot be kept, NIAC still goes back, but with an empty token file: no API
token works until you add tokens again, and the host's log says so.

**Simulations.** An update never stops a running simulation. With one running,
the install waits, and it starts once the last simulation is stopped. A
simulation cannot start while an update is installing.

| Platform | Data directory | Triggers |
| --- | --- | --- |
| Linux (`.deb`, `.rpm`) | `/var/lib/niac/.niac`, or `/var/lib/niac` once `/var/lib/niac/library` exists | `niac-update.timer` (daily), `niac-update.path` (Install), `niac-update-boot.timer` (after a boot, then every five minutes) |
| macOS (`.pkg`) | `/usr/local/niac/.niac` | `com.niac.update` (daily and Install), `com.niac.update-boot` (after a boot, then every five minutes) |
| Windows (MSI) | `%ProgramData%\NiAC` | the `NiAC Update` scheduled task (daily, and started by the service on Install) |

On Windows an update installs the release's MSI, so the service, the scheduled
task, folder permissions and every shipped file move to the new version. It
keeps your firewall choice. An install from the `.zip` takes every file the new
`.zip` ships.

Known limits:

- **Archives:** the `.tar.gz` archives carry no update triggers, so nothing
  installs on its own. On Linux `niac update` refuses a binary that neither
  dpkg nor rpm owns; on macOS a manual `sudo niac update` installs the `.pkg`.

## Signal Handling

`SIGHUP` means different things depending on how NIAC was started, because
the two modes have different things worth reloading without a restart:

- **Daemon mode** (`niac daemon`, including the systemd unit) — `SIGHUP`
  re-reads the attachment policy file, reloads the TLS certificate (open
  connections keep the one they started with) and rotates the API
  bearer-token set from the configured token file (or `NIAC_API_TOKEN`),
  without dropping connections or restarting the simulation. For the packaged
  service, `sudo systemctl reload niac` sends it. See
  `cmd/niac/cmd_daemon.go`'s `handleSIGHUP`.
- **Single-shot mode** (`niac daemon --once <interface> <config-file>`) — the
  same runtime with no listener, so there is nothing to rotate; it runs for
  `--duration` or until interrupted, then prints a JSON summary. On Linux, root is
  refused in a data directory that belongs to the service: run it as the `niac`
  account (`sudo -u niac niac daemon --once ...`), with the service stopped.

`SIGTERM`/`SIGINT` mean the same thing in both modes: stop the simulation and
exit cleanly.

## Windows

Download `niac-<version>-windows-amd64.msi` from the GitHub release and open
it. The MSI copies `niac.exe` under `%ProgramFiles%\NiAC`, adds it to the
machine `PATH`, installs and starts the `NiACSimulator` service, gives it a
Start Menu shortcut, registers the daily `NiAC Update` task, trusts NIAC's certificate in `LocalMachine\Root`, and
opens the setup page in your browser with the one-time code filled in. When
Npcap is missing it then starts the official Npcap installer, fetched from
npcap.com (NIAC never bundles Npcap). On arm64 Windows, use the zip.

A silent install takes the same defaults but opens no browser and does not
install Npcap (its free edition has no silent mode):

```powershell
msiexec /i niac-<version>-windows-amd64.msi /qn
niac setup link    # elevated: prints the first-run link
```

Properties: `TRUSTCERT=0` leaves the trust store alone, `FIREWALL=0` adds no
firewall rule, `OPENSETUP=0` opens no browser. Uninstall from Settings > Apps,
or `msiexec /x <msi> /qn`; it removes the service, task, firewall rule and
certificate trust and keeps `%ProgramData%\NiAC`. Add `PURGE=1` to delete that
too. While an update is unfinished, uninstalling fails: run `niac update` as
administrator first, or uninstall with `PURGE=1` to delete everything without
finishing it.

The service keeps everything in `%ProgramData%\NiAC`: its account, certificates,
attachment policy, run history (`niac.db`), library and logs. `NIAC_LIBRARY_ROOT`
in the service's environment moves the library alone, and `NIAC_STORAGE_PATH` the
run history. The MSI gives that directory a protected ACL that admits
only SYSTEM and Administrators. Because only Administrators can read it, run
`niac` commands that talk to the service from an elevated shell.

On Windows, a link (symbolic link or junction) inside the data folder isn't
supported: the service doesn't start with one, and an update is refused.

The service logs to `%ProgramData%\NiAC\logs\niac.log`. The file rotates at
10 MB; five older ones are kept, compressed, for up to 30 days. To follow it from
an elevated shell:

```powershell
Get-Content "$env:ProgramData\NiAC\logs\niac.log" -Tail 50 -Wait
```

If the service refuses to start, `niac service status` and `niac status` show the
reason. It is also in Event Viewer under Windows Logs > Application, source
`NiACSimulator`.

The service listens on loopback (`127.0.0.1:8445`) unless the machine-level
`NIAC_LISTEN_ADDR` says otherwise. The MSI adds an inbound rule for TCP 8445 on
the Domain and Private profiles, never Public; while the service listens on
loopback it admits nothing.

Never put the API token in a machine-level `NIAC_API_TOKEN` variable: machine
environment variables live under `HKLM` and every local user can read them.
Keep tokens in a token file under `%ProgramData%\NiAC` and set only its path,
`NIAC_API_TOKEN_FILE`, for the service. The web UI signs in with the
administrator account either way (see "Signing in" above).

The service loads the token file only if SYSTEM or Administrators own it and
every directory above it, no other account can write, delete or re-ACL it, and
nothing on the path is a symbolic link or junction. Windows has no permission
bits, so that ACL check replaces the mode check Linux and macOS use. Create the
file inside the installer's directory, so it inherits that directory's ACL. The
command prints the token once. From an elevated shell:

```powershell
$dir = "$env:ProgramData\NiAC"
niac token create --name backup-script --scope read-write --token-file "$dir\tokens.json"
[Environment]::SetEnvironmentVariable("NIAC_API_TOKEN_FILE", "$dir\tokens.json", "Machine")
[Environment]::SetEnvironmentVariable("NIAC_LISTEN_ADDR", "0.0.0.0:8445", "Machine")
Restart-Service NiACSimulator
```

The service reads both variables at start, and a later change to the file within
seconds. A token file another account can write, such as one granted to Users or
copied from a user's profile, is refused: the service logs why and serves
nothing. The check judges who can change the file, not who can read it, so keep
the file in `%ProgramData%\NiAC`, whose ACL admits only SYSTEM and
Administrators.

Npcap is required for packet capture and injection features:

```text
https://npcap.com/
```

Install Npcap in WinPcap-compatible mode when using tools or workflows that
expect the WinPcap API.

## Docker

`deploy/docker/Dockerfile` builds an image from a published release: it
downloads that release's Linux archive, checks it against the release's
`checksums.txt`, and installs the same binary the `.deb` and `.rpm` carry.
There is no published image; build it for the release you want:

```bash
docker build --build-arg NIAC_VERSION=0.111.0 -t niac:0.111.0 deploy/docker
docker run -d --name niac --network host \
  --cap-add NET_RAW --cap-add NET_ADMIN \
  -v niac-data:/var/lib/niac niac:0.111.0
curl -sk https://127.0.0.1:8445/__version
```

- **Host network.** A simulation attaches to a host interface by name, which
  a bridged container cannot see. The listener therefore binds the host's
  loopback on 8445, as the packages do; set `NIAC_LISTEN_ADDR` to expose it,
  and `NIAC_API_TOKEN` or `NIAC_API_TOKEN_FILE` before you do.
- **`NET_RAW` and `NET_ADMIN`.** The daemon runs as the unprivileged user
  `niac` (uid 10001) and reaches raw sockets through file capabilities on the
  binary, which need both capabilities granted. Without them every `niac`
  command in the container fails with `Operation not permitted`, and
  `--security-opt no-new-privileges` has the same effect.
- **Approved interfaces.** Every scenario starts only on an interface the
  attachment policy approves. The container runs as an unprivileged user and
  has no root-owned policy file, so approve its interfaces on the run line,
  after the image: `niac:0.111.0 daemon --attachment-policy eth1=direct`
  (docs/ATTACHMENTS.md, "Approving an interface").
- **One volume.** Configs, recovery records, tokens and the self-signed
  certificate all live under `/var/lib/niac`. Keep the volume when you
  replace the container with a newer image and the running simulation is
  recovered, exactly as a package upgrade recovers it. A bind mount must be
  owned by uid 10001.

## Validation

After installation:

```bash
niac version
niac --help
```

For API deployments on Linux and macOS, set `NIAC_API_TOKEN` (or
`NIAC_API_TOKEN_FILE`) and validate the health endpoint from the same host or
trusted management network. On Windows, use the token file described above.

### Automated deployment validation

An install is not finished until the service answering on the host is provably
the artifact the release published. `make deploy-validate` installs a released
package over ssh and asserts that:

- `/__version` reports the installed version,
- `uiBuildHash` is non-empty, which is the only signal that the web UI was
  embedded (a binary built outside the make pipeline reports an empty hash and
  serves no UI),
- upgrading over the configuration, database and recovery state an **older**
  release left behind does not leave the unit restarting, and
- the daemon still starts a simulation afterwards, and the one that was running
  before the upgrade survived it.

That last pair is why the first install is the previous release rather than the
same package twice: a reinstall of identical bytes crosses no version boundary,
so nothing an older build wrote is ever carried forward. The simulations run on
throwaway `dummy` interfaces the script creates and deletes, so nothing it
starts reaches the host's network.

```bash
make deploy-validate HOST=dev-srv-ubuntu
make deploy-validate HOST=dev-srv-fedora RELEASE=v0.95.38
make deploy-validate HOST=dev-srv-ubuntu FROM_RELEASE=v0.95.57
make deploy-validate HOST=dev-srv-ubuntu FROM_RELEASE=none   # same-version reinstall
make deploy-validate HOST=dev-srv-ubuntu PACKAGE=./dist/niac_0.95.38_amd64.deb
```

`HOST` is an ssh target with passwordless sudo and is required; deployment
hosts are passed in rather than hardcoded. `FROM_RELEASE` names the build
installed first and defaults to the release immediately before `RELEASE`. The assertions run on the host
against the loopback listener, so a closed firewall does not read as a broken
deployment. Packages themselves are built by goreleaser in CI — there is no
local packaging target, and `deploy-validate` deliberately does not add one.

`make docker-validate` makes the same assertions for the Docker image on the
host it runs on: it builds the image for `RELEASE` and the release before it,
runs the older one with a simulation on a `dummy` link, replaces it with the
newer one on the same volume, and checks the version, the restart count, the
recovered simulation and a fresh start. CI runs it whenever `deploy/docker`
changes.

```bash
make docker-validate
make docker-validate RELEASE=v0.111.0 FROM_RELEASE=v0.110.0 PORT=8449
```

`PORT` must be free: with host networking the daemon would otherwise walk to
the next port, and the checks would read whatever already answers there.
