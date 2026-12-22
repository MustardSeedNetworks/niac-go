# Contributing to NIAC

Thanks for your interest in contributing.

## Toolchain

| Tool | Version | Why |
| ------------ | ---------- | ---------------------------------------------------- |
| Go | 1.27.5+ | All backend code (CGO + libpcap) |
| Node.js | 26.15.0 | UI build (vite, biome); pinned in `.nvmrc` |
| libpcap-dev | latest | `gopacket/pcap` requires it. `apt install libpcap-dev` (Linux), `brew install libpcap` (macOS) |
| golangci-lint | `.github/workflows/ci.yml` (`golangci-lint-version`) | The Makefile reads that pin; `make tools` installs it locally |
| pre-commit | 4.x | Git hooks. `pipx install pre-commit` or `uv tool install pre-commit` |

## First-time setup

```sh
git clone git@github.com:MustardSeedNetworks/niac-go.git
cd niac-go
make tools           # golangci-lint, npm deps, and the git hooks
make build           # frontend + backend
```

`make tools` ends with `make pre-commit-install`, which wires all three hook
stages (see [Git hooks](#git-hooks)). If a hook fails, fix the underlying
issue rather than `--no-verify`-ing past it.

## Branching and commits

- Branch from `main`. Naming: `feat/...`, `fix/...`, `chore/...`,
  `ci/...` — matches the conventional commit type.
- Commit messages must follow
  [Conventional Commits](https://www.conventionalcommits.org/). The
  `commit-msg` hook enforces this via `commitlint.config.js`.
  Allowed types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`,
  `test`, `chore`, `ci`, `build`, `revert`.

  Examples:

  ```text
  feat(snmp): add bulk walk support
  fix(capture): handle packet overflow on arm64
  chore(deps): bump gopacket to v1.5.0
  ci(release): update native artifact workflow
  ```

- PR titles follow the same Conventional Commits format. The
  `Lint PR Title` check (`pr-hygiene.yml`) fails PRs that don't match.

When an upgrade needs the operator to do something, add a note to
`docs/upgrade-notes/`; the release page shows it first.

## Git hooks

The [pre-commit](https://pre-commit.com) framework is the only hook system,
configured in `.pre-commit-config.yaml`. Install it once per clone; every
worktree of the clone then uses it:

```sh
make pre-commit-install
```

This also installs commitlint for the commit-msg hook, and clears the
`core.hooksPath=.husky/_` that a clone from the husky days still carries. With
a machine-wide `core.hooksPath`, `pre-commit install` refuses to run and the
hooks in that directory run instead; they must call `pre-commit hook-impl`.
Your global git configuration is never changed.

Git runs no hooks, and says nothing, while they are not installed. `make lint`
and `make test` fail in such a clone and name the fix.

The hooks run on the files you commit or push, never the whole tree:

- **commit** (seconds): gofmt and Biome on staged files, gitleaks,
  actionlint and zizmor on changed workflows, shellcheck, markdownlint, and
  file hygiene (whitespace, EOF, YAML/JSON/TOML syntax, large files, merge
  markers, private keys).
- **commit-msg**: commitlint.
- **push** (a minute or two): `go vet ./...`, golangci-lint on the packages
  you changed, `tsc --noEmit` and the Vitest tests related to the UI files you
  changed, and the Playwright pin guard.

The full Go and Vitest suites, the build, gosec and the file-size gate
(`scripts/shared-check.sh file-size`: Go files 900 lines, Go tests 1000, TS
files 600) run in CI and in `make test` / `make verify`, not in hooks. If a hook fails, fix the file.
Don't commit with `--no-verify` unless you've discussed it.

## Local quality gates

Between edits, `make validate-touched` lints the Go packages the branch
changed, tests them and every package that depends on them, runs Vitest on the
UI files it changed, and runs each `scripts/check-*` gate whose inputs changed.
It compares against `origin/main` and prints every command it runs.

Before pushing:

```sh
make lint            # golangci-lint + biome (zero warnings)
make test            # go test ./... + ui vitest + playwright e2e (smoke)
```

CI runs the same gates; making them green locally first saves runner
minutes.

## Local packaging

Release artifacts are built by GitHub Actions after release-please creates a
`v*` tag. Local packaging targets are developer conveniences only; do not use
local scripts to create release tags, GitHub releases, or server deployments.

## Pull requests

1. Create a feature branch.
2. Write tests. New code should not lower the coverage threshold in
   `ci.yml` (currently 40%, trending toward 90%).
3. `make lint test` locally.
4. Push and open a PR. The PR template walks you through the rest.
5. CI must be green and at least one CODEOWNERS approval before merge.

## Check the PR title and body first

CI fails a PR whose title or body breaks the PR Hygiene rules, and that only
shows after `gh pr create`. Write the body to a file from the PR template and
run the check locally before opening the PR:

```sh
make pr-check TITLE='fix(api): handle empty body' BODY=body.md
```

It runs `scripts/check-pr-body.py` from `MustardSeedNetworks/.github`, which
reads the rules out of this repo's own `.github/workflows/pr-hygiene.yml`
instead of keeping a copy, so it cannot disagree with CI. It needs `gh` signed
in. Exit 0 means the title and body pass; the failures it prints are the ones
CI would print.

## Releasing

Release Please tags releases from `main`. By default, a manual release-workflow
dispatch builds a snapshot so you can validate end-to-end without publishing or
signing assets. The `provenance_only` input is reserved for backfilling signed
provenance on an existing release.

```sh
# Snapshot the current branch.
gh workflow run release.yml --ref my-branch

# Watch progress
gh run watch

# Inspect the bundle artifact uploaded by the dry-run
gh run download <run-id> -n release-bundle-dryrun-<run-id>
```

When a real release is ready, review and merge the release-please PR. That
creates the GitHub release and `v*` tag. The tag triggers `release.yml`, which
builds Linux, macOS, and Windows artifacts on native GitHub runners, publishes
checksums, and attaches SLSA provenance.

## Reporting issues and vulnerabilities

- Public bugs: open an issue using one of the templates under
  `.github/ISSUE_TEMPLATE/`.
- Security vulnerabilities: see [SECURITY.md](./SECURITY.md). **Do not**
  open a public issue for a vulnerability.

## Code of conduct

Participation is governed by the [Code of Conduct](./CODE_OF_CONDUCT.md)
(Contributor Covenant 2.1).
