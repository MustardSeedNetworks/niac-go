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

# An update that was cut off, by a power failure say, can leave the data of two
# versions, and only the installed niac can put that right. So it does that
# first, while the update's files and the service are still here. If it cannot,
# nothing is removed: the data would be no use to a later install.
finish_update() {
    [[ -x "$INSTALL_DIR/niac" ]] || return 0
    if pgrep -f "(^|/)niac update( |$)" >/dev/null; then
        echo >&2 Error: "an update of NiAC is running. Nothing was removed; try again when it is done."
        exit 1
    fi
    launchctl bootout system/com.niac.update 2>/dev/null || true
    launchctl bootout system/com.niac.update-boot 2>/dev/null || true
    # A running service can hold the update up. It stays loaded, because
    # finishing the update starts it again.
    launchctl kill SIGTERM system/com.niac 2>/dev/null || true
    for _ in $(seq 30); do
        pgrep -f "^$INSTALL_DIR/niac( |$)" >/dev/null || break
        sleep 1
    done
    if HOME="$INSTALL_DIR" "$INSTALL_DIR/niac" update --settle; then
        return 0
    fi
    # Only an update that still waits holds the removal back, not a program that
    # cannot run: that one could not finish it either.
    local unfinished=0
    HOME="$INSTALL_DIR" "$INSTALL_DIR/niac" update --unfinished || unfinished=$?
    [[ $unfinished -eq 3 ]] || return 0
    if [[ "$PURGE" == true ]]; then
        echo Warning: "an update that was cut off could not be finished; removing everything all the same."
        return 0
    fi
    for name in com.niac.update com.niac.update-boot; do
        launchctl bootstrap system "/Library/LaunchDaemons/$name.plist" 2>/dev/null || true
    done
    launchctl kickstart system/com.niac 2>/dev/null || true
    echo >&2 Error: "an update that was cut off could not be finished (shown above). Nothing was removed."
    echo >&2 "Run 'sudo niac update', then uninstall again. To delete NiAC and all its data instead, run: sudo $0 --purge"
    exit 1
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
    # What the updater keeps beside the data, copies of it included.
    for dir in /usr/local /var/db; do
        rm -rf "$dir/.niac-rollback" "$dir/.niac-moving" "$dir/.niac-updating" "$dir"/.niac-update-* "$dir"/.niac-taken-*
    done
    echo "Removed ${INSTALL_DIR}, including data, certificates and settings."
else
    rm -f "${INSTALL_DIR}/niac"
    echo "Data, certificates and settings are kept in ${INSTALL_DIR}."
    echo "To delete them, run: sudo $0 --purge"
fi

echo ""
echo "NiAC service uninstalled."
