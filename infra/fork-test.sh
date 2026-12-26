#!/usr/bin/env bash
# Forks the template N times with vx alone, checks each fork's memory, and removes them.
set -euo pipefail
N=${1:-30}
POINT=$(vx point list --json | jq -r '.points[] | select(.name == "lesson-ready") | .id')
DISK=$(vx point get "$POINT" --json | jq -r '.disks[] | select(.name == "boot") | .disk')
[[ -n "$POINT" && "$DISK" == dsk_* ]] || { echo "template not found: look at the JSON"; exit 1; }
NET=$(vx network create --name fork-test --json | jq -r .id)
MADE=()
clean() {
  for M in "${MADE[@]}"; do
    vx machine stop "$M" --force --wait && vx machine remove "$M" --disks all
  done
  vx network remove "$NET"
}
trap clean EXIT
vx cluster totals
for i in $(seq "$N"); do
  from=$(date +%s%3N)
  COPY=$(vx disk copy "$DISK" --name "fork-test-$i" --json | jq -r .id)
  vx disk wait "$COPY"
  M=$(vx machine create "$COPY" --point "$POINT" --name "fork-test-$i" \
      --net "eth0=${NET}" --egress 'eth0=none' --wait --json | jq -r .id)
  MADE+=("$M")
  echo "fork $i: $(( $(date +%s%3N) - from )) ms, $(vx machine exec "$M" -- curl -fsS localhost:8000)"
done
vx cluster totals
