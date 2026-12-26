#!/bin/sh
set -e

# dpkg takes back an upgrade that failed after preinstall.sh. The next one notes afresh
# how the operator has the units.
if [ "$1" = abort-upgrade ]; then
    rm -f /run/niac.before-install
fi

PACKAGE_STATE_DIR=/var/lib/niac-package
UFW_MARKER="$PACKAGE_STATE_DIR/firewall-ufw-owned"
FIREWALLD_MARKER="$PACKAGE_STATE_DIR/firewall-firewalld-owned"

is_purge=0
is_final_remove=0
close_firewall=0
case "$1" in
    purge)
        is_purge=1
        close_firewall=1
        ;;
    remove)
        is_final_remove=1
        ;;
    # rpm has no purge, so its removal keeps the data, as dpkg's remove does.
    0)
        is_final_remove=1
        close_firewall=1
        ;;
esac

if [ "$close_firewall" -eq 1 ]; then
    if [ -f "$UFW_MARKER" ] && command -v ufw >/dev/null 2>&1; then
        if ufw delete allow 8445/tcp >/dev/null 2>&1; then
            rm -f "$UFW_MARKER"
        fi
    fi
    if [ -f "$FIREWALLD_MARKER" ]; then
        if command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
            if firewall-cmd --permanent --remove-port=8445/tcp >/dev/null 2>&1; then
                firewall-cmd --reload >/dev/null 2>&1 || true
                rm -f "$FIREWALLD_MARKER"
            fi
        elif command -v firewall-offline-cmd >/dev/null 2>&1 && \
            firewall-offline-cmd --remove-port=8445/tcp >/dev/null 2>&1; then
            rm -f "$FIREWALLD_MARKER"
        fi
    fi
    rmdir "$PACKAGE_STATE_DIR" 2>/dev/null || true
fi

if [ "$is_purge" -eq 1 ]; then
    if getent passwd niac >/dev/null 2>&1; then
        userdel niac >/dev/null 2>&1 || true
    fi
    if getent group niac >/dev/null 2>&1; then
        groupdel niac >/dev/null 2>&1 || true
    fi

    rm -rf /etc/niac /var/lib/niac /var/log/niac
    # What the updater keeps beside the data, copies of it included: only its exact
    # names, only root's own and no links, and nothing that is, or has in it, another
    # file system or a bind mount. Where the mounts cannot be read, nothing is deleted.
    updater_files() {
        LC_ALL=C find /var/lib -regextype posix-extended -mindepth 1 -maxdepth 1 -user 0 \
            \( -type d -regex '.*/\.niac-(rollback|moving|updating|update-([A-Z2-7]{26}|[0-9]{1,10}|replaced-data(\.new)?)|taken-[0-9a-f]{16}-old)' \
            -o -type f -regex '.*/\.(niac-taken-[0-9a-f]{16}|\.niac-taken-[0-9a-f]{16}\.tmp-[A-Z2-7]{26})' \) "$@"
    }
    updater_files -exec grep -q / /proc/self/mountinfo \; \
        ! -exec grep -q ' {}[/ ]' /proc/self/mountinfo \; \
        -exec rm -rf --one-file-system --preserve-root=all {} + || true
    left=$(updater_files -print) || true
    if [ -n "$left" ]; then
        echo "warning: could not delete all the updater kept; look at these and delete them yourself:" >&2
        echo "$left" >&2
    fi

    # Forget the install-time update answer, so a reinstall asks again.
    if [ "$1" = purge ] && [ -e /usr/share/debconf/confmodule ]; then
        . /usr/share/debconf/confmodule
        db_purge || true
        db_stop || true
    fi
elif [ "$is_final_remove" -eq 1 ]; then
    echo "NIAC removed. Its data is kept in /var/lib/niac, its settings in /etc/niac and its logs in /var/log/niac."
fi
