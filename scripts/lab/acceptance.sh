#!/usr/bin/env bash
# Run one presentation pack through the NIAC side of the Link-Live acceptance
# loop: generate it the way the product does (through the API the UI calls),
# start it on its own trunk VLAN, and print the exact CyberScope profile and
# Link-Live upload metadata to use.
#
# The generated YAML is saved and is the authored truth the comparator reads,
# so the thing under test and the thing compared against are the same artifact.
# A hand-edited config is an oracle, never the product — do not substitute one.
#
# Usage:
#   scripts/lab/acceptance.sh <pack-id> [vlan]
#   scripts/lab/acceptance.sh --compare <pack-id> [unit-mac]
#
# Environment:
#   NIAC_URL        daemon base URL           (default https://10.44.40.22:8445)
#   NIAC_API_TOKEN  daemon API token          (required; on the daemon's host the
#                   local credential, the token field of <data dir>/cli/token,
#                   works too)
#   The CSRF token is fetched from the daemon; nothing to set.
#   LAB_OUT         where configs/reports go  (default ./.lab)
set -euo pipefail

NIAC_URL="${NIAC_URL:-https://10.44.40.22:8445}"
LAB_OUT="${LAB_OUT:-.lab}"
CURL=(curl -sk --fail-with-body)
[[ -n "${NIAC_API_TOKEN:-}" ]] && CURL+=(-H "Authorization: Bearer ${NIAC_API_TOKEN}")

# Every state-changing route (generate, preflight, start, stop) requires the
# per-session CSRF token minted for this bearer. One GET, reused for the run.
csrf_token() {
	"${CURL[@]}" "${NIAC_URL}/api/v1/csrf-token" |
		python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])'
}

# Physical VLAN per pack. Deployment identity — deliberately NOT inside the
# portable pack, per the concurrent-VLAN plan.
vlan_for() {
	case "$1" in
	hospital) echo 200 ;;
	warehouse) echo 201 ;;
	manufacturing) echo 202 ;;
	campus) echo 203 ;;
	retail) echo 204 ;;
	service-provider) echo 205 ;;
	enterprise-scale) echo 299 ;;
	*) return 1 ;;
	esac
}

die() {
	printf '\033[31merror:\033[0m %s\n' "$1" >&2
	exit 1
}

pack_request() {
	"${CURL[@]}" "${NIAC_URL}/api/v1/scenario/packs" |
		python3 -c "
import json,sys
pack_id=sys.argv[1]
for pack in json.load(sys.stdin):
    if pack['id']==pack_id:
        json.dump(pack['request'],sys.stdout); sys.exit(0)
sys.exit('unknown pack '+pack_id)
" "$1"
}

generate() {
	local pack="$1" out="$2"
	pack_request "$pack" >"${out}/${pack}.request.json"
	"${CURL[@]}" -X POST "${NIAC_URL}/api/v1/scenario/generate" \
		-H 'Content-Type: application/json' \
		--data-binary "@${out}/${pack}.request.json" \
		>"${out}/${pack}.generated.json"
	python3 -c "
import json,sys
doc=json.load(open(sys.argv[1]))
open(sys.argv[2],'w').write(doc['content'])
print(json.dumps(doc['manifest']))
" "${out}/${pack}.generated.json" "${out}/${pack}.yaml"
}

start_session() {
	local pack="$1" vlan="$2" out="$3"
	# The generated config declares a logical attachment; the start request has
	# to name it. Omitting it fails preflight with unknown_attachment, because
	# a config that declares attachments requires the binding to pick one.
	python3 -c "
import json,sys
request = json.load(open(sys.argv[5]))
print(json.dumps({
  'sessionId': sys.argv[1],
  'attachmentMode': 'trunk',
  'accessVlan': int(sys.argv[2]),
  'interface': sys.argv[3],
  'attachment': request.get('attachmentName', 'cyberscope'),
  'configData': open(sys.argv[4]).read(),
}))
" "$pack" "$vlan" "${LAB_IFACE:-eth0}" "${out}/${pack}.yaml" "${out}/${pack}.request.json" >"${out}/${pack}.start.json"

	"${CURL[@]}" -X POST "${NIAC_URL}/api/v1/simulation/preflight" \
		-H 'Content-Type: application/json' \
		--data-binary "@${out}/${pack}.start.json" >"${out}/${pack}.preflight.json" ||
		die "preflight failed; see ${out}/${pack}.preflight.json"

	"${CURL[@]}" -X POST "${NIAC_URL}/api/v1/simulation" \
		-H 'Content-Type: application/json' \
		--data-binary "@${out}/${pack}.start.json" >"${out}/${pack}.started.json" ||
		die "start failed; see ${out}/${pack}.started.json"
}

version() { "${CURL[@]}" "${NIAC_URL}/__version" | python3 -c "import json,sys;print(json.load(sys.stdin)['version'])"; }

# The report has to name the build that served the scenario, the pack that
# composed it, and the VLAN it rode — none of which is recoverable from the YAML
# afterwards. Physical VLAN is deployment identity and lives here, never in the
# portable pack manifest.
write_provenance() {
	local pack="$1" out="$2"
	"${CURL[@]}" "${NIAC_URL}/__version" >"${out}/version.json"
	"${CURL[@]}" "${NIAC_URL}/api/v1/scenario/packs" >"${out}/packs.json"
	python3 -c "
import hashlib, json, sys

pack_id, out, vlan = sys.argv[1], sys.argv[2], int(sys.argv[3])
build = json.load(open(f'{out}/version.json'))
pack = next(p for p in json.load(open(f'{out}/packs.json')) if p['id'] == pack_id)
manifest = json.load(open(f'{out}/{pack_id}.generated.json'))['manifest']
canonical = json.dumps(manifest, sort_keys=True, separators=(',', ':')).encode()

json.dump({
    'niacVersion': build['version'],
    'niacCommit': build['commit'],
    'uiBuildHash': build['uiBuildHash'],
    'pack': pack_id,
    'packVersion': pack['version'],
    'manifestVersion': pack['manifestVersion'],
    'manifestSha256': hashlib.sha256(canonical).hexdigest(),
    'sessionId': pack_id,
    'physicalVlan': vlan,
}, open(f'{out}/{pack_id}.provenance.json', 'w'), indent=2)
" "$pack" "$out" "$3"
}

if [[ "${1:-}" == "--compare" ]]; then
	pack="${2:-}"
	[[ -n "$pack" ]] || die "usage: $0 --compare <pack-id> [unit-mac]"
	[[ -f "${LAB_OUT}/${pack}.yaml" ]] || die "no ${LAB_OUT}/${pack}.yaml — run without --compare first"
	args=(-config "${LAB_OUT}/${pack}.yaml" -latest)
	[[ -f "${LAB_OUT}/${pack}.provenance.json" ]] &&
		args+=(-provenance "${LAB_OUT}/${pack}.provenance.json")
	[[ -n "${3:-}" ]] && args+=(-unit-mac "$3")
	echo "comparing ${pack} against the latest ready discovery..."
	go run ./tools/linklive-acceptance "${args[@]}" | tee "${LAB_OUT}/${pack}.report.json"
	exit "${PIPESTATUS[0]}"
fi

pack="${1:-}"
[[ -n "$pack" ]] || die "usage: $0 <pack-id> [vlan]"
vlan="${2:-$(vlan_for "$pack")}" || die "unknown pack $pack"
mkdir -p "$LAB_OUT"
CURL+=(-H "X-CSRF-Token: $(csrf_token)")

# A previous build's session under the same id has to go first; the daemon
# refuses a duplicate session id and a stale session is not the thing under test.
"${CURL[@]}" -X DELETE "${NIAC_URL}/api/v1/sessions/${pack}?discardUnsaved=true" -o /dev/null || true

ver="$(version)"
echo "generating ${pack} through the product API (${NIAC_URL})"
manifest="$(generate "$pack" "$LAB_OUT")"
echo "  manifest: ${manifest}"
echo "starting session ${pack} on physical VLAN ${vlan}"
start_session "$pack" "$vlan" "$LAB_OUT"
write_provenance "$pack" "$LAB_OUT" "$vlan"

today="$(date -u +%Y-%m-%d)"
devices="$(python3 -c "import json;print(json.loads('''${manifest}''')['deviceCount'])")"
links="$(python3 -c "import json;print(json.loads('''${manifest}''')['linkCount'])")"

cat <<EOF

  session is up. On the CyberScope:

    1. AutoTest profile          VLAN ${vlan}
    2. Discovery                 clear results FIRST, then run to 100%
                                 (stale inventory reuses the previous run's
                                  vendor/OUI cadence and corrupts the compare)
    3. Upload To Link-Live       upper-right of Discovery
       If VLAN ${vlan} reports buffered / Link-Live unreachable, leave it
       queued and run an outbound profile (EZ Wired) to flush. Only after
       Discovery is complete.

  Apply this metadata in Link-Live immediately after upload:

    Name     NIAC ${pack} | VLAN ${vlan} | ${ver} | ${today}
    Comment  UI-generated NIAC ${pack} pack: ${devices} authored devices,
             ${links} authored links. NIAC ${ver}.
    Tags     NIAC, ${pack}, VLAN-${vlan}, ${ver}, CyberScope, Acceptance

  Then compare:

    $0 --compare ${pack} [unit-mac]

EOF
