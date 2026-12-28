#!/usr/bin/env bash
# Sets up everything on one boxd machine, from this computer: virtax, the lesson,
# the secrets file and Classfork itself. Steps that are already done are skipped,
# so run it again after a failure, or on a machine that has virtax already.
#
#   ./infra/setup.sh classfork --new                       make the machine too (costs credits)
#   ./infra/setup.sh classfork                             use a machine that exists
#   STATE=~/virtax-classfork ./infra/setup.sh classfork-vm   virtax is on it; its keys are in STATE
#
# Needs: Go, Node, jq and the boxd CLI, signed in. SIZE="8 32G" picks a larger new machine.
set -euo pipefail
cd "$(dirname "$0")/.."
VM=${1:?usage: setup.sh MACHINE [--new]}
STATE=${STATE:-$HOME/virtax-$VM}
SIZE=${SIZE:-4 16G}
IMAGE=${IMAGE:-ghcr.io/shellhaki/classfork-lesson:1}
VIRTAX=0.1.24
RELEASES=https://storage.googleapis.com/virtax-releases

step() { printf '\n== %s\n' "$*"; }
stop() { printf '%s\n' "$*" >&2; exit 1; }
on() { ssh -o ConnectTimeout=30 "$VM.boxd" "$@"; }

for tool in go npm jq boxd ssh; do command -v $tool >/dev/null || stop "install $tool first"; done
[[ -z "$(git status --porcelain)" ]] || stop "Commit your changes first, so we always know what is live."

step "Machine"
if ! boxd machine get "$VM" >/dev/null 2>&1; then
  [[ ${2:-} == --new ]] || stop "There is no machine called $VM. Add --new to make one. It costs credits while it runs."
  read -r cpus memory <<<"$SIZE"
  boxd machine new "$VM" --vcpu "$cpus" --memory "$memory" --label app=classfork
  made=1
fi
boxd ssh-config-sync >/dev/null
on 'test -c /dev/kvm' || stop "cannot reach $VM over ssh, or it has no /dev/kvm"
boxd machine config set "$VM" bot-protection off >/dev/null # its check page would stand in front of ours
boxd machine proxy set-port --vm "$VM" --port 3000 >/dev/null
[[ -z ${made:-} ]] || boxd machine config set "$VM" auto-hibernate.timeout 3600 >/dev/null

step "Packages"
on 'dpkg -s linux-headers-$(uname -r) dkms jq sqlite3 >/dev/null 2>&1 || {
  export DEBIAN_FRONTEND=noninteractive
  sudo -E apt-get update -qq && sudo -E apt-get install -y -qq linux-headers-$(uname -r) dkms jq sqlite3 >/dev/null 2>&1; }'

step "virtax"
address=$(on "ip -4 route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p'")
card=$(on "ip -4 route get 1.1.1.1 | sed -n 's/.* dev \([^ ]*\).*/\1/p'")
[[ -n "$address" && -n "$card" ]] || stop "cannot find the machine's own address"
if on 'systemctl is-active -q virtax-control'; then
  echo "already installed"
  [[ -s $STATE/.virtax-state/api-key ]] || on 'sudo test -s /etc/classfork/api.env' ||
    stop "virtax is on $VM, but its key is not in $STATE/.virtax-state. Set STATE to the folder it was installed from."
else
  # The folder holds the cluster's keys. Keep it: every later virtax-install needs it.
  mkdir -p "$STATE" && chmod 700 "$STATE"
  (
    cd "$STATE"
    [[ -x virtax-install ]] || { curl -fsSL $RELEASES/install-virtax-install.sh -o install.sh; VIRTAX_VERSION=$VIRTAX sh install.sh >/dev/null; }
    [[ -e cluster.toml ]] || ./virtax-install init --example single-node >/dev/null
    A=$address C=$card H=$VM.boxd V=$VIRTAX perl -0pi -e '
      s/^version = ".*?"/version = "$ENV{V}"/m; s/^ssh = ".*?"/ssh = "$ENV{H}"/m; s/^at = ".*?"/at = "$ENV{A}"/m;
      s/^blocks = .*$/blocks = ["$ENV{A}\/32"]/mg; s/^addresses = .*$/addresses = ["$ENV{A}"]/m;
      s/^outside = ".*?"/outside = "$ENV{C}"/m; s/^size = ".*?"/size = "48GiB"/m' cluster.toml
    ./virtax-install up cluster.toml > up.log 2>&1 || { tail -20 up.log >&2; exit 1; }
    grep 'is up!' up.log
  ) || stop "virtax did not install. The whole log is in $STATE/up.log"
fi
on "PATH=\$PATH:~/.local/bin command -v vx >/dev/null || { curl -fsSL $RELEASES/install-vx.sh -o /tmp/vx.sh && VIRTAX_VERSION=$VIRTAX sh /tmp/vx.sh >/dev/null; }"

step "Internet for student machines"
# Docker drops forwarded packets by default, and that includes theirs.
if on 'systemctl is-active -q docker && ! systemctl is-active -q classfork-virtax-forward'; then
  on 'sudo tee /etc/systemd/system/classfork-virtax-forward.service >/dev/null' <<'UNIT'
[Unit]
Description=Let Classfork student machines through Docker's FORWARD policy
After=docker.service
Requires=docker.service
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/sbin/iptables -I DOCKER-USER -s 10.64.0.0/10 -j ACCEPT
ExecStart=/usr/sbin/iptables -I DOCKER-USER -d 10.64.0.0/10 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
[Install]
WantedBy=multi-user.target
UNIT
  on 'sudo systemctl daemon-reload && sudo systemctl enable -q --now classfork-virtax-forward'
fi

step "Secrets file"
fresh=
if ! on 'sudo test -s /etc/classfork/api.env'; then
  # The key goes from file to file and is never on a command line or a screen.
  on "ADDRESS=$address bash -c '
    set -euo pipefail
    key=\$(cat); [[ -n \$key ]]
    id classfork >/dev/null 2>&1 || sudo useradd --system --home /opt/classfork --shell /usr/sbin/nologin classfork
    sudo mkdir -p /etc/classfork
    sudo install -m 600 /dev/null /etc/classfork/api.env
    # virtax promises at most twice the memory. Keep 4 GiB for the lesson, the teacher and copies.
    room=\$(awk \"/MemTotal/{print int(\\\$2 / 1048576 * 2) - 4}\" /proc/meminfo)
    { echo MACHINES=virtax; echo VIRTAX_API=\$ADDRESS; echo VIRTAX_API_KEY=\$key
      echo TEACHER_PASSWORD=\$(openssl rand -hex 16); echo SECURE_COOKIES=1
      echo MAX_STUDENTS=\$((room < 40 ? room : 40)); } | sudo tee /etc/classfork/api.env >/dev/null
  '" < "$STATE/.virtax-state/api-key"
  fresh=1
fi

step "Lesson"
tar --no-xattrs -cz -C infra make-template.sh | on "tar -xz -C /tmp && sudo IMAGE=$IMAGE HOME=\$HOME bash -c '
  set -euo pipefail
  export VIRTAX_API=\$(sed -n s/^VIRTAX_API=//p /etc/classfork/api.env) VIRTAX_API_KEY=\$(sed -n s/^VIRTAX_API_KEY=//p /etc/classfork/api.env)
  export PATH=\$PATH:/usr/local/bin:\$HOME/.local/bin
  if vx point list --json | jq -e \".points[]? | select(.name == \\\"lesson-ready\\\")\" >/dev/null; then echo \"already there\"
  else bash /tmp/make-template.sh \$IMAGE; fi'"

step "Classfork"
VM=$VM ./infra/deploy.sh

cat <<DONE

$VM is set up: https://$VM.boxd.sh
- Teacher password: ${fresh:+a random one for now. }./infra/password.sh $VM sets yours.
- It sleeps after an hour without visitors, and wakes when somebody opens it. To keep it awake
  (it then costs credits day and night):  boxd machine config set $VM auto-hibernate.timeout 0
DONE
