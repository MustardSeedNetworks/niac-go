#!/bin/bash
# Fails when git would run no hooks in this clone. Git says nothing when
# core.hooksPath names a directory that does not exist, or when no hook was
# ever installed, so commits go through unchecked. `make lint` and `make test`
# run this first.
#
# --install sets the hooks up instead, and is what `make pre-commit-install`
# runs. It touches this clone's own configuration only.

set -euo pipefail

cd "$(dirname "$0")/.."

# CI checks out without hooks, and a source archive has no repository.
if [ -n "${CI:-}" ] || ! git rev-parse --git-dir >/dev/null 2>&1; then
    exit 0
fi

hooks_dir() {
    git rev-parse --git-path hooks
}

missing_hooks() {
    local hook dir
    dir=$(hooks_dir)
    for hook in pre-commit commit-msg pre-push; do
        [ -x "$dir/$hook" ] || printf ' %s' "$hook"
    done
}

if [ "${1:-}" = --install ]; then
    # husky left this clone pointing at a directory it generated (#3538).
    local_path=$(git config --local core.hooksPath || true)
    if [ -n "$local_path" ] && [ ! -d "$(hooks_dir)" ]; then
        echo "Clearing this clone's core.hooksPath: $local_path does not exist"
        git config --local --unset-all core.hooksPath
    fi
    # A machine-wide hooks directory runs in place of this clone's, and
    # `pre-commit install` refuses to work beside one.
    if [ -z "$(git config core.hooksPath || true)" ]; then
        pre-commit install
    fi
    # The commit-msg hook runs commitlint from the root package.
    [ -x node_modules/.bin/commitlint ] || npm ci
fi

missing=$(missing_hooks)
if [ -n "$missing" ]; then
    {
        echo "Git hooks are not installed. Missing from $(hooks_dir):$missing"
        echo "Commits and pushes from this clone go unchecked. Run: make pre-commit-install"
    } >&2
    exit 1
fi
