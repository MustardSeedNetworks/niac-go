#!/bin/bash
# Guards .pre-commit-config.yaml: it must parse, every rev must be an exact
# tag, markdownlint-cli2 must stay on the version mk/lint.mk runs (CI's gitleaks,
# actionlint and zizmor versions live in the shared .github workflows), and nothing slow
# (full test suites, the build, whole-tree gosec) may come back into a hook.

set -euo pipefail

repo_root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$repo_root"

config=.pre-commit-config.yaml
PRE_COMMIT_VERSION=4.5.1

if command -v pre-commit >/dev/null 2>&1; then
    pre-commit validate-config "$config"
else
    pipx run "pre-commit==$PRE_COMMIT_VERSION" validate-config "$config"
fi

failed=0
fail() {
    echo "pre-commit config: $*"
    failed=1
}

while IFS= read -r rev; do
    [[ "$rev" =~ ^v[0-9]+(\.[0-9]+){2,3}$ ]] || fail "rev '$rev' is not an exact version tag"
done < <(sed -nE 's/^[[:space:]]*rev:[[:space:]]*"?([^"[:space:]]+)"?.*/\1/p' "$config")

rev_of() {
    grep -A1 -F "repo: $1" "$config" | sed -nE 's/^[[:space:]]*rev:[[:space:]]*v?([^[:space:]]+).*/\1/p'
}

markdownlint_mk=$(sed -nE 's/^MARKDOWNLINT_CLI2_VERSION := ([0-9.]+)/\1/p' mk/lint.mk)

[ "$(rev_of https://github.com/DavidAnson/markdownlint-cli2)" = "$markdownlint_mk" ] ||
    fail "markdownlint-cli2 rev differs from mk/lint.mk ($markdownlint_mk)"

entries=$(sed -nE 's/^[[:space:]]*entry:[[:space:]]*(.*)/\1/p' "$config")
for banned in 'go test' 'make build' 'gosec' 'npm test' 'npm run test' 'vitest.mjs run'; do
    if grep -qF -- "$banned" <<<"$entries"; then
        fail "a hook runs '$banned'; full suites, the build and gosec belong in CI"
    fi
done

exit "$failed"
