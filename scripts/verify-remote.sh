#!/bin/sh
# scripts/verify-remote.sh HOST
#
# make verify-remote: copy this worktree to HOST and run the race shards and
# the browser E2E suite there. The copy lives in ~/.cache/niac-verify/<worktree>
# on HOST and is reused, so a second run sends only what changed. .git stays
# behind, so the binary reports the Makefile's fallback version.
set -eu

host=${1:?usage: verify-remote.sh HOST}
root=$(git rev-parse --show-toplevel)
dest=.cache/niac-verify/$(basename "$root")

ssh "$host" mkdir -p "$dest"
rsync -az --delete \
  --exclude .git --exclude node_modules --exclude /niac \
  --exclude /ui/playwright-report --exclude /ui/test-results \
  "$root/" "$host:$dest/"
ssh "$host" sh -s -- "$dest" <<'EOF'
set -eu
cd "$1"
# The shared checks look for the top of a repository.
[ -d .git ] || git init -q
make test-race
(cd ui && npm ci)
make test-e2e
EOF
