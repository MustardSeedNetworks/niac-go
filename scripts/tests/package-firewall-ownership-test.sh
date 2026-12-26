#!/usr/bin/env bash

set -euo pipefail

REPO_ROOT=$(git rev-parse --show-toplevel)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT

STATE="$TEST_ROOT/var/lib/niac"
PACKAGE_STATE="$TEST_ROOT/var/lib/niac-package"
CONFIG="$TEST_ROOT/etc/niac"
LOGS="$TEST_ROOT/var/log/niac"

mkdir -p "$TEST_ROOT/bin" "$TEST_ROOT/usr/bin" "$STATE" "$PACKAGE_STATE" "$CONFIG" "$LOGS"
touch "$TEST_ROOT/usr/bin/niac"

# Copies a package script to $2 with every path of the host moved under TEST_ROOT.
# A path or a PATH of the host that is left would act on this machine, so the test
# stops before it runs such a script. /dev and /proc are only read.
prepare_script() {
  sed -E "s#(^|[^[:alnum:]_.}*])/(etc|run|usr|var)/#\\1$TEST_ROOT/\\2/#g" "$1" >"$2"
  if sed -e 1d -e "s#$TEST_ROOT/##g" "$2" |
    grep -En '(^|[^[:alnum:]_.}*])/(bin|boot|etc|home|lib|media|mnt|opt|root|run|sbin|srv|sys|tmp|usr|var)([^[:alnum:]_]|$)|(^|[^[:alnum:]_])PATH=' >&2; then
    echo "$1 would reach this host, so it was not run" >&2
    return 1
  fi
}
prepare_script "$REPO_ROOT/deploy/nfpm/postinstall.sh" "$TEST_ROOT/postinstall.sh"
mkdir -p "$TEST_ROOT/run" "$TEST_ROOT/usr/share/niac"
prepare_script "$REPO_ROOT/deploy/nfpm/service-units.sh" "$TEST_ROOT/usr/share/niac/service-units.sh"
prepare_script "$REPO_ROOT/deploy/nfpm/postremove.sh" "$TEST_ROOT/postremove.sh"

cat >"$TEST_ROOT/bin/firewall-stub" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

command_name=$(basename "$0")
case "$command_name" in
  setcap | userdel | groupdel | chown | sleep | journalctl)
    exit 0
    ;;
  getent)
    exit 1
    ;;
  systemctl)
    case "$*" in
      is-active*niac.service) [ "${TEST_SERVICE:-gone}" = "up" ] ;;
      is-active*) [ "${TEST_MANAGER:-none}" = "firewalld" ] ;;
    esac
    exit 0
    ;;
  ufw)
    case "${1:-}" in
      status)
        if [ "${TEST_MANAGER:-none}" = "ufw" ]; then
          echo "Status: active"
          [ ! -f "$TEST_ROOT/ufw-rule" ] || echo "8445/tcp ALLOW Anywhere"
        else
          echo "Status: inactive"
        fi
        ;;
      allow)
        touch "$TEST_ROOT/ufw-rule"
        ;;
      delete)
        [ "${TEST_DELETE_FAIL:-0}" != "1" ] || exit 1
        rm -f "$TEST_ROOT/ufw-rule"
        ;;
    esac
    ;;
  firewall-cmd)
    case "$*" in
      *--query-port=8445/tcp*) [ -f "$TEST_ROOT/firewalld-rule" ] ;;
      *--add-port=8445/tcp*) touch "$TEST_ROOT/firewalld-rule" ;;
      *--remove-port=8445/tcp*) rm -f "$TEST_ROOT/firewalld-rule" ;;
    esac
    ;;
  firewall-offline-cmd)
    case "$*" in
      *--remove-port=8445/tcp*) rm -f "$TEST_ROOT/firewalld-rule" ;;
    esac
    ;;
esac
EOF

for command_name in setcap chown systemctl ufw firewall-cmd firewall-offline-cmd getent userdel groupdel sleep journalctl; do
  cp "$TEST_ROOT/bin/firewall-stub" "$TEST_ROOT/bin/$command_name"
done
chmod +x "$TEST_ROOT/bin/"* "$TEST_ROOT/postinstall.sh" "$TEST_ROOT/postremove.sh"

run_script() {
  env TEST_ROOT="$TEST_ROOT" TEST_MANAGER="$1" TEST_DELETE_FAIL="${TEST_DELETE_FAIL:-0}" \
    NIAC_OPEN_FIREWALL="${2:-0}" TEST_SERVICE="${TEST_SERVICE:-gone}" \
    PATH="$TEST_ROOT/bin:$PATH" "$3" "${4:-}"
}

# An operator-owned UFW rule must never receive a package marker or be purged.
touch "$TEST_ROOT/ufw-rule"
run_script ufw 1 "$TEST_ROOT/postinstall.sh"
test ! -e "$PACKAGE_STATE/firewall-ufw-owned"
run_script ufw 0 "$TEST_ROOT/postremove.sh" purge
test -e "$TEST_ROOT/ufw-rule"

# A package-created UFW rule survives ordinary removal and is deleted on purge.
rm -f "$TEST_ROOT/ufw-rule"
mkdir -p "$STATE"
run_script ufw 1 "$TEST_ROOT/postinstall.sh"
test -e "$TEST_ROOT/ufw-rule"
test -e "$PACKAGE_STATE/firewall-ufw-owned"
run_script ufw 0 "$TEST_ROOT/postremove.sh" remove
test -e "$TEST_ROOT/ufw-rule"
run_script ufw 0 "$TEST_ROOT/postremove.sh" purge
test ! -e "$TEST_ROOT/ufw-rule"

# Failed deletion retains ownership so a later purge can retry it.
mkdir -p "$STATE" "$PACKAGE_STATE"
touch "$TEST_ROOT/ufw-rule" "$PACKAGE_STATE/firewall-ufw-owned"
TEST_DELETE_FAIL=1 run_script ufw 0 "$TEST_ROOT/postremove.sh" purge
test -e "$TEST_ROOT/ufw-rule"
test -e "$PACKAGE_STATE/firewall-ufw-owned"
run_script ufw 0 "$TEST_ROOT/postremove.sh" purge
test ! -e "$TEST_ROOT/ufw-rule"
test ! -e "$PACKAGE_STATE/firewall-ufw-owned"

# Firewalld follows the same ownership contract.
mkdir -p "$STATE"
touch "$TEST_ROOT/firewalld-rule"
run_script firewalld 1 "$TEST_ROOT/postinstall.sh"
test ! -e "$PACKAGE_STATE/firewall-firewalld-owned"
run_script firewalld 0 "$TEST_ROOT/postremove.sh" purge
test -e "$TEST_ROOT/firewalld-rule"

rm -f "$TEST_ROOT/firewalld-rule"
mkdir -p "$STATE"
run_script firewalld 1 "$TEST_ROOT/postinstall.sh"
test -e "$PACKAGE_STATE/firewall-firewalld-owned"
run_script firewalld 0 "$TEST_ROOT/postremove.sh" purge
test ! -e "$TEST_ROOT/firewalld-rule"

# A package-created permanent rule is also deleted while firewalld is stopped.
mkdir -p "$PACKAGE_STATE"
touch "$TEST_ROOT/firewalld-rule" "$PACKAGE_STATE/firewall-firewalld-owned"
run_script none 0 "$TEST_ROOT/postremove.sh" purge
test ! -e "$TEST_ROOT/firewalld-rule"

# An rpm removal (0) deletes the package's rule but keeps the data, the
# settings and the logs, and so does an rpm upgrade (1), which says nothing.
mkdir -p "$STATE" "$CONFIG" "$LOGS" "$PACKAGE_STATE"
touch "$STATE/keep" "$CONFIG/keep" "$LOGS/keep"
touch "$TEST_ROOT/ufw-rule" "$PACKAGE_STATE/firewall-ufw-owned"
test -z "$(run_script ufw 0 "$TEST_ROOT/postremove.sh" 1)"
test -e "$TEST_ROOT/ufw-rule"
REMOVED=$(run_script ufw 0 "$TEST_ROOT/postremove.sh" 0)
grep -q "kept in $STATE" <<<"$REMOVED"
test ! -e "$TEST_ROOT/ufw-rule"
test -e "$STATE/keep"
test -e "$CONFIG/keep"
test -e "$LOGS/keep"
run_script none 0 "$TEST_ROOT/postremove.sh" purge
test ! -e "$STATE"
test ! -e "$CONFIG"
test ! -e "$LOGS"

# Hosts without an active supported firewall create no ownership state.
mkdir -p "$STATE"
run_script none 1 "$TEST_ROOT/postinstall.sh"
test ! -e "$PACKAGE_STATE/firewall-ufw-owned"
test ! -e "$PACKAGE_STATE/firewall-firewalld-owned"

# The attachment policy file is created on first install with the permissions
# the daemon's trust check requires, and an upgrade never overwrites it.
policy="$CONFIG/attachment-policy.conf"
mkdir -p "$CONFIG"
rm -f "$policy"
run_script none 0 "$TEST_ROOT/postinstall.sh"
test -f "$policy"
test "$(stat -c %a "$policy" 2>/dev/null || stat -f %Lp "$policy")" = "644"
echo "eth0=direct" >>"$policy"
run_script none 0 "$TEST_ROOT/postinstall.sh"
grep -qx "eth0=direct" "$policy"

# The end of the script says where to sign in, or that the service has stopped. Without
# systemd nothing runs the service, so nothing is said to have stopped.
ends_with() {
  TEST_SERVICE="$1" run_script none 0 "$TEST_ROOT/postinstall.sh" >"$TEST_ROOT/said"
  test "$(grep -oE 'The niac service is not running|Web interface: https|systemd does not run here' "$TEST_ROOT/said")" = "$2"
}
ends_with gone "systemd does not run here"
mkdir -p "$TEST_ROOT/run/systemd/system"
ends_with up "Web interface: https"
ends_with gone "The niac service is not running"

echo "package firewall ownership regression tests passed"
