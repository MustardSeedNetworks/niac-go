#!/bin/sh
set -e

BINARY=/usr/bin/niac

# dpkg passes "configure" and, on a fresh install, no previous version; rpm
# passes 1 on a fresh install and 2 or more on an upgrade.
fresh_install=no
case "${1:-}" in
    configure) [ -z "${2:-}" ] && fresh_install=yes ;;
    1) fresh_install=yes ;;
esac

# The .deb asks at install whether to turn updates on (debconf-config.sh,
# docs/adr/0012-in-place-update.md). A choice already saved from Settings or
# the CLI wins, in either data directory the service may use. Load the
# confmodule before anything is echoed: until db_stop, stdout is the debconf
# protocol.
# The data directories belong to the niac account, so this root script never
# writes into them itself: `niac update` writes through a root-confined open
# that follows no link, and a link in place of either directory means hands off.
updates=off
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
    if [ "$answer" = true ] && [ "$updates" = off ]; then
        if "$BINARY" update --check on --automatic on >/dev/null; then
            updates=on
        else
            echo "warning: could not turn updates on; run: sudo niac update --check on --automatic on"
        fi
    fi
fi

if command -v setcap >/dev/null 2>&1; then
    setcap 'cap_net_raw,cap_net_admin=+ep' "$BINARY" || \
        echo "warning: could not set capabilities on $BINARY"
else
    echo "warning: setcap not found; install libcap/libcap2-bin for non-root operation"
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

firewall_hint() {
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
        echo "  sudo ufw allow ${PORT}/tcp"
    elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
        echo "  sudo firewall-cmd --permanent --add-port=${PORT}/tcp && sudo firewall-cmd --reload"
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
    # not replace or remove it; earlier releases made it niac:niac.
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

if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
    # The root helper records an administrator's interface approval for the
    # daemon, which runs as niac (docs/adr/0011-root-approval-helper.md).
    systemctl enable --now niac-attachment-approve.socket >/dev/null 2>&1 ||
        echo "warning: could not start niac-attachment-approve.socket; approve interfaces with sudo niac attachment-policy add"
    systemctl enable niac.service >/dev/null 2>&1 || true
    # The update triggers exit before any network call until an operator turns
    # updates on, so they are always enabled: Settings then needs no root.
    systemctl enable --now niac-update.timer niac-update.path >/dev/null 2>&1 ||
        echo "warning: could not enable the update triggers; Install in Settings waits for: sudo systemctl enable --now niac-update.path"
    if systemctl is-active --quiet niac.service 2>/dev/null; then
        systemctl restart niac.service || true
    else
        systemctl start niac.service || true
    fi
fi

cat <<'EOF'

==========================================
  NIAC installed successfully
==========================================

Web interface: https://localhost:8445

First sign-in: the setup page asks for a one-time code. It is in
  <data dir>/auth-setup/setup-code
where <data dir> is /var/lib/niac/.niac (or /var/lib/niac once
/var/lib/niac/library exists); the setup page shows the command that prints
it. Or create the account without a browser, with the service stopped:
  sudo -u niac niac setup --data-dir /var/lib/niac/.niac --generate-password

Browser warns the connection is not private? In the web UI open
Settings > Daemon > Trust this certificate (or the link under the sign-in
form) on the computer you browse from, and install the download there.

Commands:
  View logs:  journalctl -u niac -f
  Restart:    web UI, Settings > Daemon > Restart NIAC (no sudo)
  Status:     sudo systemctl status niac
  Stop:       sudo systemctl stop niac

EOF

case "$updates" in
    on)
        echo "Updates are on: NIAC checks every 6 hours and installs new releases daily."
        echo "  Turn them off in Settings or with: sudo niac update --check off"
        echo ""
        ;;
    off)
        if [ "$fresh_install" = yes ]; then
            echo "Updates are off: NIAC makes no update request. To check for new releases"
            echo "(and show them in Settings), or also install them automatically:"
            echo "  sudo niac update --check on"
            echo "  sudo niac update --check on --automatic on"
            echo ""
        fi
        ;;
esac

# When we did not open the firewall, tell the operator how (only if one is active).
case "${NIAC_OPEN_FIREWALL:-0}" in
    1 | true | yes | TRUE | YES) : ;;
    *)
        hint=$(firewall_hint)
        if [ -n "$hint" ]; then
            echo "An active firewall was detected; TCP ${PORT} is NOT open to the network."
            echo "To allow remote access to the web interface, run:"
            echo "$hint"
            echo "(or re-install with NIAC_OPEN_FIREWALL=1 to open it automatically)"
            echo ""
        fi
        ;;
esac

exit 0
