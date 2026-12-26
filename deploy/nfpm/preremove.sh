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
# NIAC all the same. It exits 3 when an update or a rollback is unfinished and 4
# when it cannot tell. With any other status it does not work, and could not
# finish an update either, so the removal goes ahead.
if [ -x /usr/bin/niac ]; then
    # The checks stop here so that no update starts between the answer and the
    # removal. Until that goes ahead, every way out of here starts them again.
    stopped=
    start_again() {
        for unit in $stopped; do
            systemctl start "$unit" ||
                echo "warning: could not start $unit again; run: sudo systemctl start $unit" >&2
        done
    }
    trap start_again EXIT
    trap 'exit 1' HUP INT TERM
    for unit in niac-update.timer niac-update.path niac-update-boot.timer; do
        if systemctl is-active --quiet "$unit" 2>/dev/null; then
            stopped="$stopped $unit"
            systemctl stop "$unit" || true
        fi
    done
    unfinished=0
    HOME=/var/lib/niac /usr/bin/niac update --unfinished || unfinished=$?
    case $unfinished in
    0) ;;
    3 | 4)
        echo "NIAC was not removed." >&2
        if [ "$unfinished" -eq 4 ]; then
            echo "If what it says above does not help, this removes NIAC without asking: sudo chmod a-x /usr/bin/niac, then remove it again. To keep NIAC after all, run: sudo chmod a+x /usr/bin/niac" >&2
        fi
        exit 1
        ;;
    *)
        echo "warning: NIAC could not be asked about an unfinished update (status $unfinished), so it could not finish one either. Removing it all the same." >&2
        ;;
    esac
    trap - EXIT HUP INT TERM
fi

# Remove the system trust `sudo niac install-ca` added, while the binary that
# knows how is still installed. Not trusted is not an error, and a failure does
# not stop the removal, but whatever it says is shown: it names certificates that
# stay trusted.
if [ -x /usr/bin/niac ]; then
    /usr/bin/niac install-ca --uninstall ||
        echo "NIAC's certificate may still be in the system trust store; if it is, remove /usr/local/share/ca-certificates/niac-root.crt (or the update-ca-trust anchor) by hand." >&2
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
