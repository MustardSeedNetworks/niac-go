#!/bin/bash
# Runs in a container: $1 is the released package, /src the branch.
set -euo pipefail
say() { printf '\n== %s\n' "$*"; }
if command -v apt-get >/dev/null; then
  { apt-get update -qq && apt-get install -y -qq sudo iproute2 libcap2-bin gcc libpcap-dev git "$1"; } >/tmp/i.log 2>&1 || { tail -30 /tmp/i.log; exit 1; }
else
  dnf install -y -q sudo iproute libcap gcc libpcap-devel git procps-ng "$1" >/tmp/i.log 2>&1 || { tail -30 /tmp/i.log; exit 1; }
fi
. /etc/os-release; say "$PRETTY_NAME"; niac version | head -2; getcap /usr/bin/niac; ls -ld /var/lib/niac /var/lib/niac/* /var/lib/niac/.niac 2>&1 || true
ip link add niacp0 type dummy; ip link set niacp0 up; ip -br link show niacp0
run=(niac daemon --once niacp0 basic-network --attachment-policy niacp0=direct --duration 2s)
say "released binary as the niac account"
out=$(sudo -u niac "${run[@]}" 2>&1) || { echo "$out"; exit 1; }; echo "$out" | tail -14
say "this branch's binary, with the package's setcap"
export PATH=/go/bin:$PATH; git config --global --add safe.directory /src
(cd /src && go build -buildvcs=false -o /tmp/niac ./cmd/niac)
install -m 0755 /tmp/niac /usr/bin/niac; setcap 'cap_net_raw,cap_net_admin=+ep' /usr/bin/niac
say "root, on its own data"
out=$(sudo "${run[@]}" 2>&1) || { echo "$out"; exit 1; }; echo "$out" | tail -14
ls -d /root/.niac
say "root, on the service's data"
install -d -o niac -g niac -m 0750 /var/lib/niac/library
code=0; out=$(sudo "${run[@]}" 2>&1) || code=$?; echo "$out"; echo "exit $code"; [ "$code" = 2 ]
[ -z "$(find /var/lib/niac -user root)" ]
say "the command the refusal names"
named=$(sed -n 's/.*`\(.*\)`.*/\1/p' <<<"$out" | head -1); echo "$named"; [ -n "$named" ]
out=$(bash -c "$named" 2>&1) || { echo "$out"; exit 1; }; echo "$out" | tail -14
say "beside a running daemon"
sudo -u niac niac daemon --listen 127.0.0.1:0 --cert-dir /var/lib/niac/certs &
sleep 5
code=0; out=$(sudo -u niac "${run[@]}" 2>&1) || code=$?; echo "$out" | tail -3; echo "exit $code"; [ "$code" = 2 ]
echo PROVEN
