# Results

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
