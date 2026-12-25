# ADR 0014: Commands work as the service account

**Status:** Accepted (2026-12-22)

## Context

An administrator runs `niac setup`, `restore`, `token create` and similar
commands with sudo. They work in directories that belong to the service's
account. As root, such a command would go wherever that account had pointed it,
through a link for example. A check before each file leaves a gap between the
check and the use.

## Decision

A command that works on NIAC's data gives up root for good and continues as the
account that owns the data, through roots' `pkg/runas`. The order:

1. Refuse a change while NIAC runs or an update has to be finished
   (`checkForChange`). This only reads.
2. Open the administrator's own files: the archive or the bundle.
3. Give up root (`actAsOwner`). The account is the first one on the path that is
   not root, so a link it made cannot name another. A library that belongs to
   someone else than the data directory is refused.
4. Keep updates and NIAC away (`holdForChange`), and work.

`backup`, `support-bundle` and `token` take no hold on the data: a running
simulation has it, and they have always worked beside one. A token change looks
at the update's status afterwards and says when an update began at the same time.
An update that has only just begun, and has not written its status yet, is
missed.

`niac daemon` does not change its account. Before it creates anything, it refuses
a data or certificate directory that another account can change (`api.CheckDirs`).

## Consequences

- What a command writes belongs to the service. A restore or a content install
  run with sudo no longer leaves files the service cannot replace.
- A command reads only what the service can. A scenario named with `--config`
  has to be readable for it; a log named with `--log` is opened first.
- A `backup` or `support-bundle` that fails may leave an empty file where the
  service's account cannot delete it, and says so.
- `sudo niac backup` and the like work. 0.161.0 refused them and named
  `sudo -H -u niac`, which also works.
- On macOS and Windows the service runs as root and as SYSTEM, so nothing
  changes there.
- A command that is not run as root keeps the rights it has.
- `daemon --once` stays root, because it opens network interfaces. On Linux it
  refuses a data directory that another account can change, before it reads
  anything there, and names `sudo -u niac niac daemon --once …`: the packages give
  the binary the network capabilities, so the service's account can do the run.
