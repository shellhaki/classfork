#!/usr/bin/env bash
# Runs on the server, as root. Lists everything Classfork classes left behind.
# With --yes it removes all of it and starts the API with an empty database.
#
#   boxd machine cp infra/clean-classes.sh classfork-vm:/home/boxd/clean-classes.sh
#   boxd machine exec classfork-vm -- sudo bash /home/boxd/clean-classes.sh
#
# It ends every class. Never run it with --yes during a lesson.
set -euo pipefail
yes=${1:-}
[[ -z "$yes" || "$yes" == --yes ]] || { echo "usage: clean-classes.sh [--yes]" >&2; exit 2; }
env=/etc/classfork/api.env
[[ -r $env ]] || { echo "cannot read $env: run this with sudo" >&2; exit 1; }
VIRTAX_API=$(sed -n 's/^VIRTAX_API=//p' "$env")
VIRTAX_API_KEY=$(sed -n 's/^VIRTAX_API_KEY=//p' "$env")
export VIRTAX_API VIRTAX_API_KEY
PATH=$PATH:/usr/local/bin:/home/boxd/.local/bin
command -v vx >/dev/null && command -v jq >/dev/null || { echo "needs vx and jq" >&2; exit 1; }

# The label decides, and the two names of the template are refused as well.
# KIND is machine, network or point. Prints "id name" lines.
ours() {
  vx "$1" list --label app=classfork --json | jq -r --arg all "$1s" '
    .[$all][] | select(.labels.app == "classfork")
              | select(.name != "lesson" and .name != "lesson-ready")
              | "\(.id) \(.name)"'
}

for kind in machine network point; do
  list=$(ours "$kind")
  echo "$kind: $(grep -c . <<<"$list" || true)"
  [[ -z "$list" ]] || sed 's/^/  /' <<<"$list"
done
if [[ -z "$yes" ]]; then
  echo "Nothing was removed. Add --yes to remove all of this."
  exit 0
fi

failed=0
systemctl stop classfork-api
while read -r id _; do
  [[ -n "$id" ]] || continue
  vx machine stop "$id" --force --wait >/dev/null || true # it may be stopped already
  vx machine remove "$id" --disks all >/dev/null || failed=1
done <<<"$(ours machine)"
for kind in network point; do
  while read -r id _; do
    [[ -n "$id" ]] || continue
    vx "$kind" remove "$id" >/dev/null || failed=1
  done <<<"$(ours "$kind")"
done

# The database names machines that are gone now. Keep it, but out of the way.
db=/var/lib/classfork
old=$db/old-$(date +%Y%m%d-%H%M%S)
mkdir -p "$old"
find "$db" -maxdepth 1 -name 'classfork.db*' -exec mv {} "$old/" \;
systemctl start classfork-api

for kind in machine network point; do
  left=$(ours "$kind")
  [[ -z "$left" ]] || { echo "still here, $kind: $left" >&2; failed=1; }
done
[[ $failed == 0 ]] && echo "All classes removed. The API started with an empty database."
exit "$failed"
