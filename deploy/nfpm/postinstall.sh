#!/bin/sh
set -e

# dpkg calls this when preremove.sh refused the removal. Nothing was stopped,
# and starting the service again would run it on a half-finished update.
if [ "${1:-}" = abort-remove ]; then
    exit 0
fi

BINARY=/usr/bin/niac

# dpkg passes "configure" and, on a fresh install, no previous version; rpm
# passes 1 on a fresh install and 2 or more on an upgrade.
fresh_install=no
case "${1:-}" in
    configure) [ -z "${2:-}" ] && fresh_install=yes ;;
    1) fresh_install=yes ;;
esac

# The .deb asks at install whether to install updates automatically
# (debconf-config.sh, docs/adr/0012-in-place-update.md); whether NIAC looks
# for them at all is asked by first-run setup. A choice already saved from Settings or
# the CLI wins, in either data directory the service may use. Load the
# confmodule before anything is echoed: until db_stop, stdout is the debconf
# protocol.
# The data directories belong to the niac account, so this root script never
# writes into them itself: `niac update` writes through a root-confined open
# that follows no link, and a link in place of either directory means hands off.
updates=unsaved
for f in /var/lib/niac/update.json /var/lib/niac/.niac/update.json; do
    if [ -e "$f" ] || [ -L "$f" ]; then
        updates=saved
    fi
done
if [ -L /var/lib/niac ] || [ -L /var/lib/niac/.niac ]; then
    updates=saved
fi
if [ "${1:-}" = configure ] && [ -e /usr/share/debconf/confmodule ]; then
    . /usr/share/debconf/confmodule
    answer=false
    if db_get niac/automatic-updates; then
        answer="$RET"
    fi
    db_stop
    if [ "$answer" = true ] && [ "$updates" = unsaved ]; then
        if "$BINARY" update --mode automatic >/dev/null; then
            updates=automatic
        else
            echo "warning: could not turn automatic updates on; choose them in the web UI under Settings."
        fi
    fi
fi

if command -v setcap >/dev/null 2>&1; then
    setcap 'cap_net_raw,cap_net_admin=+ep' "$BINARY" || \
        echo "warning: could not set capabilities on $BINARY"
else
    echo "warning: setcap not found; install libcap/libcap2-bin for non-root operation"
fi

# NetworkManager reads 90-niac.conf, installed with this package, on a reload.
if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet NetworkManager 2>/dev/null; then
    systemctl reload NetworkManager || \
        echo "warning: reload NetworkManager before you put a simulated access point on the air"
fi
# systemd-networkd reads 05-niac.network the same way.
if command -v networkctl >/dev/null 2>&1 && systemctl is-active --quiet systemd-networkd 2>/dev/null; then
    networkctl reload || \
        echo "warning: run networkctl reload before you put a simulated access point on the air"
fi

PORT=8445
POLICY_FILE=/etc/niac/attachment-policy.conf
PACKAGE_STATE_DIR=/var/lib/niac-package
UFW_MARKER="$PACKAGE_STATE_DIR/firewall-ufw-owned"
FIREWALLD_MARKER="$PACKAGE_STATE_DIR/firewall-firewalld-owned"

record_firewall_ownership() {
    mkdir -p "$PACKAGE_STATE_DIR"
    chmod 0700 "$PACKAGE_STATE_DIR"
    touch "$1"
}

open_firewall() {
    opened=""
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
        if ! ufw status 2>/dev/null | grep -Eq "^${PORT}/tcp[[:space:]]+ALLOW" && \
            ufw allow ${PORT}/tcp comment 'NIAC WebUI HTTPS' >/dev/null 2>&1; then
            record_firewall_ownership "$UFW_MARKER"
            opened="ufw"
        fi
    fi
    if command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
        if ! firewall-cmd --permanent --query-port=${PORT}/tcp >/dev/null 2>&1; then
            if firewall-cmd --permanent --add-port=${PORT}/tcp >/dev/null 2>&1; then
                firewall-cmd --reload >/dev/null 2>&1 || true
                record_firewall_ownership "$FIREWALLD_MARKER"
                opened="${opened:+$opened, }firewalld"
            fi
        fi
    fi
    if [ -n "$opened" ]; then
        echo "Opened TCP ${PORT} on: $opened (NIAC_OPEN_FIREWALL set)"
    fi
}

# The active firewall, if any, for the note that the port is not open.
active_firewall() {
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
        echo "ufw"
    elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
        echo "firewalld"
    fi
}

# Network exposure is the operator's choice. We do NOT open the firewall by
# default; set NIAC_OPEN_FIREWALL=1 to opt in (e.g. automated provisioning).
case "${NIAC_OPEN_FIREWALL:-0}" in
    1 | true | yes | TRUE | YES) open_firewall ;;
esac

# The operator's attachment policy file: created once (by root, so root-owned) and
# readable by the niac service account, and never touched again so an upgrade keeps what
# the operator approved. The daemon ignores it unless only root can write it.
create_attachment_policy() {
    config_dir=$(dirname "$POLICY_FILE")
    mkdir -p "$config_dir"
    # Root owns the directory so the service account can read the policy but
    # not replace or remove it.
    chown root:niac "$config_dir"
    chmod 0750 "$config_dir"
    if [ -e "$POLICY_FILE" ]; then
        return 0
    fi
    (
        umask 022
        cat >"$POLICY_FILE" <<'POLICY'
# Physical attachments the NIAC daemon approves, one INTERFACE=MODE per line
# (direct, access:VLAN or trunk:VLAN,...). Manage it in the web UI under
# Settings > Interfaces, or with: niac attachment-policy
POLICY
    )
    chmod 0644 "$POLICY_FILE"
}
create_attachment_policy

SERVICE=niac
# shellcheck source=deploy/nfpm/service-units.sh
. /usr/share/niac/service-units.sh
# Where systemd does not run, such as in a system image that is being built, the units are
# enabled for the first boot and nothing is started.
state=no-systemd
if command -v systemctl >/dev/null 2>&1; then
    now=
    if [ -d /run/systemd/system ]; then
        now=--now
        systemctl daemon-reload || true
    fi
    # Missing on dpkg only, if it finishes an upgrade after a restart.
    [ -z "${2:-}" ] || note_again niac.service niac-update.timer niac-update.path niac-update-boot.timer niac-attachment-approve.socket
    [ -z "$now" ] || state=$(service_state)
    # The root helper records an administrator's interface approval for the
    # daemon, which runs as niac (docs/adr/0011-root-approval-helper.md).
    keep_unit niac-attachment-approve.socket enable ${now:+--now} ||
        echo "warning: could not start niac-attachment-approve.socket; interface approval in the web UI needs it"
    keep_unit niac.service enable || true
    # The update triggers exit before any network call unless an install is
    # due, so a first install enables them: Settings then needs no root.
    keep_unit niac-update.timer enable ${now:+--now} ||
        echo "warning: could not enable niac-update.timer; automatic updates do not run without it"
    # The service starts this one. enable only adds links; reenable makes them match
    # the [Install] section of the unit installed now.
    keep_unit niac-update.path reenable ||
        echo "warning: could not enable niac-update.path; Install in Settings waits for it"
    # Finishes an update that was cut off. It runs at once when it is started, so
    # that comes last.
    keep_unit niac-update-boot.timer enable || true
    if [ "$state" = start ] && systemctl is-active --quiet niac.service 2>/dev/null; then
        systemctl stop niac.service || true
    fi
    # The service creates its setup-code directory afresh, under its own
    # account, when it starts: this repairs one an earlier manual run left
    # with the wrong owner.
    [ "$state" = masked ] || [ "$state" = no-systemd ] || "$BINARY" setup reset >/dev/null || true
    [ "$state" != start ] || systemctl start niac.service || true
    restart_timer niac-update-boot.timer
fi

# `systemctl start` returns before the service can refuse to run, so watch it for
# a moment before saying where to sign in.
running=yes
if [ "$state" = start ]; then
    tries=0
    while [ "$running" = yes ] && [ "$tries" -lt 5 ]; do
        sleep 1
        systemctl is-active --quiet niac.service || running=no
        tries=$((tries + 1))
    done
fi

cat <<'EOF'

==========================================
  NIAC installed successfully
==========================================

EOF

# The first-run link carries the one-time setup code, which only root and the
# niac account can read, so the operator never has to. Once the account exists
# there is nothing to set up: point at the sign-in page instead.
status=0
if [ "$state" != start ]; then
    status="$state"
elif [ "$running" = yes ]; then
    link=$("$BINARY" setup link --wait 30s 2>/dev/null) || status=$?
else
    status=failed
fi
case "$status" in
    stopped | masked) say_state "$status" ;;
    no-systemd)
        echo "systemd does not run here, so the niac service was not started."
        if systemctl is-enabled --quiet niac.service 2>/dev/null; then
            echo "It starts when this system boots. Then open https://localhost:8445 on it;"
            echo "the setup page explains how to finish setup."
        fi
        ;;
    failed)
        echo "The niac service is not running. The end of its log:"
        journalctl --unit=niac.service --lines=4 --output=cat --no-pager 2>/dev/null || true
        echo ""
        echo "Put right what it names, then run: sudo systemctl start niac"
        ;;
    0)
        echo "Finish setup in your browser (the link works once, for 15 minutes):"
        echo "  $link"
        echo "From another computer, use this host's name or address in place of localhost."
        ;;
    3) echo "Sign in at https://localhost:8445" ;;
    *)
        echo "Web interface: https://localhost:8445"
        echo "The setup page explains how to finish setup once the niac service is running."
        ;;
esac
cat <<'EOF'

Browser warns the connection is not private? In the web UI open
Settings > Daemon > Trust this certificate (or the link under the sign-in
form) on the computer you browse from, and install the download there.

Logs: journalctl -u niac -f    Restart: web UI, Settings > Daemon > Restart NIAC

EOF

case "$updates" in
    automatic)
        echo "Updates are automatic: NIAC checks every 6 hours and installs new releases daily."
        echo "  Change this in the web UI under Settings."
        echo ""
        ;;
    unsaved)
        if [ "$fresh_install" = yes ]; then
            echo "First-run setup asks whether NIAC looks for updates; nothing is requested"
            echo "before then. Change it later in the web UI under Settings."
            echo ""
        fi
        ;;
esac

# When we did not open the firewall, tell the operator how (only if one is active).
case "${NIAC_OPEN_FIREWALL:-0}" in
    1 | true | yes | TRUE | YES) : ;;
    *)
        firewall=$(active_firewall)
        if [ -n "$firewall" ]; then
            echo "$firewall is active and TCP ${PORT} is NOT open to the network. To reach the"
            echo "web interface from another computer, allow TCP ${PORT} in $firewall, or"
            echo "reinstall with NIAC_OPEN_FIREWALL=1 to open it automatically."
            echo ""
        fi
        ;;
esac

rm -f "$NOTE"

exit 0
