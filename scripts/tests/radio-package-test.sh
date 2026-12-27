#!/usr/bin/env bash
# The Linux package beside a running NetworkManager: install it, and a scenario
# with a radio starts at once, without restarting anything.
#
# The package is built from the nfpms section of .goreleaser.yml, so what it
# installs and what its scripts do is what a release ships. Only the binary is
# the one given here.
#
# Usage: scripts/tests/radio-package-test.sh <path-to-built-niac>
# Requires: Debian or Ubuntu with systemd as PID 1, passwordless sudo, python3
# with PyYAML, nfpm, iw, NetworkManager running and wlan0 from mac80211_hwsim.
# It installs the package, so run it on a throwaway host (the CI runner).
set -euo pipefail

BINARY=$(realpath "${1:?usage: $0 <path-to-built-niac>}")
cd "$(git rev-parse --show-toplevel)"
WORK=$(mktemp -d)
RULE=/usr/lib/NetworkManager/conf.d/90-niac.conf
NETWORKD_RULE=/usr/lib/systemd/network/05-niac.network

die() {
	printf 'FAIL %s\n' "$1" >&2
	sudo journalctl -u niac -u NetworkManager -u systemd-networkd -n 60 --no-pager >&2 || true
	exit 1
}
pass() { printf 'PASS %s\n' "$1"; }

systemctl is-active --quiet NetworkManager || die "NetworkManager is not running"
sudo rm -f "$RULE"
sudo systemctl reload NetworkManager

python3 - "$BINARY" "$(dpkg --print-architecture)" >"$WORK/nfpm.yaml" <<'PY'
import sys, yaml
binary, arch = sys.argv[1:]
section = yaml.safe_load(open(".goreleaser.yml"))["nfpms"][0]
keep = ("vendor", "homepage", "maintainer", "description", "license", "section", "priority",
        "overrides", "scripts", "deb", "contents")
package = {key: section[key] for key in keep if key in section}
# nfpm calls dependencies by another name than goreleaser does.
package["depends"] = section["dependencies"]
package["overrides"] = {
    kind: {"depends": override["dependencies"]} for kind, override in section["overrides"].items()
}
package.update(name=section["package_name"], arch=arch, version="0.0.0-test")
package["contents"].append({"src": binary, "dst": section["bindir"] + "/niac", "file_info": {"mode": 0o755}})
yaml.safe_dump(package, sys.stdout)
PY
nfpm package --config "$WORK/nfpm.yaml" --packager deb --target "$WORK/niac.deb"
manager=$(systemctl show -p MainPID --value NetworkManager)
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y "$WORK/niac.deb"
test -f "$RULE" || die "the package did not install $RULE"
test -f "$NETWORKD_RULE" || die "the package did not install $NETWORKD_RULE"
systemctl is-active --quiet niac || die "the service does not run"
daemon=$(systemctl show -p MainPID --value niac)
pass "installed, and the service runs"

# What the setup page sends. The administrator is for this run only.
code=$(sudo find /var/lib/niac -name setup-code -exec cat {} +)
[ -n "$code" ] || die "the service wrote no setup code"
status=$(CODE="$code" python3 -c '
import json, os, secrets
print(json.dumps({"code": os.environ["CODE"].strip(), "username": "admin",
                  "password": secrets.token_hex(16), "updates": "off"}))' |
	curl -sk -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' --data-binary @- \
		https://127.0.0.1:8445/api/v1/setup/complete)
[ "$status" = 200 ] || die "setup answered $status"
pass "set up over the web API"

cat >"$WORK/air.yaml" <<'YAML'
devices:
  - name: ap-0
    type: ap
    mac: "02:00:00:00:01:01"
    ips: ["192.0.2.10"]
    interfaces:
      - name: Dot11Radio0
        type: ieee80211
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: ward-0
          bssid: "00:0c:ce:88:23:c1"
          band: 2.4GHz
          channel: 1
          tx_power_dbm: 17
YAML
sudo install -d -o niac -g niac -m 0750 /var/lib/niac/.niac/library/networks
sudo install -o niac -g niac -m 0640 "$WORK/air.yaml" /var/lib/niac/.niac/library/networks/air.yaml

sudo niac simulation start -i lo --config air.yaml --session air --approve-interface \
	--radio ap-0/Dot11Radio0=wlan0 || die "the scenario did not start"
pass "the scenario started"

# Longer than NetworkManager's first scans take to come round.
sleep 15
access_point=$(iw dev | awk '$1 == "Interface" && $2 ~ /^niac/ { print $2 }')
grep -q 'type AP' <<<"$(iw dev "$access_point" info)" || die "$access_point is no access point any more"
grep -q 'ssid ward-0' <<<"$(iw dev "$access_point" info)" || die "$access_point does not announce ward-0"
pass "still on the air after 15 seconds"
if systemctl is-active --quiet systemd-networkd; then
	grep -q unmanaged <<<"$(networkctl status --no-pager "$access_point")" ||
		die "systemd-networkd manages $access_point: $(networkctl status --no-pager "$access_point")"
	pass "systemd-networkd leaves it alone"
fi
grep -q blackhole <<<"$(tc qdisc show dev "$access_point")" || die "the host is not kept silent on $access_point"
pass "the host is still kept silent there"

sudo niac simulation stop air --discard-unsaved >/dev/null || die "the scenario did not stop"
! grep -q 'Interface niac' <<<"$(iw dev)" || die "the access point outlived the stop"
[ "$manager" = "$(systemctl show -p MainPID --value NetworkManager)" ] || die "NetworkManager was restarted"
[ "$daemon" = "$(systemctl show -p MainPID --value niac)" ] || die "the daemon was restarted"
pass "stopped, and nothing was restarted"
