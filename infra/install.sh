#!/usr/bin/env bash
# Runs on the server, called by deploy.sh. Goes back to the last version if the
# new one does not answer. Never touches virtax or any student machine.
set -euo pipefail
from=${1:?usage: install.sh FOLDER}
app=/opt/classfork
[[ -s /etc/classfork/api.env ]] || { echo "missing /etc/classfork/api.env, see infra/DEPLOY.md" >&2; exit 1; }

# 401 means that the API is up and asks for a sign-in.
healthy() {
  for _ in $(seq 20); do
    [[ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/api/classes)" == 401 ]] && return 0
    sleep 1
  done
  return 1
}

mkdir -p "$app/bin" "$app/apps/web"
rm -rf "$app/previous"
mkdir "$app/previous"
[[ -e $app/bin/api ]] && cp -a "$app/bin/api" "$app/previous/api"
[[ -e $app/apps/web/dist ]] && cp -a "$app/apps/web/dist" "$app/previous/dist"

install -m 755 "$from/api" "$app/bin/api.new"
mv -f "$app/bin/api.new" "$app/bin/api" # a running file can be replaced, not written to
rm -rf "$app/apps/web/dist"
cp -R "$from/dist" "$app/apps/web/dist"
chown -R root:root "$app"
chmod -R a+rX "$app"
install -m 644 "$from/classfork-api.service" /etc/systemd/system/classfork-api.service
systemctl daemon-reload
systemctl enable --quiet classfork-api
systemctl restart classfork-api

if healthy; then
  echo "running version $(cat "$from/version")"
  exit 0
fi

echo "the new version does not answer. Its last log lines:" >&2
journalctl -u classfork-api -n 20 --no-pager >&2 || true
if [[ -e $app/previous/api ]]; then
  mv -f "$app/previous/api" "$app/bin/api"
  rm -rf "$app/apps/web/dist"
  [[ -e $app/previous/dist ]] && mv "$app/previous/dist" "$app/apps/web/dist"
  systemctl restart classfork-api
  healthy && echo "went back to the last version" >&2
fi
exit 1
