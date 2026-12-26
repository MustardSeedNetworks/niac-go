# ADR 0011: Root helper records interface approvals for the Linux service account

**Status:** Accepted (2026-12-09); amended 2026-12-14 (edits, below)

## Context

Owner decision §28 (#3343, #3352) lets an administrator approve a host
interface when starting a simulation on it, from the Simulation page or with
`niac simulation start --approve-interface`. The daemon records the approval in
the attachment policy file so it survives a restart.

That file is trusted only when root owns it and no one else can write it
(`internal/attachpolicy`). The macOS daemon (launchd, root) and the Windows
service (SYSTEM) write it directly. The Linux package runs the daemon as the
unprivileged `niac` account, with `NoNewPrivileges=yes` and a bounding set of
`CAP_NET_RAW CAP_NET_ADMIN`. It cannot write a root-owned file, so on the
install path the lab uses (CT304) every approval came back `permission_denied`
with a `sudo niac attachment-policy add` hint (#3351).

Two properties have to hold:

1. The policy file stays root-owned and is the only store. There is no path
   anyone but root can write, and no second file with weaker trust.
2. An authenticated administrator's request is the only thing that adds an
   approval. The daemon checks admin scope, CSRF and a password step-up
   (ADR 0010) on `POST /api/v1/attachment-policies`, and nothing else can turn
   a request into a write. The helper sits behind that route, after every one
   of those checks, so it adds no way around them.

## Decision

A small root helper, started by systemd socket activation, appends one policy
to the file on the daemon's behalf.

- `niac-attachment-approve.socket` listens on
  `/run/niac-attachment-approve.sock`, owned `root:niac`, mode `0660`, with
  `Accept=yes` and `MaxConnections=4`. Only root and the `niac` group can
  connect.
- Each connection starts one `niac-attachment-approve@.service` instance as
  root. It runs `niac attachment-policy record-approval` (hidden) with the
  connection on stdin and stdout, a 30 s runtime cap, and the sandbox
  described below.
- The request is one line in the policy file's own syntax
  (`INTERFACE=direct|access:VLAN|trunk:VLAN,...`), at most 32 KiB, read under a
  10 s deadline. It carries no path: the helper only edits
  `attachpolicy.DefaultPath()` under root trust. (As accepted, the request had
  no verb and the helper could only append; the amendment below adds replace,
  remove and change.)
- The helper re-checks everything it can on its own, whatever the daemon
  already checked (`Recorder.Decide`, now roots `pkg/ifpolicy`):
  - the peer's `SO_PEERCRED` uid is the `niac` account;
  - the line parses and is already in canonical form;
  - the interface exists on this host (`net.Interfaces`);
  - the result does not contradict the file;
  - the file passes the same root-ownership check the daemon applies.

  It writes through the policy file's own edit path: atomic, root-owned, `0644`.
- The reply is one JSON line: an outcome (`added`, `present`, `invalid`,
  `interface_not_found`, `conflict`, `untrusted`, `refused`, `failed`) and a
  message. The daemon turns each outcome into a typed API error with a next
  step. It applies the approval in memory only when the file holds it.
- Audit: the daemon already logs `attachment.approved` with the administrator's
  name. The helper journals every request, including refused ones, with the
  peer uid and pid, the line and the outcome. The daemon does not send a
  "requested by" field, because the helper could not verify it.
- `/etc/niac` becomes `root:niac 0750`. It used to be `niac:niac`, which let
  the service account rename or delete the root-owned file inside it.
  `postinstall.sh` corrects an existing install. The daemon writes nothing
  there, so `/etc/niac` leaves `niac.service`'s `ReadWritePaths`.
- `niac.service` `Wants=` and `After=` the socket. `postinstall.sh` enables and
  starts the socket. `preremove.sh` stops and disables it on removal.

The helper's sandbox:

- It sets `ProtectSystem=strict` with only `/etc/niac` writable, plus
  `ProtectHome` and private `/tmp`, devices and IPC.
- `RestrictAddressFamilies=AF_UNIX AF_NETLINK` and `IPAddressDeny=any`: no IP
  and no packet sockets.
- `SystemCallFilter=@system-service ~@privileged @resources`,
  `MemoryDenyWriteExecute`, `RestrictNamespaces` and `NoNewPrivileges`.
- The bounding set has to stay `CAP_NET_RAW CAP_NET_ADMIN`.
  `/usr/bin/niac` carries those as effective file capabilities, and the kernel
  refuses to exec such a file when the bounding set would drop any of them
  (the CI job asserts that exec fails with an empty set). With no IP or packet
  socket, `CAP_NET_RAW` has nothing to open. `CAP_NET_ADMIN` over rtnetlink
  can still change links, addresses and routes, so a compromised helper holds
  no more network authority than the daemon already has, plus the one root
  write described here.

The macOS and Windows daemons are unchanged: they write the file themselves.
A daemon run by hand, or in the Docker image, has no socket to reach. It keeps
the existing `permission_denied` answer and its root command, and the
container takes its approvals as `--attachment-policy` flags.

## Consequences

- An administrator's approval from the UI or the CLI takes effect at once on
  the Linux package, as it does on macOS and Windows, and it survives a restart.
- **The `niac` account can now append approvals for real interfaces.** The
  helper cannot see the administrator's session. It trusts the service
  account to have checked admin scope, and it bounds what that account can
  ask for. This does not weaken anything that mattered. The attachment policy
  constrains API clients, not the daemon: the daemon enforces it on itself,
  and it already holds `CAP_NET_RAW` and `CAP_NET_ADMIN` on every interface. A
  compromised daemon could drive any NIC without touching the file. What the
  root-owned file guards against still holds:
  - other local accounts cannot connect;
  - a non-admin API client is stopped by the route's admin scope;
  - nothing can write anything but one well-formed line for a real interface,
    to a fixed root-owned path.
- Another root-run entry point exists. Its attack surface is one bounded line,
  checked by the same parser that reads the file, under the sandbox above.
- An operator can turn the helper off with
  `systemctl mask --now niac-attachment-approve.socket`; `disable` alone does
  not last, because the service starts the socket again. Approvals then
  return to `permission_denied` with the `sudo` command and the command that
  restarts the helper.

## Alternatives considered

- **A second, service-writable approvals file, honoured only for interfaces on
  the host.** It needs no root process. But it adds a store the `niac` account
  can write without any check, splits `list` and `remove` across two files,
  and breaks the rule that the operator's approvals live in one root-owned
  file.
- **polkit (`pkexec`) or a sudoers rule.** Both need the daemon to exec a
  setuid binary, which `NoNewPrivileges=yes` forbids. Lifting that for the
  whole daemon is a bigger loss than the helper. polkit is also a dependency
  minimal and container hosts often lack.
- **A long-running root daemon instead of `Accept=yes`.** It would keep a root
  process alive between approvals, which are rare, to save one exec each.

## Amendment 2026-12-14: replace, remove and change (D-NIAC-79)

Owner decision §29 makes any terminal step in a normal operator flow a defect,
and #3378 moves attachment-policy management into Settings. With an add-only
helper, removing an approval, changing its mode, or approving a mode that
replaces one would still end in `sudo niac attachment-policy` on the Linux
package, the install the lab uses. So the request line gains a verb:

- `add POLICY`: what the helper did before.
- `replace POLICY`: `attachpolicy.Replace`, what `add --replace` does.
- `remove POLICY`: `attachpolicy.Remove`, one exact line. A bare interface name
  (the CLI's "every policy for en10") is not accepted.
- `change FROM TO`: `attachpolicy.Change`, both on one interface.

Each is still one canonical line under the same size and time limits, with no
path. The helper re-checks the peer uid and the canonical form for every verb.
It checks that the interface exists for every verb except `remove`, which may
withdraw an approval for an interface the host no longer has. New outcomes are
`removed`, `changed` and `absent` (the file does not hold the approval named).
A `replace` that would leave the file as it is answers `present`, the same
as an `add` of an approval already held, and a `change` to the same approval
is invalid. No policy names an interface starting with `#`, because the file
reads such a line as a comment and a `remove` must never delete one.
The daemon still checks admin scope, CSRF and the step-up first, now on `PUT`
and `DELETE` as well as `POST`, and refuses an edit to an approval that came
from an `--attachment-policy` flag before it asks the helper.

Property 2 above becomes: an authenticated administrator's request is the only
thing that changes the approvals. Widening the helper from appending to
editing gives a compromised `niac` account two capabilities it did not have.
It can withdraw approvals, which denies service and grants nothing. It can
also turn an approved interface into a different mode. For example, it can
turn `access:200` into `direct`, a change the add-only helper refused as a
conflict. That account could already add any consistent approval for any
interface, so what is new is overriding an administrator's existing choice
for an interface, not reaching interfaces it could not reach before. The
helper cannot tell that apart from an administrator's request: admin scope,
CSRF and the step-up live in the daemon, which is the peer it trusts. The
helper's journal line records every edit with the peer uid. The other
properties are
unchanged: the file stays root-owned and is the only store, other local
accounts cannot connect, and every write goes through the same parser and
consistency check the daemon applies when it loads the file.

## Moved to roots (2026-12-15)

The file, its trust check and the helper's protocol and decision now live once
in roots `pkg/ifpolicy` (support row F-29), which seed and stem also use.
NIAC keeps its grammar as `attachpolicy.Codec`, plus the path, socket, service
account, CLI, routes and copy. Nothing on the wire changed: the request line,
the verbs, the JSON `outcome` key and its values are as above. One defect is
fixed in the move. Edits now take a root-only lock file beside the policy
file and decide inside it, so a CLI edit and a helper edit at the same moment
no longer lose one of them (#3500).

## Related issues and PRs

- #3343, #3352 (owner decision §28: approve an interface at start)
- #3351 (this decision)
- #3378 (the 2026-12-14 amendment: approvals managed in Settings)
- #3500, #3512 (mechanism moved to roots `pkg/ifpolicy`, edits locked)
