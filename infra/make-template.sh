#!/usr/bin/env bash
set -euo pipefail
IMAGE=${1:?usage: make-template.sh IMAGE}
NET=$(vx network create --name lesson --json | jq -r .id)
BOOT=$(vx disk from-image "$IMAGE" --name lesson-boot --json | jq -r .id)
vx disk wait "$BOOT"
M=$(vx machine create "$BOOT" --name lesson --cpus 1 --memory 1G \
    --net "eth0=${NET}" --wait --json -- /opt/classfork/start.sh | jq -r .id)
sleep 5
vx machine exec "$M" -- curl -fsS localhost:8000      # the shop must answer
POINT=$(vx machine capture "$M" --name lesson-ready --json | jq -r .id)
vx point wait "$POINT"                                # keep the machine running until this ends
echo "template ready: $POINT"
