#!/bin/bash
# usage: sudo bash mac-note.sh <lib|home> <released pkg> <new pkg> <caseclient binary>   on a throwaway macOS runner ONLY
# lib: NIAC_LIBRARY_ROOT with another folder name and a slash at the end; home: HOME of its own
set -u; unset SUDO_USER SUDO_UID SUDO_GID SUDO_COMMAND
[ "${GITHUB_ACTIONS:-}" = true ] && [ "$(id -u)" = 0 ] || { echo "only on a GitHub runner, as root"; exit 2; }
W=$1 OLD=$2 NEW=$3 CLIENT=$4
R=/usr/local/niac T=$R/.niac PL=/Library/LaunchDaemons/com.niac.plist PB=/usr/libexec/PlistBuddy
KEYS="Library/Application Support/niac/ssh-host-keys"
export CASEDIR=/Users/Shared/case; mkdir -p $CASEDIR; chmod 700 $CASEDIR; cd $CASEDIR || exit 2
case $W in
lib) MINE=/Users/Shared/own NAME=NIAC_LIBRARY_ROOT VALUE=$MINE/scenarios/ LIB=$MINE/scenarios DD=$MINE/scenarios;;
home) MINE=/Users/Shared/home/.niac NAME=HOME VALUE=/Users/Shared/home LIB=$MINE/library DD=$MINE;;
*) exit 2;;
esac
bad=0
want(){ if eval "$2"; then echo "ok    $1"; else echo "FAIL  $1"; bad=1; fi; }
say(){ sed -E 's/[A-Za-z0-9_-]{40,}/<hidden>/g' | grep -viE 'setup code|code='; }
answers(){ curl -sk --max-time 3 https://localhost:8445/__version | grep -q version; }
gone(){ for _ in $(seq 40); do launchctl print system/com.niac >/dev/null 2>&1 || return; sleep 1; done; echo "  the service is still loaded"; bad=1; }
stop(){ launchctl bootout system/com.niac 2>/dev/null; gone; }
start(){ launchctl bootstrap system $PL; for _ in $(seq 60); do answers && return; sleep 1; done; }
own(){ $PB -c "Delete :EnvironmentVariables:$NAME" $PL >/dev/null 2>&1; $PB -c "Add :EnvironmentVariables:$NAME string $VALUE" $PL; }
key(){ local k; k=$(ssh-keyscan -T 8 -t ed25519 10.20.0.10 2>/dev/null | awk '{print $3}'); if [ -n "$k" ]; then echo "$k" | shasum -a 256 | cut -c1-12; else echo NONE; fi; }
cert(){ echo | openssl s_client -connect localhost:8445 2>/dev/null | openssl x509 -noout -fingerprint -sha256 | cut -d= -f2 | cut -c1-29; }
sums(){ (cd "$1" && find . -type f ! -name '*.log' ! -name '*.lock' ! -name '*.db*' -exec shasum {} + | sort -k2); }

cat > clinic.yaml <<'Y'
devices:
  - name: clinic-srv-01
    type: server
    mac: "00:1A:2B:20:00:16"
    ips:
      - "10.20.0.10"
    ssh:
      enabled: true
Y
cat > sim.py <<'Y'
import json,ssl,sys,urllib.request,urllib.error
t=json.load(open(sys.argv[1]))['token']; b=json.dumps({'sessionId':'clinic','interface':'feth0','configData':open('clinic.yaml').read()}).encode()
C=ssl._create_unverified_context(); A={'Authorization':'Bearer '+t}
q=json.load(urllib.request.urlopen(urllib.request.Request('https://localhost:8445/api/v1/csrf-token',headers=A),context=C)); q=q.get('token') or q.get('csrfToken')
r=urllib.request.Request('https://localhost:8445/api/v1/simulation',data=b,method='POST',headers={**A,'Content-Type':'application/json','X-CSRF-Token':q})
try: print('  simulation started',urllib.request.urlopen(r,context=C).status)
except urllib.error.HTTPError as e: print('  simulation refused',e.code,e.read().decode()[:300])
Y
umask 077; openssl rand -base64 21 > mine.pw; openssl rand -base64 21 > other.pw; umask 022
ifconfig feth0 create; ifconfig feth1 create; ifconfig feth0 peer feth1; ifconfig feth0 up; ifconfig feth1 inet 10.20.0.5/24 up

echo "== $W, macOS $(sw_vers -productVersion): the released version on the operator's own directory"
installer -pkg "$OLD" -target / | tail -1; stop
niac attachment-policy add feth0=direct 2>&1 | say | tail -1
mkdir -p $LIB/networks; cp clinic.yaml $LIB/networks/clinic.yaml
env "$NAME=$VALUE" $R/niac setup --data-dir $DD --username operator --password-stdin --updates off < mine.pw 2>&1 | say | tail -1
own; start; want "it answers" answers
python3 sim.py $DD/cli/token; sleep 6; K1=$(key); C1=$(cert); echo "  device key $K1, certificate $C1"
find "$MINE" "${VALUE%/}" $R /var/root "/Users" -type d -name ssh-host-keys 2>/dev/null | sort -u | sed 's/^/  keys in: /'
stop; echo "  $DD: $(ls -A $DD | tr '\n' ' ')"

echo "== another account in the package's directory"
$PB -c "Delete :EnvironmentVariables:$NAME" $PL; $PB -c "Print :EnvironmentVariables" $PL | sed 's/^/  /'
[ $W = home ] && $PB -c "Add :EnvironmentVariables:HOME string $R" $PL 2>/dev/null
(cd $R && HOME=$R ./niac setup --username other --password-stdin --updates off < $CASEDIR/other.pw) 2>&1 | say | tail -1
HOME=$R $R/niac token create --name theirs --scope admin --token-file $T/tokens.json 2>/dev/null | tail -1 > theirs.tok
HISTORY=$T; [ "$W" = home ] && HISTORY=$MINE # with a HOME of its own the service kept its history there
DB=$HISTORY/niac.db "$CLIENT" -test.run TestAddRun || bad=1
$PB -c "Add :EnvironmentVariables:NIAC_API_TOKEN_FILE string $T/tokens.json" $PL; start; want "it answers" answers
"$CLIENT" -test.run 'TestCase$' -test.v > c.log 2>&1 & CP=$!
for _ in $(seq 60); do [ -e filled ] && break; sleep 1; done; grep '^  ' c.log; [ -e filled ] || { cat c.log | say; bad=1; }
stop; $PB -c "Delete :EnvironmentVariables:NIAC_API_TOKEN_FILE" $PL; own; start; want "it answers" answers; sleep 5; stop
sums "$MINE" > before # the release before writes there until it has ended

echo "== the new package"
installer -pkg "$NEW" -target / | tail -1; for _ in $(seq 60); do answers && break; sleep 1; done
want "the package wrote its own launchd file" "! grep -q '$VALUE' $PL"
sums "$MINE" | diff before - && echo "ok    nothing in the operator's directory changed" || bad=1
stop; cp $PL package.plist; own; launchctl bootstrap system $PL; sleep 25
want "with the setting again it stays down" '! answers'
launchctl print system/com.niac | grep -E '^	(state|runs|last exit code)'
want "the log says why" "tail -5 $R/logs/niac.error.log | grep -qE 'of its own|account is in the library'"
tail -5 $R/logs/niac.error.log | say | grep -E 'of its own|account is in the library' | tail -1 | cut -c1-600

echo "== the steps of the note"
launchctl bootout system/com.niac; gone
$PB -c "Delete :EnvironmentVariables:$NAME" $PL
if [ $W = home ]; then cp package.plist $PL; else
 (cd $LIB && for f in * .[!.]*; do [ -e "$f" ] || continue; case $f in drafts|networks|pcaps|profiles|walks) ;; *) mv "$f" $MINE/;; esac; done)
 [ -e $MINE/library ] && { echo "  a library is there already: $(ls -A $MINE/library | tr '\n' ' ')"; mv $MINE/library $MINE/library.away; }
 mv $LIB $MINE/library; fi
want "the launchd file is the package's again" "cmp -s <(plutil -convert xml1 -o - $PL) <(plutil -convert xml1 -o - package.plist)"
sh -c "cd /usr/local/niac/.niac && cp -an niac.db configs $MINE/" 2>&1 | sed 's/^/  /'
mv /usr/local/niac/.niac /usr/local/niac/.niac.before; cp -Rp $MINE /usr/local/niac/.niac || bad=1
if [ $W = home ]; then sh -c "d=\"$KEYS\"; mkdir -p \"/usr/local/niac/\$d\" && cp -Rp \"$VALUE/\$d/.\" \"/usr/local/niac/\$d/\"" || bad=1; fi
start; want "it runs" answers; sleep 5
python3 sim.py $T/cli/token; sleep 6; K2=$(key); C2=$(cert)
want "the certificate is the old one ($C2)" "[ -n '$C1' ] && [ '$C1' = '$C2' ]"
want "the device shows its old key ($K1, now $K2)" "[ '$K1' != NONE ] && [ '$K1' = '$K2' ]"
touch check; wait $CP || bad=1; grep '^  ' c.log | tail -n +2
want "the other account's password, passkey and token do nothing" "grep '^  other' c.log | tail -1 | grep -qE 'password 401 .*passkey 40[0-9], token 401'"
want "the operator signs in with only the password" "grep -q 'operator: password 200 (TOTP asked: false)' c.log"
want "the scenario is listed" "grep -q \"operator's scenario: true\" c.log"
want "the run history is there" "grep -q 'old run: true' c.log"
want "setup is not offered" "[ \"\$($R/niac setup link --wait 20s >/dev/null 2>&1; echo \$?)\" = 3 ]"
echo "== $W done, failed: $bad"; exit $bad
