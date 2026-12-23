#!/bin/bash
#
# Build macOS .pkg installer for NiAC
#
# Usage:
#   ./build-pkg.sh [BINARY_PATH] [VERSION]
#
# Examples:
#   ./build-pkg.sh                                    # Use ./niac and auto-detect version
#   ./build-pkg.sh ./niac-darwin-arm64                # Use specified binary
#   ./build-pkg.sh ./niac-darwin-arm64 1.0.0          # Use specified binary and version
#
# Requirements:
#   - Xcode command line tools (pkgbuild, productbuild)
#   - The NiAC binary built for macOS
#
# The package is a product archive with three choices: NiAC itself; an
# optional, pre-selected "Trust NiAC's certificate" choice (Customize in the
# installer) that runs `niac install-ca` once the service has generated its
# self-signed, name-constrained certificate; and an "Automatic updates" choice,
# unselected, that turns update checking and automatic installs on
# (docs/adr/0012-in-place-update.md).
#

set -e

# cp and pkgbuild otherwise carry extended attributes into the payload as
# AppleDouble ._ files, which the install then drops into /usr/local/niac
# (#2652).
export COPYFILE_DISABLE=1

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
PKG_ID="com.niac"
PKG_NAME="niac"
INSTALL_LOCATION="/usr/local/niac"
BUILD_DIR="$REPO_ROOT/dist/macos-pkg"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }
log_step() { echo -e "${BLUE}[STEP]${NC} $1"; }

# Find binary
BINARY_PATH=""
if [[ -n "$1" && -f "$1" ]]; then
    BINARY_PATH="$1"
elif [[ -f "$REPO_ROOT/niac-darwin-$(uname -m)" ]]; then
    BINARY_PATH="$REPO_ROOT/niac-darwin-$(uname -m)"
elif [[ -f "$REPO_ROOT/niac" ]]; then
    BINARY_PATH="$REPO_ROOT/niac"
else
    log_error "Cannot find niac binary. Please build first with: make build-darwin"
    exit 1
fi

# Get version
VERSION="${2:-}"
if [[ -z "$VERSION" ]]; then
    VERSION=$("$BINARY_PATH" --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1 || echo "0.0.0")
    VERSION="${VERSION#v}"
fi

# Architecture of the binary, not of the build host: the release builds the
# arm64 package from the darwin archive on whatever runner it gets.
ARCH=$(lipo -archs "$BINARY_PATH")
HOST_ARCH="$ARCH"
[[ "$ARCH" == "x86_64" ]] && ARCH="amd64"

log_info "Building macOS .pkg installer for NiAC"
echo "  Binary:       $BINARY_PATH"
echo "  Version:      $VERSION"
echo "  Architecture: $ARCH"
echo

# Clean and create build directory
log_step "1/5 Preparing build directory..."
rm -rf "$BUILD_DIR"
mkdir -p "$BUILD_DIR/payload$INSTALL_LOCATION"
mkdir -p "$BUILD_DIR/payload$INSTALL_LOCATION/logs"
mkdir -p "$BUILD_DIR/payload$INSTALL_LOCATION/data"
mkdir -p "$BUILD_DIR/payload/Library/LaunchDaemons"
mkdir -p "$BUILD_DIR/scripts"
mkdir -p "$BUILD_DIR/trust-scripts"
mkdir -p "$BUILD_DIR/autoupdate-scripts"
mkdir -p "$BUILD_DIR/open-scripts"
mkdir -p "$BUILD_DIR/components"

# Copy binary
log_step "2/5 Copying binary..."
cp "$BINARY_PATH" "$BUILD_DIR/payload$INSTALL_LOCATION/$PKG_NAME"
chmod 755 "$BUILD_DIR/payload$INSTALL_LOCATION/$PKG_NAME"

# A running product cannot remove itself, so the way out ships with it.
install -m 0755 "$REPO_ROOT/deploy/launchd/uninstall.sh" "$BUILD_DIR/payload$INSTALL_LOCATION/uninstall.sh"

# Sign the daemon. Notarization rejects a package containing an unsigned
# executable, and the three things it checks are all set here: a Developer ID
# signature, the hardened runtime, and a secure timestamp. Skipped only when no
# identity is present, so a local dev build still works; such a package cannot
# be notarized, which is stated rather than discovered at submission.
SIGN_IDENTITY="${NIAC_SIGN_IDENTITY:-Developer ID Application}"
if security find-identity -v -p codesigning | grep -q "$SIGN_IDENTITY"; then
    codesign --force --timestamp --options runtime \
        --sign "$SIGN_IDENTITY" \
        "$BUILD_DIR/payload$INSTALL_LOCATION/$PKG_NAME"
    codesign --verify --strict "$BUILD_DIR/payload$INSTALL_LOCATION/$PKG_NAME"
else
    log_warn "No '$SIGN_IDENTITY' identity: shipping an unsigned daemon; this package cannot be notarized."
fi

# Copy launchd plist to standard location
log_step "3/5 Copying launchd configuration..."
cp "$REPO_ROOT/deploy/launchd/com.niac.plist" "$BUILD_DIR/payload/Library/LaunchDaemons/"
cp "$REPO_ROOT/deploy/launchd/com.niac.update.plist" "$BUILD_DIR/payload/Library/LaunchDaemons/"
cp "$REPO_ROOT/deploy/launchd/com.niac.update-boot.plist" "$BUILD_DIR/payload/Library/LaunchDaemons/"

# /Applications/NiAC.app, the Launchpad and Finder entry, runs `niac open`. The
# icon is the UI's own; the largest source is 512 px, so the iconset stops at
# 512x512 (256@2x).
log_step "3b/5 Building NiAC.app..."
LAUNCHER_APP="$BUILD_DIR/payload/Applications/NiAC.app"
mkdir -p "$LAUNCHER_APP/Contents/MacOS" "$LAUNCHER_APP/Contents/Resources"
sed -e "s|<string>0\.0\.0</string>|<string>$VERSION</string>|g" \
    "$SCRIPT_DIR/launcher/Info.plist" > "$LAUNCHER_APP/Contents/Info.plist"
plutil -lint "$LAUNCHER_APP/Contents/Info.plist" > /dev/null
cp "$SCRIPT_DIR/launcher/niac-open" "$LAUNCHER_APP/Contents/MacOS/niac-open"
chmod 755 "$LAUNCHER_APP/Contents/MacOS/niac-open"
ICONSET="$BUILD_DIR/NiAC.iconset"
mkdir -p "$ICONSET"
for spec in 16x16:16 16x16@2x:32 32x32:32 32x32@2x:64 128x128:128 128x128@2x:256 \
    256x256:256 256x256@2x:512 512x512:512; do
    px="${spec#*:}"
    sips -z "$px" "$px" "$REPO_ROOT/ui/public/android-chrome-512x512.png" \
        --out "$ICONSET/icon_${spec%:*}.png" > /dev/null
done
iconutil -c icns "$ICONSET" -o "$LAUNCHER_APP/Contents/Resources/NiAC.icns"
rm -rf "$ICONSET"
if security find-identity -v -p codesigning | grep -q "$SIGN_IDENTITY"; then
    codesign --force --timestamp --options runtime \
        --identifier net.mustardseed.niac.open \
        --sign "$SIGN_IDENTITY" \
        "$LAUNCHER_APP"
    codesign --verify --strict "$LAUNCHER_APP"
fi

# Create install scripts
log_step "4/5 Preparing installation scripts..."
cat > "$BUILD_DIR/scripts/postinstall" << 'SCRIPT'
#!/bin/bash
set -e

# Create directories
mkdir -p /usr/local/niac/logs
mkdir -p /usr/local/niac/data

# Put `niac` on the PATH, as the Linux and Windows packages do: the commands
# the UI and the docs show are `sudo niac ...`. A file someone else put there
# stays.
COMMAND_LINK=/usr/local/bin/niac
mkdir -p /usr/local/bin
if [ ! -e "$COMMAND_LINK" ] && [ ! -L "$COMMAND_LINK" ]; then
    ln -s /usr/local/niac/niac "$COMMAND_LINK"
elif [ "$(readlink "$COMMAND_LINK")" != /usr/local/niac/niac ]; then
    echo "Warning: $COMMAND_LINK is not this package's; run /usr/local/niac/niac instead"
fi

# The operator's attachment policy file: created once, root-owned, and never
# touched again so an upgrade keeps what the operator approved. The daemon
# ignores it unless only root can write it.
POLICY_FILE=/usr/local/niac/attachment-policy.conf
if [ ! -e "$POLICY_FILE" ]; then
    (
        umask 022
        cat > "$POLICY_FILE" << 'POLICY'
# Physical attachments the NIAC daemon approves, one INTERFACE=MODE per line
# (direct, access:VLAN or trunk:VLAN,...). Manage it in the web UI under
# Settings > Interfaces, or with: sudo niac attachment-policy
POLICY
    )
    chown root:wheel "$POLICY_FILE"
    chmod 644 "$POLICY_FILE"
fi

# Clear the setup-code directory so the service creates it afresh, owned and
# locked down as it requires, even after an earlier manual run left it wrong.
/usr/local/niac/niac setup reset || true

# Load the launchd service
launchctl load -w /Library/LaunchDaemons/com.niac.plist 2>/dev/null || true

# The update trigger exits before any network call until an operator turns
# updates on, so it is always loaded. During an update it is the job running
# this installer: preinstall leaves it alone, and loading it again is a no-op.
launchctl load -w /Library/LaunchDaemons/com.niac.update.plist 2>/dev/null || true

# com.niac.update-boot is not loaded here: it would run at once, in the middle of
# this installation. launchd loads it at the next restart. Never unload it
# either: when it finishes an update, it is the job running this installer.

echo "NiAC installed successfully."
echo "Web UI: https://localhost:8445"
SCRIPT
chmod 755 "$BUILD_DIR/scripts/postinstall"

cat > "$BUILD_DIR/scripts/preinstall" << 'SCRIPT'
#!/bin/bash
# Stop existing service if running
launchctl unload /Library/LaunchDaemons/com.niac.plist 2>/dev/null || true
exit 0
SCRIPT
chmod 755 "$BUILD_DIR/scripts/preinstall"

# The trust choice, selected by default. The service writes its certificate
# when it starts, so install-ca waits for it. It never fails the install.
cat > "$BUILD_DIR/trust-scripts/postinstall" << 'SCRIPT'
#!/bin/bash
if ! /usr/local/niac/niac install-ca --wait 60s; then
    echo "NiAC's certificate was not trusted. For your browser, open Settings > Daemon > Trust this certificate in the web UI."
fi
exit 0
SCRIPT
chmod 755 "$BUILD_DIR/trust-scripts/postinstall"

# The last component, always installed: open the first-run page, code filled
# in, in the browser of the user at the console. It runs after the trust
# choice, so the page opens without a certificate warning. A command-line
# install (installer -pkg, MDM) opens nothing, and neither does a host that is
# already set up.
cat > "$BUILD_DIR/open-scripts/postinstall" << 'SCRIPT'
#!/bin/bash
if [ -z "${COMMAND_LINE_INSTALL:-}" ]; then
    /usr/local/niac/niac setup link --open --wait 60s || true
fi
exit 0
SCRIPT
chmod 755 "$BUILD_DIR/open-scripts/postinstall"

# The optional "Automatic updates" choice, unselected. A choice already saved
# from Settings or the CLI wins over it on an upgrade.
cat > "$BUILD_DIR/autoupdate-scripts/postinstall" << 'SCRIPT'
#!/bin/bash
if [ -L /usr/local/niac/.niac ] || [ -e /usr/local/niac/.niac/update.json ] || [ -L /usr/local/niac/.niac/update.json ]; then
    # A saved choice wins; a link in place of the data directory means hands off.
    echo "Keeping the update setting already saved."
elif /usr/local/niac/niac update --mode automatic >/dev/null; then
    echo "Updates are automatic: NiAC checks every 6 hours and installs new releases daily."
else
    echo "Could not turn automatic updates on; choose them in the web UI under Settings."
fi
exit 0
SCRIPT
chmod 755 "$BUILD_DIR/autoupdate-scripts/postinstall"

# Build package
log_step "5/5 Building package..."
PKG_OUTPUT="$REPO_ROOT/dist/niac-${VERSION}-darwin-${ARCH}.pkg"
mkdir -p "$(dirname "$PKG_OUTPUT")"

# A Developer ID *Installer* certificate is a different certificate from the
# Application one used on the binary. Signing the product archive here, rather
# than with a later productsign, keeps the package signed from the moment it
# exists.
SIGN_PKG=()
if [[ -n "${NIAC_INSTALLER_IDENTITY:-}" ]]; then
    SIGN_PKG=(--sign "${NIAC_INSTALLER_IDENTITY}" --timestamp)
fi

# NiAC.app belongs in /Applications, so the installer must not update a copy it
# finds elsewhere.
pkgbuild --analyze --root "$BUILD_DIR/payload" "$BUILD_DIR/component.plist"
plutil -replace 0.BundleIsRelocatable -bool NO "$BUILD_DIR/component.plist"
pkgbuild \
    --root "$BUILD_DIR/payload" \
    --component-plist "$BUILD_DIR/component.plist" \
    --identifier "$PKG_ID.pkg" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/scripts" \
    --install-location "/" \
    "$BUILD_DIR/components/niac.pkg"

if pkgutil --payload-files "$BUILD_DIR/components/niac.pkg" | grep '/\._'; then
    log_error "Payload contains AppleDouble ._ files (listed above)"
    exit 1
fi

pkgbuild \
    --nopayload \
    --identifier "$PKG_ID.trust-cert" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/trust-scripts" \
    "$BUILD_DIR/components/niac-trust-cert.pkg"

pkgbuild \
    --nopayload \
    --identifier "$PKG_ID.autoupdate" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/autoupdate-scripts" \
    "$BUILD_DIR/components/niac-autoupdate.pkg"

pkgbuild \
    --nopayload \
    --identifier "$PKG_ID.open-setup" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/open-scripts" \
    "$BUILD_DIR/components/niac-open-setup.pkg"

cat > "$BUILD_DIR/distribution.xml" << XML
<?xml version="1.0" encoding="utf-8"?>
<installer-gui-script minSpecVersion="2">
    <title>NiAC</title>
    <options customize="always" require-scripts="false" hostArchitectures="$HOST_ARCH"/>
    <domains enable_anywhere="false" enable_currentUserHome="false" enable_localSystem="true"/>
    <choices-outline>
        <line choice="niac"/>
        <line choice="trust-cert"/>
        <line choice="autoupdate"/>
        <line choice="open-setup"/>
    </choices-outline>
    <choice id="niac" title="NiAC" description="The NiAC service and command line." start_selected="true" start_enabled="false">
        <pkg-ref id="$PKG_ID.pkg"/>
    </choice>
    <choice id="trust-cert" title="Trust NiAC's certificate" description="Adds NiAC's self-signed certificate, limited to this host's names, to the System keychain so browsers open https://localhost:8445 without a warning." start_selected="true">
        <pkg-ref id="$PKG_ID.trust-cert"/>
    </choice>
    <choice id="autoupdate" title="Automatic updates" description="NiAC looks for a newer release every 6 hours and shows it in Settings, and once a day, around 03:00, installs it after verifying its signature and provenance. It never updates while a simulation is running, and a failed update rolls back. Leave this off on a network without internet access; first-run setup asks whether NiAC looks for releases at all, and Settings changes either later." start_selected="false">
        <pkg-ref id="$PKG_ID.autoupdate"/>
    </choice>
    <choice id="open-setup" title="Open the setup page" visible="false" start_selected="true" start_enabled="false">
        <pkg-ref id="$PKG_ID.open-setup"/>
    </choice>
    <pkg-ref id="$PKG_ID.pkg" version="$VERSION">niac.pkg</pkg-ref>
    <pkg-ref id="$PKG_ID.trust-cert" version="$VERSION">niac-trust-cert.pkg</pkg-ref>
    <pkg-ref id="$PKG_ID.autoupdate" version="$VERSION">niac-autoupdate.pkg</pkg-ref>
    <pkg-ref id="$PKG_ID.open-setup" version="$VERSION">niac-open-setup.pkg</pkg-ref>
</installer-gui-script>
XML

productbuild \
    --distribution "$BUILD_DIR/distribution.xml" \
    --package-path "$BUILD_DIR/components" \
    "${SIGN_PKG[@]}" \
    "$PKG_OUTPUT"

# Clean up intermediate files
rm -rf "$BUILD_DIR"

echo
log_info "Package built successfully!"
echo "  Output: $PKG_OUTPUT"
echo ""
echo "  To install, double-click the .pkg file in Finder, or:"
echo "    sudo installer -pkg $PKG_OUTPUT -target /"
echo
