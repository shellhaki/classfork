# Results

## 2048 by forking, on classfork-vm (boxd 16 vCPU / 32 GiB), 2027-01-01

`cmd/futures` on the server itself, with virtax 0.1.24 and 1 CPU and 1 GiB for
each machine: `./futures -rounds 120 -wide 24`. Two runs, one after the other.
The second used `-record`, and its recording is `docs/futures-run.jsonl.gz`.

| | first run | second run, recorded |
|---|---|---|
| reached 2048 | yes | yes |
| generations | 51 | 49 |
| forks | 1,224 | 1,176 |
| failed forks | 0 | 0 |
| went back to an earlier moment | 0 times | 0 times |
| time | 267 s | 257 s |
| server RAM in use, first sample | 1705 MiB | 2140 MiB |
| server RAM in use, peak | 3010 MiB | 3221 MiB |

- The game's process ID and start time never changed from the first machine to
  the last. The program checks the best fork of each generation and stops if
  they differ.
- Afterwards only the template machine, its point and its network were left.
- Going back to an earlier moment was not needed, so on a real server it is
  not tested. The tests cover it with real game processes and no machines.

### A class of 24

The web app on the same server, for the clips in the video. All 24 students
were live 2.7 s after the teacher confirmed, as seen by the teacher's browser.
One fork took 0.4 to 0.6 s. The teacher's counter said 49 and a student who
joined later read 50. The phone in the video is a browser with a phone's
screen size. The app was reached through a tunnel, so pages say `localhost`.

---

## virtax on classfork-staging (boxd 4 vCPU / 16 GB), 2026-12-28

Server: boxd machine `classfork-staging`, 4 vCPU (AMD EPYC), 15.6 GiB RAM,
Ubuntu 24.04, kernel `6.18.0-boxd6`, virtax 0.1.24 on one node. Every machine
has 1 CPU and 1 GiB. Classfork commit `be31188`.

### Benchmark

Run on the server itself, one after another:
`./bench -n N -work`, five forks at a time. A template machine was running
throughout, and is part of "before forks".

| | n=1 | n=5 | n=24 | n=28 |
|---|---|---|---|---|
| capture lesson | 69 ms | 65 ms | 72 ms | 76 ms |
| whole class | 210 ms | 543 ms | 2.395 s | 2.969 s |
| one fork, middle | 210 ms | 467 ms | 457 ms | 511 ms |
| one fork, slowest | 210 ms | 543 ms | 648 ms | 771 ms |
| RAM promised | 1 GiB | 5 GiB | 24 GiB | 28 GiB |
| server RAM in use, before forks | 1699 MiB | 1714 MiB | 1729 MiB | 1729 MiB |
| server RAM in use, 15 s after forks | 1743 MiB | 1805 MiB | 2115 MiB | 2196 MiB |
| server RAM in use, during work | 1804 MiB | 2106 MiB | 3570 MiB | 3877 MiB |

- "In use" is `MemTotal` minus `MemAvailable` from the server's
  `/proc/meminfo`. Earlier runs used the figure virtax reports. virtax passes
  that on only after a big change: with 24 forks it stayed at 1709 MiB for
  87 seconds while the server had gone to 3202 MiB. That is why the 0.00 GiB
  figures of 27 December below must not be quoted.
- "Work" means that every fork holds 50 MiB of random data, edits files and
  runs a small Python program (the workload in `cmd/bench/main.go`).
- "Before forks" was read before the capture, with the bench's own teacher
  machine already running.
- 30 forks were not tried here: virtax may promise twice the server's memory,
  about 31 GiB, and the template and teacher need 2 of those.
- One run each. Runs earlier the same day gave 2.39, 2.40 and 2.47 s for n=24.

### A class through the web address

`python3 infra/class_test.py 27 10` from a laptop, over HTTPS:

```
teacher's counter: 43
27 of 27 live in 3.7 s, as seen by this client. One fork: middle 474 ms, slowest 725 ms
27 of 27 terminals, all at once, carried on at 44
10 rounds of stuck, debug, remove copy and reset: 50 of 50 checks passed
```

The same test with 27 students and 5 rounds passed on the live machine,
`classfork` (also 4 vCPU and 16 GB, built by `infra/setup.sh`): all live in
3.6 s, one fork 511 ms in the middle and 661 ms at the slowest, 25 of 25
checks. The isolation test passed there too.

A run with 24 students earlier that day also passed. Afterwards 25 machines,
25 networks and 1 point existed: nothing was left over from the 10 rounds.

The picture in the README is a third class, of 28, on the same server. It
showed 30.0 GiB promised and 2.1 GiB used while the machines were idle.

### Sleep

`boxd machine hibernate` on the staging server with a teacher and 3 students
live, 60 seconds of sleep, then a page request: HTTP 200 after 1.3 s. All four
in-memory counters carried on (44, 45, 45, 45 before; 45, 46, 46, 46 after).
One run. A sleep of hours was not tried.

### Isolation

`sudo bash infra/isolation-test.sh`, from inside two students' machines: all
23 checks passed. `https://example.com` works. Blocked: the server's own
addresses on ports 22, 3000 and 7400, the server's gateway, virtax's internal
addresses, cloud metadata, private ranges, mail ports 25 and 587, and IPv6.
One student cannot reach the other's machine.

This replaces "not yet tested" in the notes of 27 December below.

### In a browser

Chromium, against the same server: the teacher's counter carried on in two
students' terminals, `vim` survived a resize and a page refresh, and a restart
of the API with `vim` open kept the text and the terminal carried on without a
refresh.

### Not tested

A real phone, a class of real people, 30 or more students through the web app,
and `classfork-vm` with this version. The staging server was removed afterwards.

---

## virtax on classfork-vm (boxd 16 vCPU / 32 GiB, Frankfurt), 2026-12-27

Server: boxd machine `classfork-vm`, 16 vCPU, 31.4 GiB RAM, 98G disk
(86G free before install), Ubuntu 24.04.5, kernel `6.18.0-boxd6`,
`/dev/kvm` present, passwordless sudo. Virtax **0.1.24** single-node
(control + worker + ingress on the one host), pool file 48 GiB.
Installer run from Amethyst; cluster state in `~/virtax-classfork/`
on Amethyst (`.virtax-state` private, out of git). API reached from
Amethyst through an SSH tunnel (`127.0.0.1:7400` ->
`10.50.233.207:7400`); the API port is not public.

Install note: preflight first refused the worker because the boxd
guest kernel had no headers/config on the machine. Fixed by
`apt-get install linux-headers-6.18.0-boxd6 dkms` from boxd's
guest-kernel apt repo (already configured on the machine). This
kernel has `CONFIG_MAPPING_DIRTY_HELPERS=y` and
`CONFIG_VHOST_NET=y`; DKMS built and loaded `virtax_host`
(ABI 2), worker joined healthy. `vx node list`: ctl-0, ingress-0,
worker-0 all alive/serving.

Lesson image: built from `infra/lesson` with podman on Amethyst,
pushed anonymously to `ttl.sh/classfork-lesson-8e9dd239:24h`
(24-hour expiry; rebuild/repush to a permanent registry before
relying on it). Template machine `lesson` (1 CPU, 1 GiB), shop
counter driven to exactly 42, captured as point `lesson-ready`
(`pnt_6057c1fc5fd40b399c7e`); capture+wait 1.638s that run.

### Fork ladder (vx alone, sequential, egress none)

- `fork-test.sh 1`: fork 1 in 3174 ms, shop answered
  `{"visits": 43, "cart": []}`.
- `fork-test.sh 5`: 5/5 forks, 2964-3279 ms each, every fork
  `visits: 43`.
- `fork-test.sh 30`: **30/30 forks, every fork `visits: 43`**,
  ~2.7-3.3 s each sequential. 31 machines coexisted (template +
  30). Cluster memory in use stayed reported at 1.1 GiB of
  31.4 GiB before and after (shared pages); pool grew
  832 MiB -> 2.7 GiB. Cleanup removed every fork, disk and the
  test network; only the `lesson` template machine remained.

**Memory surviving a fork is proven live**: the counter lived only
in the shop process's memory at 42 in the template, and every fork
carried on at 43.

### Benchmark (Go SDK, `cmd/bench`, 5 forks at a time)

| n | capture lesson | whole class | one fork, middle | one fork, slowest | RAM promised | RAM really used (delta) |
|---|---|---|---|---|---|---|
| 1 | 823 ms | 2.951 s | 2.951 s | 2.951 s | 1.00 GiB | 0.00 GiB |
| 5 | 819 ms | 3.174 s | 2.765 s | 3.174 s | 5.00 GiB | 0.00 GiB |
| 30 | 816 ms | **18.931 s** | 3.158 s | 3.380 s | 30.00 GiB | 0.00 GiB |

Bench removed everything it made (teacher, 30 forks, point,
networks); verified afterwards: only `lesson` remained, pool back
to 832 MiB. "RAM really used" is the worker's reported in-use
delta, which did not move at this precision because fork memory is
shared until written; it is not a claim that forks cost no RAM
under load. Re-measure after students actually write memory.

### Egress / terminal (on a fork of lesson-ready)

- Default fork egress: internet unreachable (example.com timed
  out), shop and exec fine.
- `vx machine egress <fork> eth0 --all` first still timed out:
  Docker on the host sets FORWARD policy DROP. Fixed with the
  installer's named rules in `DOCKER-USER`
  (`-s 10.64.0.0/10 -j ACCEPT` and established/related return),
  persisted by systemd unit `classfork-virtax-forward.service`
  on classfork-vm. After that, egress `--all`:
  `https://example.com/` returned 200 from inside the fork.
- Egress `--none`: example.com blocked (DNS resolution fails),
  `vx machine exec` terminal still works, shop still answers
  (`visits: 43`). Exam mode's terminal-with-internet-off holds.
- Not yet tested: the Go `internetOn` rule set (private ranges +
  mail ports denied, rest allowed) from inside a Go-made fork,
  and student-to-student reachability between two Go-made forks
  (each gets its own network by construction). Do both before
  anyone outside the team joins.

### Guide section 8 answers (virtax)

| # | Question | Answer |
|---|---|---|
| 1 | Memory survives fork? | **Yes, proven**: 42 -> 43 in 1, 5 and 30 forks. |
| 2 | Memory really shared? | Reported in-use did not move (1.1 GiB) with 31 idle machines; pool 832 MiB -> 2.7 GiB at 30 forks. Under-load sharing unmeasured. |
| 3 | Room for 30 + extras? | Yes on this host: 30 forks + template ran together; promised 30 GiB against 31.4 GiB with 2x overcommit available. No `no-room`. |
| 4 | Capture time? | Template capture+wait 1.638 s once; bench `CaptureLesson` 816-823 ms across n=1/5/30. |
| 5 | Internet rules? | vx egress all/none proven on a fork (after DOCKER-USER fix). Go rule set untested from inside. |
| 6 | Students reach each other? | Untested live; one network per fork by construction. |
| 7 | Terminal with internet off? | Yes: exec + shop worked with egress none. |

Next: Teammate B wires `MACHINES=virtax` (API on Amethyst via the
SSH tunnel for now, or run the API on classfork-vm), opens a real
shell through `internal/machines`, then stuck/reset reliability
runs. Lesson image needs a permanent registry home.

---

## boxd (hosted virtax), 2026-12-27

Region: fra (Frankfurt). Date: 2026-12-27 (Lagos).

Machines in use at the time:

- `classfork-dev`: 1x4G (1 vCPU, 4GiB), running. Label `app=classfork` set,
  auto-suspend timeout 900s, auto-hibernate 14400s.
- `good-shore`: 2x8G, running, untouched by this work.

### Live evidence gathered

- `infra/lesson/shop.py` was copied to `classfork-dev:~/shop/shop.py` and run
  persistently on that machine with `nohup`/`setsid`. After 42 curls inside
  the machine, the 42nd response was `{"visits": 42, "cart": []}`.
- `boxd snapshots save classfork-dev lesson-ready` took **1.593s wall time**
  in one run. The resulting snapshot `lesson-ready` v1 was ready, local,
  8.9G. This is a snapshot-save (capture) time from a single run, not a fork
  time.
- A fork attempt
  `boxd new classfork-test-1 --from-snapshot lesson-ready --isolated --label app=classfork --auto-suspend-timeout 900`
  **failed**: "error: Org VM limit reached (2/2). Destroy an org VM first."
  The org limit is 2 machines per region, and both slots were in use
  (`classfork-dev` and `good-shore`). Pausing and hibernating `classfork-dev`
  did **not** free a slot. It was resumed afterwards, and the shop process
  and its counter survived pause/hibernate/resume on the same machine.
  That survival on the same machine is **not** fork proof.
- No test fork was created, so there was nothing to clean up and no fork
  cost was incurred.
- Egress test on `classfork-dev` (the lesson machine, not a fork, restored
  afterwards): `boxd machine egress classfork-dev none` succeeded
  ("none (nothing is reachable)"). With egress set to `none`,
  `boxd machine exec classfork-dev -- sh -c 'echo terminal-ok; curl https://example.com/'`
  printed `terminal-ok` and curl failed (http=000, curl rc=6), while the
  shop process was still running and listening on 127.0.0.1:8000. Then
  `boxd machine egress classfork-dev --clear` restored unrestricted egress.
  So the terminal/exec path works with internet off on the lesson machine,
  and `none` really blocks outbound traffic there — still untested on an
  isolated student fork.
- Live `go run ./cmd/bench -backend boxd -n 1` reached the boxd CLI
  (`boxd new bench-teacher-<suffix> --from-snapshot lesson-ready ...`) and
  failed with the same Org VM limit 2/2 error, creating nothing. Kuro also
  verified `go test -race ./...` passes, `go vet ./...` passes, and bench
  with a bogus backend exits 1.
- Updated `classfork-dev` usage: running 7m26s, standby 5s, hibernated 4s,
  cost still $0.00 estimated. Org credits observed: $34.93.
- **Memory surviving a fork on boxd is not yet proven live.** Never claim
  it is: no fork was created, so no forked copy of the shop process and its
  counter has ever been observed.

### Guide questions, adapted to boxd

| # | Question | boxd status |
|---|---|---|
| 1 | Does memory survive a fork? | **Not proven yet.** `snapshots save` is documented by the CLI help as memory+disk, and the shop process/counter survived pause/hibernate/resume on the *same* machine only. No fork was created (see org limit below), so a fork resuming the running shop has never been observed. |
| 2 | How much memory do forks share? | **Unknown.** Sharing is boxd-managed and the CLI exposes no figure for it. `ReadMemory` reports the sum of labelled machines' `memory_bytes` as Given, and Used/Total as 0 meaning unknown — not zero usage. |
| 3 | Is there room for 30+ machines? | **No, not currently.** The org limit is 2 machines per region, which blocks even 1 fork while `classfork-dev` + `good-shore` exist. The org owner must request a higher limit (suggest >= 40) before a class can run. |
| 4 | How long does capture take? | **1.593s** for `snapshots save classfork-dev lesson-ready`, one run, snapshot 8.9G. A single run is not a distribution. |
| 5 | How long does a fork take? | **Unknown.** No fork has been created on boxd yet. The failed fork attempt above must never be quoted as a fork time: it created nothing. |
| 6 | Do internet rules work? | **Proven on the lesson machine, untested on a fork.** boxd offers `machine egress MACHINE none` (reaches nothing) versus `--clear` (unrestricted), with no virtax-style private-network/email deny list, so exam mode on boxd is all-or-nothing. On `classfork-dev` (not a fork), `egress … none` succeeded ("none (nothing is reachable)"), a curl to example.com failed with http=000/rc=6, and `--clear` restored unrestricted egress. Whether the same holds on an isolated student fork is still untested. |
| 7 | Are students isolated from each other? | **Untested live.** `--isolated` is set at creation and is one-way (isolation can only be added, not removed). Whether students can reach each other on boxd has not been tested, because no isolated fork exists yet. |
| 8 | Does the terminal work with internet off? | **Proven on the lesson machine, untested on a fork.** With egress set to `none` on `classfork-dev`, `boxd machine exec` still ran and printed `terminal-ok` (and the shop was still listening on 127.0.0.1:8000), so exec does not depend on egress there. This has not been verified on an isolated student fork, and the boxd-backed shell still cannot resize (the CLI has no resize call), a known limit to verify live. |

### Next steps

1. Request a higher org VM limit (suggest >= 40) for the region; until
   then forks stay blocked at 2/2.
2. `go run ./cmd/bench -backend boxd -n 1` — first boxd bench run. Bench
   removes everything it makes, so it does **not** check the shop counter.
   Checking that the counter continues from 43 (the captured snapshot had
   42 visits) needs, in addition to bench, a manual fork from
   `lesson-ready`: curl the shop inside it, then remove that manual fork.
3. `go run ./cmd/bench -backend boxd -n 5`, then `-n 30`, recording capture
   and fork times from real runs only.
4. On a real fork, check: egress `none` vs `--clear`, student-to-student
   isolation under `--isolated`, and terminal access with internet off.
5. Wire `MACHINES=boxd` in `cmd/api`. That belongs to Teammate B;
   `machines.ConnectBoxd()` in `internal/machines` is ready for it. This
   change intentionally did not touch `cmd/api` or `internal/api`.
