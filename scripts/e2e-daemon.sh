#!/bin/sh
#
# Run the niac daemon the CI E2E suite and the phone-width gate test against,
# listening on 127.0.0.1:PORT. Stays in the foreground (it execs niac), so a
# caller backgrounds it and owns its lifetime.
#
#   scripts/e2e-daemon.sh PORT [DATA_ROOT]
#
# DATA_ROOT, when given, is where the daemon keeps its data (it must not
# exist yet, or be empty), so a caller can read the setup code from
# DATA_ROOT/auth-setup/setup-code; ui/e2e/phone-width-sign-in.ts does.
#
# NIAC_E2E_DRY_RUN_SIMULATION runs simulations against the synthetic
# e2e-dry-run0 interface without binding a real capture engine, and
# --attachment-policy is what lets an authoring spec reach *start*: a binding
# with no approving policy fails preflight with attachment_policy_denied, by
# design. ui/playwright.config.ts starts the same daemon for a local run and
# must keep the same flags, or specs pass locally and fail in CI.
#
# The certificate directory is a fresh temporary one, not the default
# ./certs: the daemon refuses a directory whose ancestors belong to another
# account, and a CI container runs as a different user than owns its workspace.
set -eu

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  printf 'usage: %s PORT [DATA_ROOT]\n' "$0" >&2
  exit 2
fi
repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cert_dir=$(mktemp -d)
# A private data root for the same reason: the daemon keeps its credential
# store under the data directory and refuses one whose ancestors belong to
# another account, which a CI container's $HOME does. It also holds the admin
# API token the browser suites present (ui/e2e/helpers/auth.ts).
if [ "$#" -eq 2 ]; then
  data_root=$2
  mkdir -p "$data_root"
  chmod 700 "$data_root"
else
  data_root=$(mktemp -d)
fi
# The SHA-256 of niac-e2e-admin-token.
printf '%s' '{"format":1,"tokens":[{"name":"e2e","sha256":"772876ab72fd8b70ccfb50ad310d740d86e2b88f62e970d82c1c277dae56bc69","scope":"admin"}]}' >"$data_root/tokens.json"
chmod 600 "$data_root/tokens.json"

NIAC_E2E_DRY_RUN_SIMULATION=1 \
  NIAC_LIBRARY_ROOT="$data_root/library" NIAC_CONFIGS_DIR="$data_root/configs" \
  exec "$repo_dir/niac" daemon --listen "127.0.0.1:$1" \
  --cert-dir "$cert_dir" \
  --attachment-policy e2e-dry-run0=access:200 \
  --token-file "$data_root/tokens.json"
