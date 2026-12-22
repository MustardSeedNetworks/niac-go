#!/bin/bash
# =============================================================================
# NiAC - macOS launchd Service Uninstallation
# =============================================================================
set -e

PLIST_DST="/Library/LaunchDaemons/com.niac.plist"
INSTALL_DIR="/usr/local/niac"

# Check for root
if [ "$(id -u)" -ne 0 ]; then
    echo "Error: This script must be run as root (use sudo)"
    exit 1
fi

# Remove the trust install-ca (or the installer) gave NiAC's certificate,
# while the certificate and its trust record are still on disk.
if [ -x "${INSTALL_DIR}/niac" ] && [ -f "/Library/Application Support/niac/trust/trusted-root.crt" ]; then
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

# The update trigger the .pkg installs, if this host has it.
UPDATE_PLIST="/Library/LaunchDaemons/com.niac.update.plist"
if [ -f "${UPDATE_PLIST}" ]; then
    launchctl unload "${UPDATE_PLIST}" 2>/dev/null || true
    rm -f "${UPDATE_PLIST}"
    echo "Update trigger removed."
fi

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

# Ask before removing files
echo ""
read -p "Remove installation directory ${INSTALL_DIR}? [y/N] " -n 1 -r
echo ""
if [[ $REPLY =~ ^[Yy]$ ]]; then
    rm -rf "${INSTALL_DIR}"
    echo "Installation directory removed."
else
    echo "Installation directory preserved."
fi

echo ""
echo "NiAC service uninstalled."
