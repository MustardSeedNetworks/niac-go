#!/usr/bin/env bash
# The package's preremove script shows what `niac install-ca --uninstall` says
# and goes on with the removal when that fails. It runs here against a stand-in
# for niac and systemctl, so it touches nothing on this computer.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cat >"$work/niac" <<'STUB'
#!/bin/sh
[ "$1" = install-ca ] || exit 0
echo "Still trusted: SHA-256 AA"
echo "a reason" >&2
exit "$TRUST_STATUS"
STUB
cat >"$work/systemctl" <<'STUB'
#!/bin/sh
echo "$*" >>"$CALLS"
[ "$1" != is-active ] || [ "$3" = niac.service ]
STUB
chmod +x "$work/niac" "$work/systemctl"
sed "s#/usr/bin/niac#$work/niac#g" "$root/deploy/nfpm/preremove.sh" >"$work/preremove.sh"

fail() {
    echo "FAIL: $1" >&2
    exit 1
}

for status in 0 1; do
    : >"$work/calls"
    CALLS="$work/calls" TRUST_STATUS=$status PATH="$work:$PATH" sh "$work/preremove.sh" remove >"$work/said" 2>&1 ||
        fail "install-ca exited $status and the removal stopped"
    grep -q "Still trusted: SHA-256 AA" "$work/said" || fail "the line about another certificate is hidden"
    grep -q "a reason" "$work/said" || fail "the reason of a failure is hidden"
    grep -q "^stop niac.service$" "$work/calls" || fail "install-ca exited $status and the service was not stopped"
    warned=0
    grep -q "^NIAC's certificate may still be in the system trust store" "$work/said" && warned=1
    [ "$warned" -eq "$status" ] || fail "install-ca exited $status, warned = $warned"
done
echo "preremove shows what install-ca says and goes on when it fails"
