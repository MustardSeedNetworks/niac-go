#!/bin/sh
set -e

# Stop the service only when the package is actually going away.
#
# RPM runs the OLD package's %preun *after* the NEW package's %post, so an
# unconditional stop here undid the install: postinstall enabled and started
# niac, this ran moments later and stopped and disabled it, and the upgrade
# finished with the service down and disabled. dpkg runs prerm before the new
# postinst, which is why the .deb was unaffected and only Fedora broke.
#
# The argument says which case this is. RPM passes the number of versions that
# will remain: 0 on removal, 1 or more during an upgrade. dpkg passes a word.
# postremove.sh already keys its own cleanup off the same convention.
case "${1:-}" in
    0 | remove | purge) ;;
    *) exit 0 ;;
esac

# Only the installed program can finish an update that was cut off, and without
# that the data may be no use to a later install. So this comes first, while
# everything still runs. The program says how to finish it, and how to remove
# NIAC all the same. It exits 3 only for that: one that cannot answer could not
# finish the update either, so the removal goes ahead.
if [ -x /usr/bin/niac ]; then
    # No update may start between the answer and the removal.
    waiting=
    for unit in niac-update.timer niac-update.path niac-update-boot.timer; do
        if systemctl is-active --quiet "$unit" 2>/dev/null; then
            waiting="$waiting $unit"
            systemctl stop "$unit" || true
        fi
    done
    unfinished=0
    /usr/bin/niac update --unfinished || unfinished=$?
    if [ "$unfinished" -eq 3 ]; then
        for unit in $waiting; do
            systemctl start "$unit" || true
        done
        echo "NIAC was not removed." >&2
        exit 1
    fi
fi

# Remove the system trust `sudo niac install-ca` added, while the certificate
# and its trust record are still on disk. Only a recorded trust is removed, so
# a host that never trusted the certificate is left alone.
if [ -x /usr/bin/niac ] && [ -f /var/lib/niac-trust/trusted-root.crt ]; then
    /usr/bin/niac install-ca --uninstall ||
        echo "NIAC's certificate is still in the system trust store; remove /usr/local/share/ca-certificates/niac-root.crt (or the update-ca-trust anchor) by hand." >&2
fi

if command -v systemctl >/dev/null 2>&1; then
    if systemctl is-active --quiet niac.service 2>/dev/null; then
        systemctl stop niac.service || true
    fi
    if systemctl is-enabled --quiet niac.service 2>/dev/null; then
        systemctl disable niac.service || true
    fi
    systemctl disable --now niac-attachment-approve.socket >/dev/null 2>&1 || true
    systemctl disable --now niac-update.timer niac-update.path niac-update-boot.timer >/dev/null 2>&1 || true
fi

exit 0
