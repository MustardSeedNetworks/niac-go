# NIAC Web UI

The NIAC web UI is a React/TypeScript application embedded in the NIAC binary.
It uses the same HTTPS API and authoritative runtime state as the CLI and
daemon.

## Access

Start the daemon and open:

```text
https://localhost:8445
```

The daemon is HTTPS-only. A development installation uses a self-signed
certificate unless the operator installs a trusted local certificate. A
plain `http://` request to the daemon's port is answered with a redirect to
`https://` on the same port and is served nothing else.

The UI signs in with the administrator account. A new daemon shows a setup
page first, which asks for the one-time code the daemon wrote on its host (see
"Signing in" in [DEPLOYMENT.md](DEPLOYMENT.md)). The session is a pair of
HttpOnly, Secure, SameSite=Strict cookies that page script cannot read; the UI
refreshes the short-lived access cookie on its own and stores nothing in
browser storage. Mutating requests also use the per-session CSRF token
returned by the daemon. Signing out ends the session on the daemon; if that
cannot be confirmed, the sign-in page says so.

## Browser support

Chrome stable, Edge stable and current Safari are the supported browsers,
the same across every Mustard Seed Networks product. Playwright drives two
engines on every pull request: Chromium, which stands in for Chrome and Edge
(both Blink), and WebKit, which stands in for Safari. The policy lives in the
fleet engineering docs (`E2E_CONVENTIONS.md`, "Browser coverage"); adding a
browser or engine needs an issue and an amendment there first, not a change
here.

Playwright WebKit is automated coverage, not proof of Safari compatibility.
Release candidates are also exercised in actual Safari and Edge.

The critical journey includes authentication, navigation, routed preflight,
start/stop/restart, live topology and statistics, SSE reconnection, offline
packet analysis, dialogs, clipboard actions, downloads, and narrow-width
layout.

## Primary workflows

- **Dashboard** — build, simulation, device, and traffic status.
- **Simulation** — choose a configuration and physical attachment, run
  preflight, and start or stop the runtime.
- **Running devices** — inspect the authoritative state of the active devices.
- **Device library** — create and edit saved device configurations.
- **Topology** — view authored and observed links and discovery data.
- **Alerts** — configure observable runtime notifications. The policy is kept in
  `alerts.json` in the data directory and survives a restart.
- **Fault injection** — inject and clear supported interface or protocol
  faults and control PCAP replay.
- **Logs** — inspect the live structured log stream.
- **Packets** — inspect live packets or analyze an uploaded capture while no
  live capture is running.
- **Compare & merge** — compare or merge configuration documents.
- **SNMP walks** — validate, analyze, sanitize, and manage walk files.

The canonical route registry is `ui/src/pageRegistry.tsx`; navigation groups
are defined in `ui/src/navGroups.ts`.

## Live updates

Simulation status, topology, statistics, logs, and packet streams use SSE or
WebSocket endpoints as appropriate. Clients reconnect interrupted event
streams and fetch authoritative state again rather than treating the last
event as durable truth.

Device tables use shared filtering, pagination, and virtual scrolling for
larger result sets. Every path enforces the absolute 1,000-device ceiling for
one configuration; the daemon additionally bounds concurrent sessions and
total devices across everything running at once.

## Development

Frontend source lives in `ui/src`. The repository pins Node and npm in
`.nvmrc` and `ui/package.json`.

```bash
cd ui
npm ci
npm run lint
npm test
npm run build
```

`npm run build` writes directly to `internal/api/ui`. Do not copy or sync a
second build directory. A release build always uses `make build` so the
frontend and backend are built together and the embedded UI hash is injected
into `/__version`.

The UI uses:

- TypeScript with strict checking through `tsc`;
- Biome for linting and formatting;
- Vitest and Testing Library for component behavior;
- Playwright for critical browser journeys;
- Tailwind CSS and the design tokens in `ui/src/index.css`;
- i18next with English and Spanish catalogs.

## Verification

For a UI or API contract change, run:

```bash
make fmt-check
make lint
make test
make test-e2e
make security
make build
```

CI runs the suite on Chromium and WebKit. Failed attempts retain traces even
when a retry passes. Actual Safari and Edge evidence is recorded during
release acceptance.

## Troubleshooting

### The page cannot connect

1. Confirm the daemon is running.
2. Verify `https://localhost:8445/__version`.
3. Accept or trust the development certificate only after confirming it is the
   expected NIAC endpoint.
4. Check the daemon log for listener or authorization errors.

### Authentication fails

1. Confirm the token was created by the current daemon configuration.
2. Re-enter it after a reload; tokens are intentionally not persisted.
3. Check for a structured authorization error in the browser network panel and
   daemon log.

### Live data stops

Confirm the simulation is still running, then inspect the affected SSE or
WebSocket request. The UI should reconnect automatically; a repeated failure
is a defect and should include the browser/version and daemon log.

### The UI does not match the installed version

Check `/__version`. `uiBuildHash` must be non-empty. If it is empty, the binary
was not built through the supported full-build pipeline.
