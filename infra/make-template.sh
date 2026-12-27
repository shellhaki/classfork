#!/usr/bin/env bash
set -euo pipefail
IMAGE=${1:?usage: make-template.sh IMAGE}
NET=$(vx network create --name lesson --json | jq -r .id)
BOOT=$(vx disk from-image "$IMAGE" --name lesson-boot --json | jq -r .id)
vx disk wait "$BOOT"
M=$(vx machine create "$BOOT" --name lesson --cpus 1 --memory 1G \
    --net "eth0=${NET}" --wait --json -- /opt/classfork/start.sh | jq -r .id)
sleep 5
# Drive the in-memory counter to exactly 42, so every fork answering 43
# proves running memory was copied, not just files.
for i in $(seq 1 42); do
  OUT=$(vx machine exec "$M" -- curl -fsS localhost:8000)
done
echo "42nd response: $OUT"
[[ "$OUT" == *'"visits": 42'* ]] || { echo "counter not at 42"; exit 1; }
POINT=$(vx machine capture "$M" --name lesson-ready --json | jq -r .id)
vx point wait "$POINT"                                # keep the machine running until this ends
echo "template ready: $POINT"
