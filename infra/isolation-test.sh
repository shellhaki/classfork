#!/usr/bin/env bash
# Runs on the server. Takes two live students of the newest class and checks,
# from inside their machines, what they can reach. Changes nothing.
#   sudo bash isolation-test.sh
set -uo pipefail
env=/etc/classfork/api.env
VIRTAX_API=$(sed -n 's/^VIRTAX_API=//p' "$env"); VIRTAX_API_KEY=$(sed -n 's/^VIRTAX_API_KEY=//p' "$env")
export VIRTAX_API VIRTAX_API_KEY
PATH=$PATH:/usr/local/bin:/home/boxd/.local/bin
mapfile -t two < <(sqlite3 /var/lib/classfork/classfork.db \
  "select vx_machine from machines where kind='student' and state='live' order by rowid desc limit 2")
[[ ${#two[@]} == 2 ]] || { echo "needs a class with two live students" >&2; exit 1; }
A=${two[0]} B=${two[1]} bad=0
in_() { local m=$1; shift; vx machine exec "$m" -- "$@" 2>&1; }
say() { if [[ $1 == ok ]]; then echo "PASS $2"; else echo "FAIL $2"; bad=1; fi; }

[[ $(in_ "$A" curl -s -m 10 -o /dev/null -w '%{http_code}' https://example.com) == 200 ]] && say ok "https://example.com works" || say no "https://example.com works"

try='import socket,sys
h,p=sys.argv[1].rsplit(":",1)
try: socket.create_connection((h.strip("[]"),int(p)),4); print("REACHED")
except OSError: print("blocked")'
docker0=$(ip -4 -o addr show docker0 2>/dev/null | awk '{sub("/.*","",$4); print $4}')
gateway=$(ip route | awk '/^default/{print $3; exit}')
for t in "$VIRTAX_API":{22,3000,7400} ${docker0:+"$docker0:22" "$docker0:3000" "$docker0:7400"} \
         "$gateway:22" "$gateway:53" 10.64.0.1:22 10.64.0.1:3000 10.64.0.1:7400 \
         10.255.255.251:7400 10.255.255.251:7480 169.254.169.254:80 100.64.0.1:80 192.168.0.1:80 \
         smtp.gmail.com:25 smtp.gmail.com:587 '[2606:4700:4700::1111]:443'; do
  [[ $(in_ "$A" python3 -c "$try" "$t") == blocked ]] && say ok "$t is blocked" || say no "$t is blocked"
done

# IPv6: only loopback (::1) and link-local (fe80) may be there, as our rules name IPv4.
v6=$(in_ "$A" cat /proc/net/if_inet6 | grep -vE '^(0{31}1|fe80)' || true)
[[ -z "$v6" ]] && say ok "no routed IPv6 address" || say no "no routed IPv6 address: $v6"

address=$(in_ "$B" hostname -I | awk '{print $1}')
in_ "$B" sh -c 'mkdir -p /tmp/iso && echo this-is-B > /tmp/iso/who; cd /tmp/iso; setsid timeout 60 python3 -m http.server 9000 --bind 0.0.0.0 >/dev/null 2>&1 </dev/null & sleep 1'
[[ $(in_ "$B" curl -s -m 5 "http://$address:9000/who") == this-is-B ]] && say ok "B reaches itself on $address" || say no "B reaches itself on $address"
[[ $(in_ "$A" curl -s -m 5 "http://$address:9000/who") != *this-is-B* ]] && say ok "A cannot reach B" || say no "A cannot reach B"
in_ "$B" rm -r /tmp/iso
[[ $bad == 0 ]] && echo "All passed" || echo "Something can be reached that should not be"
exit $bad
