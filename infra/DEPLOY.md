# Deploying Classfork

Everything runs on one boxd machine: virtax, the student machines, and one Go program that serves both the API and the web page.

```
phone or laptop -> https://classfork-vm.boxd.sh -> API on port 3000 -> virtax on port 7400 -> student machines
```

boxd gives us the HTTPS address and passes WebSockets through, so there is no nginx, certificate or domain to set up.

## The short way

`infra/setup.sh` sets up a machine, and skips every step that is already done. It was used to build https://classfork.boxd.sh from nothing on 28 December 2026, in 3 minutes.

```bash
./infra/setup.sh classfork --new      # makes the boxd machine too, which costs credits
./infra/password.sh classfork         # sets the teacher password, asks for it
```

On `classfork-vm`, virtax and the lesson are already there. Copy the folder virtax was installed from (`~/virtax-classfork`, private) to your computer first. The script reads the key from it, and does not reinstall virtax or remake the lesson:

```bash
STATE=~/virtax-classfork ./infra/setup.sh classfork-vm
./infra/password.sh classfork-vm
```

It has not been run on `classfork-vm` yet. After that, `VM=NAME ./infra/deploy.sh` puts a new version live.

The rest of this page is the same thing by hand, for `classfork-vm`, and what to do when something is wrong.

## 1. Your computer (once)

You need Go, Node and the boxd CLI.

```bash
curl -fsSL https://boxd.sh/downloads/install.sh | sh
boxd auth login
boxd machine list          # classfork-vm must be here
```

If it is not in the list, ask Teammate A to share the machine with you.

## 2. The machine's settings (once)

```bash
boxd machine config set classfork-vm auto-suspend.timeout 0
boxd machine config set classfork-vm auto-hibernate.timeout 0
boxd machine config get classfork-vm bot-protection
boxd machine proxy list --vm classfork-vm
boxd machine proxy set-port --vm classfork-vm --port 3000
```

- **Sleep is safe, and saves credits.** On 28 December 2026 we hibernated a server with a live class and woke it a minute later. Every student machine carried on with its counter intact, and the page answered in 1.3 s. We have not tried a sleep of many hours. The live machine hibernates after an hour with no visitors.
- For the video and for judging, turn sleep off with the two `timeout 0` lines above. Then it costs about $2 a day for 4 vCPU and 16 GB, so watch the balance.
- If bot protection says `on`, set it to `off`: `boxd machine config set classfork-vm bot-protection off`. Otherwise a check page stands in front of ours, and scripts get a 503.
- If `proxy list` shows that port 8000 is already used for something, ask Teammate A before changing it.

## 3. The secrets (once, by Teammate A)

Teammate A does this because he already has the virtax key. **Never send the key in a chat, and never paste it to an agent.**

```bash
boxd connect classfork-vm
```

Then, on the machine:

```bash
ip -br -4 addr                  # the server's own address, 10.50.233.207 on 27 December
openssl rand -hex 16            # use this as the teacher password, and send it to the team privately
sudo useradd --system --home /opt/classfork --shell /usr/sbin/nologin classfork
sudo mkdir -p /etc/classfork
sudo touch /etc/classfork/api.env
sudo chmod 600 /etc/classfork/api.env
sudo nano /etc/classfork/api.env
```

The file holds these lines, with no quotes and no spaces around `=`:

```
MACHINES=virtax
VIRTAX_API=10.50.233.207
VIRTAX_API_KEY=the key from .virtax-state/api-key
TEACHER_PASSWORD=the password made above
SECURE_COOKIES=1
MAX_STUDENTS=40
```

`VIRTAX_API` is only the address: no `http://` and no port.

## 4. Deploy (every time)

From the repository on your computer, with everything committed:

```bash
./infra/deploy.sh
```

It builds the web page and the API, copies them over and restarts the API. If the new version does not answer, it goes back to the last one by itself. Student machines keep running during a deploy, and their terminals reconnect.

## 5. Check it

Open https://classfork-vm.boxd.sh on a laptop and on a phone using mobile data. Then:

```bash
pip install requests websockets
read -rs TEACHER_PASSWORD && export TEACHER_PASSWORD
CLASSFORK_URL=https://classfork-vm.boxd.sh python3 infra/check.py
```

It plays a teacher and 9 students, and must end with `All passed`. It leaves about 10 machines running, so do step 6 after it.

## 6. Clear old classes

There is no "delete class" button. Every test class keeps its machines, and each one takes 1 GiB of what virtax may promise. About 60 fit in all, so two old classes of 30 fill the server and the next fork fails with `no-room`.

Use `infra/clean-classes.sh`. Without `--yes` it only shows what it would remove. **It ends every Classfork class, so never run it during a lesson.**

## When something is wrong

First look at the log: `boxd machine exec classfork-vm -- sudo journalctl -u classfork-api -n 50 --no-pager`

| You see | Do this |
|---|---|
| The page does not open | `boxd machine list`: is it running? `boxd machine proxy list --vm classfork-vm`: is it port 3000? |
| "virtax connection failed" in the log | `VIRTAX_API` must be a bare address, and the key must not be empty |
| Pages work, but creating a class ends in an error | The API cannot reach virtax. Compare `VIRTAX_API` with `ip -br -4 addr`, and ask Teammate A to run `vx node list` |
| Sign-in works, but terminals never connect | The proxy may be changing the `Host` header. Do not turn the Origin check off. Allow exactly `classfork-vm.boxd.sh` in `websocket.Accept` |
| Signed out straight after signing in | Use the `https://` address. `SECURE_COOKIES=1` needs it |
| Forks fail with `no-room` | Step 6 |
| Students have no internet | Teammate A's `classfork-virtax-forward.service` must be running |

## Before the video and the final submission

1. Clear old classes, then run one full lesson with real phones.
2. Check the boxd credits.
3. After that, deploy nothing you do not have to.
