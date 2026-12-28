#!/usr/bin/env bash
# Sets the teacher password on the server and restarts the API. Student machines
# keep running. Takes it from TEACHER_PASSWORD, or asks. Never shows it.
#
#   ./infra/password.sh classfork
#   envi run -- ./infra/password.sh classfork
set -euo pipefail
VM=${1:?usage: password.sh MACHINE}
[[ -n "${TEACHER_PASSWORD:-}" ]] || { read -rsp "New teacher password: " TEACHER_PASSWORD; echo; }
[[ ${#TEACHER_PASSWORD} -ge 8 && "$TEACHER_PASSWORD" != *[$'\n\r"\\\'']* ]] ||
  { echo "Use at least 8 characters, without quotes or backslashes." >&2; exit 1; }
printf '%s\n' "$TEACHER_PASSWORD" | ssh "$VM.boxd" 'sudo bash -c "
  set -euo pipefail
  IFS= read -r password
  cd /etc/classfork
  umask 077
  { grep -v ^TEACHER_PASSWORD= api.env; printf \"TEACHER_PASSWORD=%s\n\" \"\$password\"; } > api.env.new
  mv -f api.env.new api.env
  systemctl restart classfork-api
  for i in \$(seq 20); do
    [[ \$(curl -s -o /dev/null -w %{http_code} http://127.0.0.1:3000/api/classes) == 401 ]] && exit 0
    sleep 1
  done
  exit 1"' && echo "password set on $VM" || { echo "the API did not come back, look at: ssh $VM.boxd sudo journalctl -u classfork-api -n 50" >&2; exit 1; }
