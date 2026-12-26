#!/usr/bin/env bash
# The root approval helper under real systemd (ADR 0011): install the units,
# then talk to the socket the way the daemon does and check what landed in
# /etc/niac/attachment-policy.conf.
#
#   1. The units pass systemd-analyze verify.
#   2. The niac account adds an approval for a real interface; the file is
#      root-owned 0644 and /etc/niac is root:niac 0750.
#   3. The same approval again writes nothing.
#   4. A missing interface, a malformed line, a line without a verb, an
#      oversize request and a contradiction are refused and leave the file
#      alone.
#   5. The niac account changes, replaces and removes an approval; a change
#      across interfaces and a removal of nothing are refused.
#   6. root (any account but niac) is refused by the helper, and an account
#      outside the niac group cannot connect at all.
#   7. A client under niac.service's own sandbox (ProtectSystem=strict,
#      NoNewPrivileges) can reach the socket.
#   8. The helper journals each request with the peer's uid.
#   9. A one-shot run by root on the service's data is refused, and the command
#      the refusal names runs a session on a real interface.
#
# Usage: scripts/tests/approval-helper-systemd-test.sh <path-to-built-niac>
# Requires: Linux with systemd as PID 1, passwordless sudo, python3. It
# installs into /usr/bin and /etc/systemd/system and creates the niac
# account, so run it on a throwaway host (the CI runner).
set -euo pipefail

BINARY=${1:?usage: $0 <path-to-built-niac>}
REPO_ROOT=$(git rev-parse --show-toplevel)
SOCKET=/run/niac-attachment-approve.sock
POLICY=/etc/niac/attachment-policy.conf
IFACE=niacappr0
OUTSIDER=niac-outsider

die() {
	printf 'FAIL %s\n' "$1" >&2
	sudo journalctl -u 'niac-attachment-approve*' -n 40 --no-pager >&2 || true
	exit 1
}
pass() { printf 'PASS %s\n' "$1"; }

cleanup() {
	sudo ip link del "$IFACE" 2>/dev/null || true
}
trap cleanup EXIT

# ask USER LINE prints the helper's JSON reply, or the connect error.
ask() {
	local who=$1 line=$2
	sudo -u "$who" python3 - "$SOCKET" "$line" <<'PY'
import socket, sys
path, line = sys.argv[1], sys.argv[2]
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
try:
    s.connect(path)
except OSError as e:
    print("connect-error:" + e.__class__.__name__)
    sys.exit(0)
s.sendall(line.encode() + b"\n")
s.shutdown(socket.SHUT_WR)
print(s.makefile().readline().strip())
PY
}

expect_outcome() {
	local who=$1 line=$2 want=$3 got
	got=$(ask "$who" "$line")
	case "$got" in
	*"\"outcome\":\"$want\""*) pass "$who: ${line:0:40} -> $want" ;;
	*) die "$who: ${line:0:40}: want outcome $want, got $got" ;;
	esac
}

policy_body() { sudo grep -v '^#' "$POLICY" | sed '/^$/d'; }

step_install() {
	sudo install -m 0755 "$BINARY" /usr/bin/niac
	sudo setcap 'cap_net_raw,cap_net_admin=+ep' /usr/bin/niac
	sudo sh "$REPO_ROOT/deploy/nfpm/preinstall.sh"
	id "$OUTSIDER" >/dev/null 2>&1 || sudo useradd --system --no-create-home "$OUTSIDER"
	sudo install -d -o niac -g niac -m 0750 /var/lib/niac /var/log/niac
	# An older install's niac:niac directory, which postinstall must correct.
	sudo install -d -o niac -g niac -m 0750 /etc/niac
	for unit in niac.service niac-attachment-approve.socket niac-attachment-approve@.service; do
		sudo install -m 0644 "$REPO_ROOT/deploy/systemd/$unit" "/etc/systemd/system/$unit"
	done
	sudo systemd-analyze verify /etc/systemd/system/niac-attachment-approve.socket \
		/etc/systemd/system/niac-attachment-approve@.service /etc/systemd/system/niac.service ||
		die "systemd-analyze verify"
	pass "units verify"
	# The postinstall step that owns /etc/niac and the policy file, without
	# starting the daemon, which this test does not need.
	sudo sh -c "$(sed -n '/^POLICY_FILE=/p; /^create_attachment_policy()/,/^}/p' \
		"$REPO_ROOT/deploy/nfpm/postinstall.sh"); create_attachment_policy"
	sudo systemctl daemon-reload
	sudo systemctl enable --now niac-attachment-approve.socket
	[ "$(stat -c '%U:%G %a' /etc/niac)" = "root:niac 750" ] || die "/etc/niac is $(stat -c '%U:%G %a' /etc/niac)"
	[ "$(stat -c '%U:%G %a' "$SOCKET")" = "root:niac 660" ] || die "socket is $(stat -c '%U:%G %a' "$SOCKET")"
	pass "/etc/niac root:niac 0750, socket root:niac 0660"
	sudo ip link add "$IFACE" type dummy
}

step_install

# The helper's bounding set keeps the binary's two file capabilities because
# exec fails without them (ADR 0011). If that ever stops being true, the
# unit should drop to an empty set.
if sudo systemd-run --quiet --wait --pipe -p CapabilityBoundingSet= /usr/bin/niac version >/dev/null 2>&1; then
	die "niac execs with an empty bounding set; set CapabilityBoundingSet= in niac-attachment-approve@.service"
fi
sudo systemd-run --quiet --wait --pipe -p 'CapabilityBoundingSet=CAP_NET_RAW CAP_NET_ADMIN' \
	/usr/bin/niac version >/dev/null || die "niac does not exec with the helper's bounding set"
pass "niac cannot exec with an empty bounding set, so the helper keeps CAP_NET_RAW CAP_NET_ADMIN"

expect_outcome niac "add $IFACE=access:200" added
[ "$(sudo stat -c '%U:%G %a' "$POLICY")" = "root:root 644" ] || die "policy file is $(sudo stat -c '%U:%G %a' "$POLICY")"
[ "$(policy_body)" = "$IFACE=access:200" ] || die "policy file holds: $(policy_body)"
pass "policy file root:root 0644 holding the approval"

expect_outcome niac "add $IFACE=access:200" present
expect_outcome niac "add $IFACE=trunk:300,301" added
expect_outcome niac "add $IFACE=direct" conflict
expect_outcome niac "add nosuchif0=direct" interface_not_found
expect_outcome niac "add ../../etc/shadow=direct" interface_not_found
expect_outcome niac "add $IFACE=access:0200" invalid
expect_outcome niac "add $IFACE=bridge" invalid
expect_outcome niac "$IFACE=access:201" invalid
expect_outcome niac "$(head -c 40000 /dev/zero | tr '\0' a)" invalid
expect_outcome niac "change $IFACE=access:200 other0=access:200" invalid
expect_outcome niac "remove $IFACE=access:999" absent
expect_outcome niac "change $IFACE=access:200 $IFACE=access:200" invalid
expect_outcome niac "remove #$IFACE=access:200" invalid
expect_outcome root "add $IFACE=access:201" refused
expect_outcome root "remove $IFACE=access:200" refused
got=$(ask "$OUTSIDER" "add $IFACE=access:202")
[ "$got" = "connect-error:PermissionError" ] || die "outsider: want PermissionError, got $got"
pass "an account outside the niac group cannot connect"
[ "$(policy_body)" = "$(printf '%s\n%s' "$IFACE=access:200" "$IFACE=trunk:300,301")" ] ||
	die "refused requests changed the file: $(policy_body)"
pass "refused requests left the file alone"

expect_outcome niac "change $IFACE=access:200 $IFACE=access:210" changed
expect_outcome niac "remove $IFACE=trunk:300,301" removed
[ "$(policy_body)" = "$IFACE=access:210" ] || die "after change and remove the file holds: $(policy_body)"
expect_outcome niac "replace $IFACE=direct" changed
[ "$(policy_body)" = "$IFACE=direct" ] || die "after replace the file holds: $(policy_body)"
[ "$(sudo stat -c '%U:%G %a' "$POLICY")" = "root:root 644" ] || die "edited policy file is $(sudo stat -c '%U:%G %a' "$POLICY")"
pass "change, remove and replace rewrite the root-owned file"

# The daemon's own sandbox: a read-only /run must still allow connect().
sudo ip link add "${IFACE}b" type dummy
trap 'cleanup; sudo ip link del "${IFACE}b" 2>/dev/null || true' EXIT
got=$(sudo systemd-run --quiet --wait --pipe --uid=niac --gid=niac \
	-p ProtectSystem=strict -p ProtectHome=yes -p PrivateTmp=yes -p NoNewPrivileges=yes \
	-p "ReadWritePaths=/var/lib/niac /var/log/niac" \
	python3 -c "
import socket
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s.connect('$SOCKET')
s.sendall(b'add ${IFACE}b=direct\n')
s.shutdown(socket.SHUT_WR)
print(s.makefile().readline().strip())
" 2>&1) || die "sandboxed client: $got"
case "$got" in
*'"outcome":"added"'*) pass "a client in niac.service's sandbox records through the socket" ;;
*) die "sandboxed client: $got" ;;
esac

journal=$(sudo journalctl -u 'niac-attachment-approve@*' --no-pager -o cat)
case "$journal" in
*"Attachment policy request \"add $IFACE=access:200\" from uid $(id -u niac)"*) ;;
*) die "the helper did not journal the request with the peer uid" ;;
esac
pass "the helper journals each request with the peer uid"

# niac daemon --once keeps its account (ADR 0014). The packages set the same file
# capabilities as step_install, so the niac account opens the interface itself.
sudo ip link set "$IFACE" up
sudo install -d -o niac -g niac -m 0750 /var/lib/niac/library
once=(niac daemon --once "$IFACE" basic-network --duration 2s)
if refusal=$(sudo "${once[@]}" 2>&1); then
	die "root ran a session on the service's data: $refusal"
fi
case "$refusal" in
*"\`sudo -u niac ${once[*]}\`"*) pass "root's run on the service's data is refused" ;;
*) die "the refusal names no command: $refusal" ;;
esac
[ -z "$(sudo find /var/lib/niac -user root)" ] || die "root left $(sudo find /var/lib/niac -user root)"
summary=$(sudo -u niac "${once[@]}") || die "the niac account's run failed: $summary"
[ "$(python3 -c 'import json, sys; print(json.load(sys.stdin)["stoppedBy"])' <<<"$summary")" = duration ] ||
	die "the niac account's run: $summary"
pass "the command it names runs a session on $IFACE"

# As deploy/nfpm/preremove.sh does it.
sudo systemctl disable --now niac-attachment-approve.socket
if sudo test -e "$SOCKET"; then
	die "$SOCKET is left after the socket unit was stopped"
fi
pass "stopping the socket unit removes $SOCKET"

echo "approval helper systemd tests passed"
