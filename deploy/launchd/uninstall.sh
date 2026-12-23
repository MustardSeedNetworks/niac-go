#!/bin/bash
# =============================================================================
# NiAC - macOS launchd Service Uninstallation
#
#   sudo /usr/local/niac/uninstall.sh [--purge]
#
# Without --purge the service and the binary are removed, and the data,
# certificates and settings in /usr/local/niac stay for a later install.
# =============================================================================
set -e

PLIST_DST="/Library/LaunchDaemons/com.niac.plist"
INSTALL_DIR="/usr/local/niac"

PURGE=false
case "${1:-}" in
    "") ;;
    --purge) PURGE=true ;;
    --help | -h) echo "Usage: sudo $0 [--purge]"; exit 0 ;;
    *) echo "Error: unknown option: $1" >&2; exit 1 ;;
esac

# Check for root
if [ "$(id -u)" -ne 0 ]; then
    echo "Error: This script must be run as root (use sudo)"
    exit 1
fi

stopped=""
stop_update_jobs() {
    local name
    for name in com.niac.update com.niac.update-boot; do
        if launchctl print "system/$name" >/dev/null 2>&1; then
            [[ " $stopped " == *" $name "* ]] || stopped="$stopped $name"
            launchctl bootout "system/$name" 2>/dev/null || true
        fi
    done
}

# Until the removal goes ahead, every way out starts again what was stopped.
start_again() {
    local name
    for name in $stopped; do
        launchctl print "system/$name" >/dev/null 2>&1 ||
            launchctl bootstrap system "/Library/LaunchDaemons/$name.plist" ||
            echo "Warning: could not start $name again; run: sudo launchctl bootstrap system /Library/LaunchDaemons/$name.plist" >&2
    done
    if launchctl print system/com.niac >/dev/null 2>&1; then
        launchctl kickstart system/com.niac ||
            echo "Warning: could not start the service again; run: sudo launchctl kickstart system/com.niac" >&2
    fi
}

# An update is running while its updater is, or the installer it started, or the
# package's own scripts, which outlive both.
updating() {
    pgrep -f '(^|/)niac update( |$)|/\.niac-(update-|rollback/)|/com\.niac[^ ]*/(pre|post)install( |$)' >/dev/null
}

# --purge deletes everything, so an update that runs is ended, not finished. The
# installer cannot be stopped halfway, so this waits for it: it would put files back.
# Its scripts load the jobs again.
end_update() {
    for _ in $(seq 300); do
        stop_update_jobs
        pkill -KILL -f '(^|/)niac update( |$)' || true
        updating || return 0
        sleep 1
    done
    echo "Error: the update of NiAC that is running does not end. Nothing was removed; try again when it is done." >&2
    exit 1
}

# An update that was cut off, by a power failure say, can leave the data of two
# versions, and only the installed niac can put that right. So it does that
# first, while the update's files and the service are still here. If it cannot,
# nothing is removed: the data would be no use to a later install.
finish_update() {
    if [[ "$PURGE" != true ]] && updating; then
        echo "Error: an update of NiAC is running. Nothing was removed; try again when it is done." >&2
        exit 1
    fi
    trap start_again EXIT
    trap 'exit 1' HUP INT TERM
    if [[ "$PURGE" == true ]]; then
        end_update
    elif [[ -x "$INSTALL_DIR/niac" ]]; then
        settle_update
    fi
    trap - EXIT HUP INT TERM
}

settle_update() {
    stop_update_jobs
    # A running service can hold the update up. It stays loaded, because
    # finishing the update starts it again.
    launchctl kill SIGTERM system/com.niac 2>/dev/null || true
    for _ in $(seq 30); do
        pgrep -f "^$INSTALL_DIR/niac( |$)" >/dev/null || break
        sleep 1
    done
    local unfinished=0
    HOME="$INSTALL_DIR" "$INSTALL_DIR/niac" update --settle || true
    # It passes over what it cannot read, so ask all the same.
    HOME="$INSTALL_DIR" "$INSTALL_DIR/niac" update --unfinished || unfinished=$?
    # 3 is an update or a rollback that is unfinished, and 4 that it cannot tell.
    # With any other status the program does not work, and could not finish an
    # update either.
    case $unfinished in
    0) ;;
    3 | 4)
        echo "Error: Nothing was removed: an update that was cut off is not finished, or that cannot be told (shown above)." >&2
        echo "Error: Do what it says, then uninstall again. To delete NiAC and all its data instead, run: sudo $0 --purge" >&2
        exit 1
        ;;
    *)
        echo "Warning: NiAC could not be asked about an unfinished update (status $unfinished); removing it all the same." >&2
        ;;
    esac
}
finish_update

# Remove the trust install-ca (or the installer) gave NiAC's certificate,
# while the certificate and its trust record are still on disk.
if [ -x "${INSTALL_DIR}/niac" ] && [ -f "/Library/Application Support/niac/trust/trusted-root.crt" ]; then
    echo "Removing NiAC's certificate from the System keychain; if it is the last one this Mac trusts, macOS asks for an administrator's password in a window."
    "${INSTALL_DIR}/niac" install-ca --uninstall ||
        echo "NiAC's certificate is still trusted; remove it in Keychain Access (System keychain)."
fi

# Unload the service
if [ -f "${PLIST_DST}" ]; then
    echo "Unloading service..."
    launchctl unload "${PLIST_DST}" 2>/dev/null || true
    rm -f "${PLIST_DST}"
    echo "Service plist removed."
else
    echo "Service plist not found at ${PLIST_DST}"
fi

# The update triggers the .pkg installs, if this host has them.
for name in com.niac.update com.niac.update-boot; do
    UPDATE_PLIST="/Library/LaunchDaemons/${name}.plist"
    if [ -f "${UPDATE_PLIST}" ]; then
        launchctl unload "${UPDATE_PLIST}" 2>/dev/null || true
        rm -f "${UPDATE_PLIST}"
        echo "Update trigger ${name} removed."
    fi
done

# The link the installer made, and not a file someone else put there.
COMMAND_LINK="/usr/local/bin/niac"
if [ "$(readlink "${COMMAND_LINK}")" = "${INSTALL_DIR}/niac" ]; then
    rm -f "${COMMAND_LINK}"
    echo "${COMMAND_LINK} removed."
fi

# The Applications entry the .pkg installs, which runs `niac open`.
if [ -d /Applications/NiAC.app ]; then
    rm -rf /Applications/NiAC.app
    echo "NiAC.app removed."
fi

# Where install-ca records what it trusted; empty once that trust is gone.
rmdir "/Library/Application Support/NiAC" 2>/dev/null || true

# Forget the package receipts, or macOS still lists NiAC as installed.
for id in com.niac.pkg com.niac.trust-cert com.niac.autoupdate com.niac.open-setup; do
    pkgutil --forget "$id" >/dev/null 2>&1 || true
done

if [ "$PURGE" = true ]; then
    rm -rf "${INSTALL_DIR}"
    # What the updater keeps beside the data, copies of it included: only its exact
    # names, only root's own and no links, in a folder only root can change, and
    # nothing on another file system.
    for dir in /usr/local /var/db; do
        [[ -n "$(find "$dir" -maxdepth 0 -user 0 ! -perm +022 2>/dev/null)" ]] || continue
        LC_ALL=C find -E "$dir" -mindepth 1 -maxdepth 1 -user 0 \
            \( -type d -regex '.*/\.niac-(rollback|moving|updating|update-([A-Z2-7]{26}|[0-9]{1,10})|taken-[0-9a-f]{16}-old)' \
            -o -type f -regex '.*/\.niac-taken-[0-9a-f]{16}' \) -print |
            while IFS= read -r path; do
                if [[ "$(stat -f %d "$path")" != "$(stat -f %d "$dir")" ]] || ! rm -rfx "$path"; then
                    echo "Warning: could not delete $path" >&2
                fi
            done
    done
    echo "Removed ${INSTALL_DIR}, including data, certificates and settings."
else
    rm -f "${INSTALL_DIR}/niac"
    echo "Data, certificates and settings are kept in ${INSTALL_DIR}."
    echo "To delete them, run: sudo $0 --purge"
fi

echo ""
echo "NiAC service uninstalled."
