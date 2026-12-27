# infra — server, lesson image, template, benchmark

This folder is Teammate A's. It holds everything needed to run virtax on one
real server, make the lesson template point (`lesson-ready`), prove forking
works with `vx` alone, and measure forking through our Go SDK.

**Status: run on a real server 2026-12-27** (virtax 0.1.24 on the
boxd 16 vCPU/32 GiB machine `classfork-vm`; fork ladder 1/5/30 and
`cmd/bench -n 30` passed, memory-survives-fork proven at visits=43;
see `docs/results.md`). The text below is the original plan; where it
says untested, results.md now has the real numbers. The Go code in
`internal/machines` and `cmd/bench` was written against the Go SDK at commit
`698c076` and the SDK's fake server; the install steps, Dockerfile and `vx`
commands below are from the machines guide and the virtax docs and are
untested on real hardware. Expect to adjust them on the first server. Any
time or memory number quoted from these steps is meaningless until a real
`cmd/bench` run is saved in `docs/results.md` with the server type and date.

## What's here

| Path | What |
|---|---|
| `lesson/Dockerfile`, `lesson/start.sh`, `lesson/new-identity.sh`, `lesson/shop.py` | The demo lesson image: a tiny shop with a bug, running on `127.0.0.1:8000` with redis. Its visit counter lives only in memory, so a fork showing the same number proves running memory was copied. |
| `make-template.sh` | Builds the `lesson-ready` point from a pushed lesson image. |
| `fork-test.sh` | Forks the template N times with `vx` alone, checks each fork answers, removes what it made. |
| `cluster.toml.example` | Single-node `cluster.toml` draft with placeholders. Start from `./virtax-install init` output instead; see its header. |

## 1. The server

One spare machine — virtax has no uninstall, so don't put it on a machine you
need back.

| Need | Detail |
|---|---|
| Processor | x86-64 with `/dev/kvm`. Bare metal, or a cloud type that supports nested virtualization. |
| Memory | 32 GB or more. virtax may promise up to 2× the server's memory by default, so 30 machines of 1 GiB need at least 16 GB plus room for the teacher and debug copies. |
| Disk | SSD with at least 100 GB free. The starter storage pool alone is 64 GiB. |
| System | Ubuntu 24.04 or 26.04, or Debian 13, with kernel 6.17 or later. Ubuntu 24.04 and Debian 13 ship older kernels — upgrade and reboot first. |
| Access | SSH user with passwordless sudo. |

Check before paying for more than an hour:

```bash
ls -l /dev/kvm        # must exist
uname -r              # must be 6.17 or later
free -h && df -h /
ip route get 1.1.1.1  # note the network card name after "dev" — the worker's `outside`
```

## 2. Install virtax

Follow <https://docs.virtax.dev/setup/install/one-server.md>. Run the
installer **from your own computer**, not on the server.

1. Make an empty folder outside the repository and download
   `virtax-install` as the docs page shows.
2. `./virtax-install init`, choose `1` (single node). Copy the shape and the
   five values from [`cluster.toml.example`](cluster.toml.example): `ssh`,
   `at`, both ranges' `blocks` (`SERVER_IP/32`), the ingress `addresses`,
   and `[cluster.worker] outside`. Leave the `[[control]]`/`[[worker]]`
   names, the pool `file`/`size`, and
   `[cluster.api]`/`[cluster.console]`/`dns` as init wrote them.
3. `./virtax-install up cluster.toml --dry-run`, then the same without
   `--dry-run`.
4. Install `vx`, then connect:

   ```bash
   export VIRTAX_API=SERVER_IP
   export VIRTAX_API_KEY="$(cat .virtax-state/api-key)"
   vx node list
   ```

Safety, non-negotiable:

- `.virtax-state/` holds the cluster keys and the operator API key. Keep it,
  keep it private, keep it out of git (`.gitignore` covers it). Never commit,
  log or print `VIRTAX_API_KEY` or anything in there. Every later `up` needs
  it.
- Firewall: let port 7400 (the virtax API) through only from the machine the
  backend runs on. Never open it to the internet. The installer changes no
  firewall; follow what its warnings name.
- Never remove the point `lesson-ready` during a class. On the real server,
  ask a person before removing a machine, point, disk or network you did not
  make in this task, changing the firewall, rerunning the installer, or
  restarting anything.
- Stuck for more than an hour? Post in `#virtax-bugs` on the boxd Discord
  with the command, what you expected and the full error.

## 3. Make the template

The image must be somewhere the server can download it. A public GitHub
package (ghcr.io) is simplest; put no secrets in it.

```bash
docker build --platform linux/amd64 -t ghcr.io/OWNER/classfork-lesson:1 infra/lesson
docker push ghcr.io/OWNER/classfork-lesson:1
vx node list   # VIRTAX_API / VIRTAX_API_KEY set; jq must be installed
./infra/make-template.sh ghcr.io/OWNER/classfork-lesson:1
```

That boots the image, waits for the shop to answer on `localhost:8000`,
captures it as the point named `lesson-ready`, and leaves the teacher machine
running until the wait ends. The name `lesson-ready` is how the code finds
the template — to change the lesson, remove the old point first so only one
has that name. Every fork gets the template's size (1 CPU, 1 GiB); it cannot
be changed at fork time.

To prove memory survives: ask the shop a few times before capturing so its
counter is well above 1. Every fork must carry on from that number.
`/opt/classfork/new-identity.sh` runs in every fork made by our Go code (via
`internal/machines`), because forks are born with the point's machine ID and
SSH host keys. Students have sudo on purpose — internet rules are enforced
outside the machine, so root inside cannot change them.

## 4. Prove forking with vx alone

These times are one-after-another; a real class forks five at a time. Do not
quote them.

```bash
./infra/fork-test.sh 1
./infra/fork-test.sh 5
./infra/fork-test.sh 30
```

Each line should show the shop answering, and the two `vx cluster totals`
lines show memory before and after. The script removes what it made.

## 5. Benchmark through the Go SDK

Real server only — `cmd/bench` forks, measures and cleans up everything it
made, including on Ctrl+C:

```bash
go run ./cmd/bench -n 1
go run ./cmd/bench -n 5
go run ./cmd/bench -n 30
go run ./cmd/bench -n 50
```

It prints the whole-class time, the middle and slowest single fork, and the
change in RAM promised and really used. Run it against the fake server if
you must, but its memory figures are invented there — only the real server
tells you anything. Save every real result in `docs/results.md` with the
date, server type, memory, kernel and virtax version. Those are the only
numbers we may quote.

## 6. First-server questions (machines guide, section 8)

Answer each on the first real server and record it in `docs/results.md`:

- [ ] Does memory survive a fork? Set the shop counter to 42, fork, read it
      in the fork. (If it goes wrong, ask in Discord — the whole demo rests
      on this.)
- [ ] How much memory is really shared? `cmd/bench -n 30`, then again after
      using the machines for 10 minutes.
- [ ] Is there room for 30 plus extras? Watch for the `no-room` error.
      (Bigger server, or a 512 MiB lesson.)
- [ ] How long does a capture take? Time `CaptureLesson` and
      `ForkForTeacher`; tell Haki so the waiting screen is honest.
- [ ] Do our internet rules work? In a fork: `curl https://example.com`
      works, the server's private address does not. (Fix the rules before
      anyone outside the team joins.)
- [ ] Can two students reach each other? From one fork, connect to the
      other's address. (Stop and fix if yes — a safety problem.)
- [ ] Does the terminal work with internet off?
      `SetInternet(ctx, ref, false)`, then type. (If not, exam mode is cut.)

Errors you will meet: `no-room` (promised memory full — remove old machines:
`vx machine list`), `not-ready` (wait; our code already does),
`point-failed` (capture again, keep the machine running), `network-in-use`
(remove the machine first), `wrong-phase` (stop it first),
`outcome-unknown` (it may have happened — look with list before retrying a
create), `unreachable` (check the server itself).

## 7. Clean up after a bad day

```bash
vx machine list                  # find machines labelled app=classfork
vx machine stop ID --force --wait
vx machine remove ID --disks all # also deletes that machine's disks, for good
```

Check each ID before removing it, and never remove `lesson-ready` during a
class. Restarting the server ends every running machine as if the power was
cut — stop classes first.
