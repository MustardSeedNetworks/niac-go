#!/usr/bin/env bash
# Runs as root on a machine with systemd: guest.sh deb|rpm NEW-PACKAGE LAST-RELEASE-PACKAGE
#
#   1. `systemctl reload niac` serves a new certificate; the process stays, and the
#      simulation goes on (a ping every 0.1 s to a simulated device loses nothing).
#   2. After the package is removed, /run/niac* is empty: after an update with a running
#      simulation, and after a new installation.
# The last release has no reload in its unit, so its refusal shows that the check can fail.
set -uo pipefail
KIND=$1 NEW=$2 LAST=$3
failed=0 ran=0
check() { # NAME, then the command that has to succeed
	local name=$1; shift
	ran=$((ran + 1))
	if "$@"; then echo "PASS $KIND: $name"; else echo "FAIL $KIND: $name"; failed=$((failed + 1)); fi
}
is() { [ "$1" = "$2" ] || { echo "  is '$1', wanted '$2'"; return 1; }; }
not() { ! "$@"; }
install_package() {
	case $KIND in
	deb) apt-get install -y --allow-downgrades "$1" ;;
	rpm) dnf install -y --allow-downgrade "$1" ;;
	esac >/tmp/install.log 2>&1 || { tail -20 /tmp/install.log; return 1; }
}
remove_package() {
	case $KIND in deb) apt-get remove -y niac ;; rpm) dnf remove -y niac ;; esac >/tmp/remove.log 2>&1 ||
		{ tail -20 /tmp/remove.log; return 1; }
}
in_run() { find /run -maxdepth 1 -name 'niac*' | sort | paste -sd' '; }
answers() {
	for _ in $(seq 60); do
		grep -q niac <(curl -sk --max-time 3 https://127.0.0.1:8445/__version) && return
		sleep 1
	done
	return 1
}
served() { openssl s_client -connect 127.0.0.1:8445 </dev/null 2>/dev/null | openssl x509 -noout -serial | cut -d= -f2; }
of_unit() { systemctl show niac -p "$1" --value; }
new_certificate() { # leaves both files in place at once, and prints the serial number
	local dir
	dir=$(mktemp -d /etc/niac/pki/new.XXXXXX)
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 2 -subj /CN=localhost \
		-addext 'subjectAltName=DNS:localhost,IP:127.0.0.1' -keyout "$dir/server.key" -out "$dir/server.crt" 2>/dev/null
	chown niac:niac "$dir"/*
	chmod 600 "$dir/server.key"
	mv "$dir/server.key" "$dir/server.crt" /etc/niac/pki/
	rmdir "$dir"
	openssl x509 -in /etc/niac/pki/server.crt -noout -serial | cut -d= -f2
}
simulation() { # what the daemon says of the one session: running, not degraded, since when
	python3 - <<'P'
import json, ssl, urllib.request
token = json.load(open("/var/lib/niac/.niac/cli/token"))["token"]
ask = urllib.request.Request("https://127.0.0.1:8445/api/v1/simulation", headers={"Authorization": "Bearer " + token})
[one] = json.load(urllib.request.urlopen(ask, context=ssl._create_unverified_context(), timeout=5))["sessions"]
print("running" if one["running"] else "stopped", "degraded" if one.get("degraded") else "whole", one["deviceCount"], "devices since", one["startedAt"])
P
}

check "the last release installs" install_package "$LAST"
answers
echo "  $(niac version | head -1)"
check "the last release cannot be reloaded, so this check can fail" not systemctl reload niac

check "the update installs" install_package "$NEW"
check "the new release answers" answers
echo "  $(niac version | head -1)"
check "the update leaves no note of its own in /run" is "$(in_run)" /run/niac-attachment-approve.sock

# An administrator, a certificate of our own, and a simulation on one end of a cable.
systemctl stop niac
sudo niac setup --generate-password --updates off >/dev/null || echo "  setup failed"
install -d -o root -g niac -m 0750 /etc/niac/pki
first=$(new_certificate)
install -d /etc/systemd/system/niac.service.d
printf '[Service]\nEnvironment=NIAC_TLS_CERT=/etc/niac/pki/server.crt\nEnvironment=NIAC_TLS_KEY=/etc/niac/pki/server.key\n' \
	>/etc/systemd/system/niac.service.d/proof.conf
systemctl daemon-reload
systemctl start niac
check "it answers with a certificate of our own" answers
check "it serves the first certificate" is "$(served)" "$first"

ip netns add tester
ip link add niacproof0 type veth peer name cable0 netns tester
ip link set niacproof0 up
ip -n tester addr add 10.0.0.9/24 dev cable0
ip -n tester link set cable0 up
install -d -o niac -g niac -m 0750 /var/lib/niac/.niac/configs
cat >/var/lib/niac/.niac/configs/proof.yaml <<'Y'
devices:
  - name: lab-sw-01
    type: switch
    mac: "00:1A:2B:00:00:01"
    ips:
      - "10.0.0.2"
    icmp:
      enabled: true
Y
chown niac:niac /var/lib/niac/.niac/configs/proof.yaml
check "a simulation starts" niac simulation start -i niacproof0 --cacert /etc/niac/pki/server.crt --config /var/lib/niac/.niac/configs/proof.yaml --approve-interface
sleep 3
check "its device answers a ping" ip netns exec tester ping -q -c 3 -W 2 10.0.0.2

for round in 1 2 3; do
	pid=$(of_unit MainPID) before=$(simulation) since=$(date '+%F %T')
	ip netns exec tester ping -i 0.1 -W 1 10.0.0.2 >/tmp/ping.log 2>&1 &
	pinging=$!
	sleep 2
	next=$(new_certificate)
	check "round $round: systemctl reload niac succeeds" systemctl reload niac
	sleep 0.5
	check "round $round: the new certificate is served half a second later" is "$(served)" "$next"
	sleep 3
	kill -INT "$pinging"
	wait "$pinging"
	grep 'packets transmitted' /tmp/ping.log
	check "round $round: the daemon got the signal" grep -q 'SIGHUP: token set rotated' <(journalctl -u niac --since "$since" --no-pager -o cat)
	check "round $round: the process is the same" is "$(of_unit MainPID)" "$pid"
	check "round $round: nothing was restarted" is "$(of_unit NRestarts)" 0
	check "round $round: the simulation ran before" grep -q '^running whole 1 devices since 20' <<<"$before"
	check "round $round: it runs on since the same time" is "$(simulation)" "$before"
	check "round $round: niac status works with the new certificate" sh -c 'niac status --json >/tmp/status.json'
	check "round $round: no ping was lost" grep -q ' 0% packet loss' /tmp/ping.log
done
echo "  simulation: $(simulation)"

check "the package is removed while the simulation runs" remove_package
check "/run/niac* is empty after the removal" is "$(in_run)" ""
check "the process is gone" not pgrep -x niac

check "a new installation" install_package "$NEW"
check "it answers" answers
check "/run/niac* holds only the socket of the approval" is "$(in_run)" /run/niac-attachment-approve.sock
check "the package is removed again" remove_package
check "/run/niac* is empty after that removal" is "$(in_run)" ""
echo "RESULT $KIND: $ran ran, $failed failed"
[ "$failed" = 0 ]
