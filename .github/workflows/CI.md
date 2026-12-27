# CI/CD Pipeline

The CI pipeline runs on every pull request and merge-queue group. A push to main
runs `ci-smoke.yml` instead of this suite. **All checks must pass.**

Every job except `changes` is gated on the `changes` job's path filters, so a
docs-only PR does not pay for a Go build. `ci-complete` is the single required
status check — it depends on every other job, so adding a job to `ci.yml`
without adding it to `ci-complete`'s `needs:` list makes that job advisory.

`changes`, `backend`, `race`, `frontend`, `storybook`, and `e2e` call the
reusable workflows in `MustardSeedNetworks/.github`, pinned to one
release commit (the `# vX.Y.Z` comment on each `uses:` line). Caller jobs grant the permissions
those workflows declare (`id-token: write` for path filters, `actions: read`
to download an artifact). That
commit pins `apt-install` and `flake-budget` to the called repository, so this
repo does not vendor them. Jobs that already call `apt-install` keep the remote
`v1.13.0` ref.

`ci-complete` stays in this file. The shared aggregator would publish the
check as `ci-complete / CI Complete`, and branch protection plus `release.yml`
require the plain name `CI Complete`. The local job still runs on
`if: ${{ !cancelled() }}` and fails unless every needed job succeeded or was
skipped. macOS and Windows builds are inside the `backend` caller, so they are
not separate `needs` entries.

These jobs stay in this file because the shared workflows have no input for
them: `build-ui` (the shared frontend workflow does not produce the production
bundle), `lint-windows` (`only-new-issues`, pull requests only), the raw-socket
boundary, security scanning, `short-checks`, the release-shaped build, the
Docker image check, and `ci-complete`.
`phone-width`, `dependency-review`, and `codeql-alert-gate` were already callers of other shared workflows and are
unchanged.

## Light PR runs, full suite in the queue

A pull request runs lint, typecheck, unit tests, the required security scans, build verification and
the PR title/body lint. `race-1`, `race-2` and `race-3` (the race detector, sharded by
`scripts/race-shard.sh`) and the `e2e` browser shards run only in the merge queue; a PR that changes
the UI runs E2E Smoke alone. A PR gets feedback sooner and the full suite still runs once, on the exact commit that lands.

- On a PR those jobs show as skipped, and `CI Complete` treats a skip as success.
- In the merge queue `CI Complete` requires them to have succeeded. A skip there
  fails it, so a broken `if:` cannot let code land untested.
- A PR that changes the CI definition runs the race detector and every browser
  shard, and one that changes the E2E setup runs every browser shard (`full_ci` in
  `ci.yml`), because nothing else tests those before the queue. A changed spec
  alone does not. The macOS jobs and `wire-parity`
  stay in the queue and the nightly run.
- For any other PR, run the browser and race tests your change touches yourself.
  Add the `full-ci` label only after the queue has ejected the PR once. The label
  is read from the event, so close and reopen the PR after adding it.
- `gh workflow run ci.yml --ref <branch> -f full=true` runs every job on a branch.
  Without `full` a dispatch checks only what the last commit changed.

## The nightly full suite

The first merge after 08:00 UTC starts `ci.yml` on main with every job, whatever
changed (`nightly-start.yml`). GitHub starts scheduled runs hours late, so the
schedule there is only the backup for a night without a merge. A failure opens
the issue "Nightly full suite failed on main", and no release goes out on its own
while it is open. The first merge or scheduled start after 14:00 UTC opens it for
a night without a run. The next nightly run that passes closes it; a run started
by hand does not.

- One job runs only here and in a full dispatch: `recorded-walks` compares all 745
  sanitized walks and 2,835 qualified recordings with what NIAC serves
  (`docs/CORPUS_REPLAY.md`). It takes about 15 minutes.
- Every fully tested commit carries a `Full Suite` status, from the nightly run or
  from the merge queue. `release.yml` refuses a tag whose commit has no passing one.

## GitHub Actions Workflows

### ci.yml - Main CI Pipeline

| Job | Description | Checks |
| ------------------- | --------------------------- | ----------------------------------------------------------------------------- |
| `changes` | Path filtering | Shared `ci-changes.yml`. Decides which downstream jobs run |
| `backend` | Go checks | Shared `ci-backend.yml`: Linux gates, plus macOS and Windows off pull requests |
| `lint-windows` | Windows lint | Local. `only-new-issues` on pull requests; the shared job cannot express that |
| `race` | Go race detector | Shared `ci-race.yml`. `go test -race` |
| `capture-rawsocket` | Raw-socket boundary (Linux) | Local. `rawsocket`-tagged tests of capture, daemon and API, which need CAP_NET_RAW |
| `virtual-radios` | Virtual Wi-Fi radios (Linux) | Local. The real daemon on `mac80211_hwsim` radios; fails when the runner's kernel lacks the module |
| `build-ui` | Build UI (shared artifact) | Local. Builds the frontend once; `build` and `e2e` consume the artifact |
| `frontend` | React/TS checks | Shared `ci-frontend.yml`: tsc, Biome, Vitest coverage, Storybook build |
| `storybook` | Storybook | Shared `ci-storybook.yml`: interactions, accessibility, injected-defect contract |
| `security` | Security scans | Shared `ci-security.yml`: govulncheck, npm audit over every lockfile, and Trivy all gate; gosec reports to code scanning (the gosec that gates runs inside golangci-lint) |
| `short-checks` | Short Linux gates | Local. One job for the gates that each take seconds: secret scan, actionable errors, actionlint, zizmor (blocks on High), CI conformance, the shared repo checks, release notes, Markdown lint (changed files), i18n. Every step runs even if an earlier one failed |
| `build` | Build verification | Multi-arch binaries with full ldflags, UIBuildHash verified |
| `e2e` | Browser tests | Shared `ci-e2e.yml`: chromium and webkit in four shards each, plus `@smoke` and the auth, history, query, permissions, and unsaved suites, in the Playwright 1.65 image. Needs only `build-ui`, so it runs beside `backend` |
| `codeql-alert-gate` | CodeQL alert gate | Fails on open High/Critical CodeQL alerts; reusable from `.github` |
| `ci-complete` | Aggregate gate | Local job named `CI Complete`. The required status check |

### Other Workflows

| Workflow | Purpose |
| ---------------------- | ----------------------------------------------------- |
| `cache-npcap-sdk.yml` | Cache the Npcap SDK for Windows builds |
| `codeql.yml` | CodeQL security analysis (Go, JS/TS) |
| `docs-link-check.yml` | Weekly external link check (split out of `ci.yml`) |
| `label-sync.yml` | Sync label definitions |
| `license-check.yml` | Verify dependency licenses |
| `merge-queue-ejection.yml` | Stop a PR the merge queue keeps ejecting |
| `nightly-start.yml` | Starts the nightly full suite, and reports a night without one |
| `pr-hygiene.yml` | Title lint, PR body template, auto-labels |
| `release-please.yml` | Automated version management and release PRs |
| `release.yml` | goreleaser release builds, signing, SLSA provenance; publishes once the acceptance run on the draft's files passes |
| `scorecard.yml` | OpenSSF Scorecard |

## Build contract

`build` verifies the Universal Build Contract, not just that compilation
succeeds: every binary embeds `Version`, `Commit`, `BuildTime` and
`UIBuildHash`. The "Verify UIBuildHash embedded" step (added in #1251)
recomputes the expected 32-character md5 hash from `internal/api/ui/`,
confirms `internal/api/ui/` is not empty (the frontend-dist artifact from the
`build-ui` job actually landed), and greps the built binary's strings for
that hash — catching a build that ships without the `-X ...UIBuildHash=...`
ldflag actually taking effect. A raw `go build` in CI would otherwise produce
a binary whose `/__version` reports `"unknown"`, the silent failure this
check exists to catch.

## Workflow security

`short-checks` runs two scanners over `.github/workflows/` itself:

- **actionlint** — syntax, expression and shell errors inside `run:` blocks.
  It catches things a plain YAML parse does not, including duplicate `with:`
  keys, which `yaml.safe_load` accepts silently by keeping the last one.
  `SC2129` is ignored as a pure style preference; every correctness rule stays on.
- **zizmor** (pinned in the shared `short-checks` action) — Actions security scanner. **Blocks on High
  findings.** The repo sits at zero High. One finding survived review and
  carries a `# zizmor: ignore[...]` comment with the reasoning inline (in
  `release-please.yml`); anything else that reaches High fails the build.
  Medium, Low and Informational are reported but not yet enforced (currently
  1 medium, 1 low, 6 informational).

Permissions follow least privilege: workflows declare `permissions: {}` (or
`contents: read`) at the top level and grant scopes per job. A new job that
needs a write scope declares it on the job, never workflow-wide. `release.yml`
deliberately runs without npm caching, because its output is published and
attested and a restored cache entry could land inside a signed artifact; it
opts out by passing `cache: ""` to the `setup-node` composite action.

## The Node.js pin lives in one file

`.nvmrc` is the single source of truth for the Node version. Every workflow that
needs Node uses the shared `MustardSeedNetworks/.github/.github/actions/setup-node`,
and that composite reads
`.nvmrc` via `node-version-file` — it has **no `node-version` input**, so no
caller can override it and no second copy of the version can exist.

That input used to default to a literal, and it drifted: Renovate bumps the
manifests it can see and cannot see a default buried inside a composite, so CI
ran 26.7.0 against manifests demanding 26.8.1 and logged EBADENGINE on every
job for weeks. "Must stay in step" was the previous rule here, and a rule that
depends on someone remembering is not a mechanism.

The remaining pair that can disagree is `.nvmrc` and the `engines` field in
`package.json`. Making that a hard failure (`engine-strict=true`) is the obvious
next step and is deliberately **not** taken yet: Homebrew's newest `node` is
26.7.0, so 26.8.1 is not installable through the fleet's normal channel, and
turning the mismatch fatal would block local development in all four repos. See
the linked issue.

The npm version is still declared in the composite; `packageManager` in
`package.json` is what `engines` checks it against.

## Releases

release-please opens the release PR and arms it at most once a day: only
when the latest release is at least 20 hours old. Until then the PR keeps
accumulating merged changes.

To ship a security fix sooner, merge the release PR by hand once its checks
are green:

```bash
pr=$(gh pr list --head release-please--branches--main \
  --json number --jq '.[0].number')
gh pr merge --auto "$pr"
```

To hold a release, label the release PR `release: hold`; the daily arm step
then leaves it alone.

## CI Must Pass Before Merge

`main` is protected. Push a feature branch, open a PR, and let CI gate it:

```bash
gh pr create --fill
gh pr merge --auto
```

`main` uses a **merge queue**, which rejects `--squash` and `--delete-branch`
on `gh pr merge`: the queue owns the merge method. A queued PR reports
`BLOCKED` with an entry under `mergeQueue`, not `CLEAN` — check
`mergeQueueEntry.state` rather than `autoMergeRequest`, which stays null.

Fix issues locally first:

```bash
make all       # Full local verification
make verify    # lint, test, security, build, schema
make test-e2e  # Build and run frontend E2E tests against the HTTPS daemon
```

## Running CI Checks Locally

### Backend

```bash
make lint-backend      # golangci-lint at ci.yml's golangci-lint-version
make test-backend      # Go tests
make test-coverage     # Coverage report
make security-backend  # govulncheck
```

### Frontend

```bash
make lint-frontend     # Biome
make test-frontend     # Vitest
make build-frontend    # Vite build into internal/api/ui/
```

### Security

```bash
make security          # All security scans
make security-secrets  # gitleaks
make security-trivy    # Trivy
```

### Workflows

```bash
actionlint -ignore 'SC2129'
zizmor --min-severity high .github/workflows/
```
