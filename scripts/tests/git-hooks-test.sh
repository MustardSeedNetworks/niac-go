#!/bin/bash
# check-git-hooks.sh in throwaway clones: it fails where git would silently run
# no hooks, and --install repairs a clone husky left behind.

set -euo pipefail

repo_root=$(cd "$(dirname "$0")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Nothing of the machine's own git configuration takes part.
export GIT_CONFIG_GLOBAL="$work/gitconfig" GIT_CONFIG_NOSYSTEM=1
: >"$GIT_CONFIG_GLOBAL"
unset CI GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

failed=0
expect() {
    local want=$1 what=$2 got=pass
    shift 2
    "$@" >"$work/out" 2>&1 || got=fail
    if [ "$got" != "$want" ]; then
        echo "git hooks: $what: $got, want $want"
        cat "$work/out"
        failed=1
    fi
}

write_hooks() {
    local hook
    mkdir -p "$1"
    for hook in pre-commit commit-msg pre-push; do
        printf '#!/bin/sh\n' >"$1/$hook"
        chmod +x "$1/$hook"
    done
}

clone() {
    clone_dir=$work/$1
    git init -q "$clone_dir"
    mkdir -p "$clone_dir/scripts" "$clone_dir/node_modules/.bin"
    cp "$repo_root/scripts/check-git-hooks.sh" "$clone_dir/scripts/"
    printf '#!/bin/sh\n' >"$clone_dir/node_modules/.bin/commitlint"
    chmod +x "$clone_dir/node_modules/.bin/commitlint"
    check=$clone_dir/scripts/check-git-hooks.sh
}

# `pre-commit install` as far as the script needs it: like the real one, it
# refuses to run beside a core.hooksPath.
mkdir -p "$work/bin"
cat >"$work/bin/pre-commit" <<'STUB'
#!/bin/sh
[ -z "$(git config core.hooksPath)" ] || exit 1
for hook in pre-commit commit-msg pre-push; do
    printf '#!/bin/sh\n' >".git/hooks/$hook"
    chmod +x ".git/hooks/$hook"
done
STUB
chmod +x "$work/bin/pre-commit"
export PATH="$work/bin:$PATH"

clone fresh
expect fail "a fresh clone without hooks" "$check"
expect pass "CI, which has none" env CI=true "$check"
expect pass "installing them" "$check" --install
expect pass "the installed clone" "$check"

clone husky
git -C "$clone_dir" config core.hooksPath "$clone_dir/.husky/_"
expect fail "a hooks path that does not exist" "$check"
expect pass "repairing it" "$check" --install
expect pass "the repaired clone" "$check"

write_hooks "$work/machine-hooks"
git config --global core.hooksPath "$work/machine-hooks"
before=$(cat "$GIT_CONFIG_GLOBAL")
clone machine
expect pass "a machine-wide hooks directory" "$check"
git -C "$clone_dir" config core.hooksPath "$clone_dir/.husky/_"
expect fail "a stale local path hiding the machine-wide one" "$check"
expect pass "repairing that" "$check" --install
if [ "$(cat "$GIT_CONFIG_GLOBAL")" != "$before" ]; then
    echo "git hooks: --install changed the global configuration"
    failed=1
fi

[ "$failed" -ne 0 ] || echo "git hooks: OK"
exit "$failed"
