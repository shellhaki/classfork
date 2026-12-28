#!/usr/bin/env bash
# Builds Classfork on this computer and puts it on the boxd machine.
# Usage: ./infra/deploy.sh        (VM=other-name ./infra/deploy.sh for another machine)
set -euo pipefail
cd "$(dirname "$0")/.."
VM=${VM:-classfork-vm}

if [[ -n "$(git status --porcelain)" ]]; then
  echo "Commit your changes first, so we always know what is live." >&2
  exit 1
fi

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

npm --prefix apps/web ci
npm --prefix apps/web run build
[[ -s apps/web/dist/index.html ]] || { echo "the web build made no index.html" >&2; exit 1; }
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$out/api" ./cmd/api
cp -R apps/web/dist "$out/dist"
cp cmd/api/classfork-api.service infra/install.sh "$out/"
git rev-parse --short HEAD > "$out/version"

# COPYFILE_DISABLE keeps macOS from adding its own ._ files.
COPYFILE_DISABLE=1 tar --no-xattrs -czf "$out/classfork.tgz" -C "$out" api dist classfork-api.service install.sh version
boxd machine cp "$out/classfork.tgz" "$VM:/home/boxd/classfork.tgz"
boxd machine exec "$VM" -- bash -c 'set -e; d=$(mktemp -d); tar -xzf /home/boxd/classfork.tgz -C "$d"; sudo bash "$d/install.sh" "$d"; rm -rf "$d"'
echo "live: https://$VM.boxd.sh"
