#!/bin/sh
set -e

if ! getent group niac >/dev/null 2>&1; then
    groupadd --system niac
fi

if ! getent passwd niac >/dev/null 2>&1; then
    useradd --system \
        --gid niac \
        --home-dir /var/lib/niac \
        --no-create-home \
        --shell /usr/sbin/nologin \
        --comment "NIAC - Network In A Can" \
        niac
fi

# Notes how the operator has the units, for service-units.sh once the new files are
# there. A note that is left is from an installation that was cut off, and still counts.
# dpkg passes a word, rpm the number of versions that there will be.
NOTE=/run/niac.before-install
case "${1:-}" in
    1 | install) : >"$NOTE" ;;
    *)
        if [ ! -e "$NOTE" ]; then
            for unit in niac.service niac-update.timer niac-update.path niac-update-boot.timer niac-attachment-approve.socket; do
                [ -e "/usr/lib/systemd/system/$unit" ] || continue
                enabled=$(systemctl is-enabled "$unit" 2>/dev/null) || true
                active=$(systemctl is-active "$unit" 2>/dev/null) || true
                echo "$unit ${enabled:-unknown} ${active:-unknown}"
            done >"$NOTE"
        fi
        ;;
esac

exit 0
