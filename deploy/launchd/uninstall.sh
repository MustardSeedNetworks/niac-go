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
SELF=$(printf %q "$0")
# sudo can keep the caller's PATH, where these tools may be other versions.
export PATH=/usr/bin:/bin:/usr/sbin:/sbin

PURGE=false
case "${1:-}" in
    "") ;;
    --purge) PURGE=true ;;
    --help | -h) echo "Usage: sudo $SELF [--purge]"; exit 0 ;;
    *) echo "Error: unknown option: $1" >&2; exit 1 ;;
esac

# Check for root
if [ "$(id -u)" -ne 0 ]; then
    echo "Error: This script must be run as root (use sudo)"
    exit 1
fi

stopped=""
held=""
service_ran=false
stop_update_jobs() {
    local name
    for name in com.niac.update com.niac.update-boot; do
        if launchctl print "system/$name" >/dev/null 2>&1; then
            [[ " $stopped " == *" $name "* ]] || stopped="$stopped $name"
            launchctl bootout "system/$name" 2>/dev/null || true
        fi
    done
}

# The updaters that end_update holds; empty when it holds none.
signal_held() {
    local pid
    for pid in $held; do kill "-$1" "$pid" 2>/dev/null || true; done
}

# Until the removal goes ahead, every way out starts again what was stopped, and
# nothing else: a service that was not running stays that way.
start_again() {
    local name
    signal_held CONT
    for name in $stopped; do
        launchctl print "system/$name" >/dev/null 2>&1 ||
            launchctl bootstrap system "/Library/LaunchDaemons/$name.plist" ||
            echo "Warning: could not start $name again; run: sudo launchctl bootstrap system /Library/LaunchDaemons/$name.plist" >&2
    done
    if [[ "$service_ran" == true ]]; then
        launchctl kickstart system/com.niac ||
            echo "Warning: could not start the service again; run: sudo launchctl kickstart system/com.niac" >&2
    fi
}

# The updates that run: root's processes of the installed program, or of one an
# update has since replaced, with "update" as an argument; options may come before
# it. The updater refuses to run from anywhere else. Other programs can have the same
# words somewhere in their arguments.
updaters() {
    local pid program
    for pid in $(pgrep -U 0 -f '(^|/)niac (.* )?update( |$)'); do
        [[ "$(ps -o ucomm= -p "$pid" | tr -d ' ')" == niac ]] || continue
        program=$(lsof -a -p "$pid" -d txt -Fn 2>/dev/null | sed -n '/^n/{s///p;q;}') || true
        [[ "$program" == "$INSTALL_DIR/niac" || ! -e "$program" ]] && echo "$pid"
    done
    return 0
}

# An installer with one of the updater's packages, or a downloaded one, or that
# package's own scripts, which outlive the installer.
installing() {
    pgrep -U 0 -f '^([^ ]*/)?installer .*(/\.niac-(update-|rollback/)|[/ ]niac-[0-9][^/ ]*\.pkg( |$))|^([^ ]*/)?[a-z]*sh ([^ ]+ )*[^ ]*/com\.niac[^/ ]*/(pre|post)install( |$)' >/dev/null
}

updating() {
    installing || [[ -n "$(updaters)" ]]
}

# --purge deletes everything, so an update that runs is ended, not finished. An
# installer cannot be stopped halfway and would put files back, so this waits for
# it. Its scripts load the jobs again, so it is over only when nothing has run for
# five seconds.
end_update() {
    local calm=0
    for _ in $(seq 300); do
        held=$(updaters)
        # Held while this looks, an updater cannot start an installer.
        signal_held STOP
        if installing; then
            signal_held CONT
            held=""
            calm=0
        elif [[ -n "$held" ]]; then
            signal_held TERM
            signal_held CONT
            sleep 3
            held=$(updaters)
            installing || signal_held KILL
            held=""
            calm=0
        else
            stop_update_jobs
            calm=$((calm + 1))
            [[ "$calm" -le 5 ]] || return 0
        fi
        sleep 1
    done
    echo "Error: the update of NiAC that is running does not end. Nothing was removed; run this again with --purge, or restart the Mac." >&2
    exit 1
}

# An update that was cut off, by a power failure say, can leave the data of two
# versions, and only the installed niac can put that right. So it does that
# first, while the update's files and the service are still here. If it cannot,
# nothing is removed: the data would be no use to a later install.
finish_update() {
    if [[ "$PURGE" != true ]] && updating; then
        echo "Error: an update of NiAC is running. Nothing was removed; try again when it is done. If it does not end, restart the Mac." >&2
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
    if updating; then # started since the first look
        echo "Error: an update of NiAC is running. Nothing was removed; try again when it is done. If it does not end, restart the Mac." >&2
        exit 1
    fi
    if launchctl print system/com.niac 2>/dev/null | grep -E '^[[:space:]]*pid = ' >/dev/null; then
        service_ran=true
    fi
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
        echo "Error: Do what it says, then uninstall again. To delete NiAC and all its data instead, run: sudo $SELF --purge" >&2
        exit 1
        ;;
    *)
        echo "Warning: NiAC could not be asked about an unfinished update (status $unfinished); removing it all the same." >&2
        ;;
    esac
}
finish_update

# still_trusted PRODUCT NAME RECORD UNTRUSTED: succeeds if a certificate on root's
# record is still in the System keychain, after naming each of them and the command
# that removes them. install-ca keeps on its record what it could not remove.
# UNTRUSTED is false if install-ca failed. The uninstall scripts of Seed, Stem, NIAC
# and Trellis share this function word for word.
still_trusted() {
    local product=$1 name=$2 record=$3 untrusted=$4
    local recorded="" stored hash left=""
    if [[ -f "$record" ]]; then
        recorded=$(awk '/BEGIN CERTIFICATE/ { c = "openssl x509 -noout -fingerprint -sha256" }
            c { print | c }
            /END CERTIFICATE/ { close(c); c = "" }' "$record" | sed 's/.*=//; s/://g')
        [[ -n "$recorded" ]] || untrusted=false
    fi
    stored=$(security find-certificate -a -Z /Library/Keychains/System.keychain) || untrusted=false
    for hash in $recorded; do
        if [[ "$stored" == *"$hash"* ]]; then
            left="$left $hash"
        fi
    done
    if [[ -n "$left" ]]; then
        echo "$product is removed, but these certificates of it, named \"$name\", are still in this Mac's System keychain, and may still be trusted:"
        for hash in $left; do
            echo "  SHA-256 $hash"
        done
        echo "To remove them, run this in Terminal on this Mac, not over ssh, and enter an administrator's password in each window macOS opens:"
        # Trust that is gone already is no reason to stop; any other failure is, and
        # keeps the record.
        cat <<'EOF'
  sudo sh -c '
    keychain=/Library/Keychains/System.keychain
    dir=$(mktemp -d) || exit 1
    trap "rm -rf \"$dir\"" EXIT
    awk -v dir="$dir" "/BEGIN CERTIFICATE/ { n++ } n { print > (dir \"/\" n) }" "$1" || exit 1
    for cert in "$dir"/*; do
      said=$(security remove-trusted-cert -d "$cert" 2>&1) || case $said in
        *"could not be found in the keychain"*) ;;
        *) echo "$said" >&2; exit 1 ;;
      esac
      hash=$(openssl x509 -in "$cert" -noout -fingerprint -sha256 | sed "s/.*=//; s/://g")
      stored=$(security find-certificate -a -Z "$keychain") && [ -n "$hash" ] || exit 1
      case $stored in
        *"$hash"*) security delete-certificate -Z "$hash" "$keychain" || exit 1 ;;
      esac
    done
EOF
        printf "    rm \"\$1\"' sh %q\n" "$record"
    elif [[ "$untrusted" == false ]]; then
        echo "$product is removed, but this Mac may still trust its certificate \"$name\"."
        echo "To remove it, open Keychain Access on this Mac, choose System, and delete every \"$name\" there."
    else
        return 1
    fi
}

# Remove the trust install-ca (or the installer) gave NiAC's certificate,
# while the binary that knows how is still here.
TRUST_RECORD="/Library/Application Support/niac/trust/trusted-root.crt"
UNTRUSTED=true
if [ -x "${INSTALL_DIR}/niac" ] && [ -f "$TRUST_RECORD" ]; then
    echo "macOS may now ask for an administrator's password, in a window on this Mac's screen, to remove NiAC's certificate. If nobody answers within 5 minutes, the rest of NiAC is still removed, and the last lines here say how to remove the certificate."
    "${INSTALL_DIR}/niac" install-ca --uninstall || UNTRUSTED=false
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
    # An installer that began after the last look has put files back.
    stop_update_jobs
    if updating || [[ -e /Library/LaunchDaemons/com.niac.plist ]]; then
        echo "Error: an installer of NiAC ran meanwhile, and its data is still here. Run this again: sudo $SELF --purge" >&2
        exit 1
    fi
    rm -rf "${INSTALL_DIR}"
    # What the updater keeps beside the data, copies of it included: only its exact
    # names, only root's own and no links, in a folder only root can change, and
    # nothing on another file system.
    for dir in /usr/local /var/db; do
        [[ -e "$dir" ]] || continue
        owner="" mode=""
        read -r owner mode < <(stat -f '%u %Lp' "$dir") || true
        if [[ -z "$mode" ]]; then
            echo "Warning: could not look in $dir for what the updater keeps there" >&2
            continue
        fi
        LC_ALL=C find -E "$dir" -mindepth 1 -maxdepth 1 -user 0 \
            \( -type d -regex '.*/\.niac-(rollback|moving|updating|update-([A-Z2-7]{26}|[0-9]{1,10}|replaced-data(\.new)?)|taken-[0-9a-f]{16}-old)' \
            -o -type f -regex '.*/\.(niac-taken-[0-9a-f]{16}|\.niac-taken-[0-9a-f]{16}\.tmp-[A-Z2-7]{26})' \) -print |
            while IFS= read -r path; do
                if [[ "$owner" != 0 ]] || ((8#$mode & 8#022)); then
                    echo "Warning: did not delete $path, because not only root can change $dir; look at it and delete it yourself" >&2
                elif [[ "$(stat -f %d "$path")" != "$(stat -f %d "$dir")" ]] || ! rm -rfx "$path"; then
                    echo "Warning: could not delete $path" >&2
                fi
            done
    done
    echo "Removed ${INSTALL_DIR}, including data, certificates and settings."
else
    rm -f "${INSTALL_DIR}/niac" "${INSTALL_DIR}/LICENSE"
    echo "Data, certificates and settings are kept in ${INSTALL_DIR}."
    echo "To delete them, run: sudo $SELF --purge"
fi

echo ""
if still_trusted NiAC "NIAC Self-Signed" "$TRUST_RECORD" "$UNTRUSTED" >&2; then
    exit 1
fi
echo "NiAC service uninstalled."
