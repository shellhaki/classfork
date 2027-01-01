# Classfork

**Live: https://classfork.boxd.sh** · **[Video, under 3 minutes](https://github.com/shellhaki/classfork/releases/download/demo-video/classfork.mp4)**

Classfork copies one live Linux machine to a whole class.

The teacher creates a class with a name and a password, and gets a class code. Nobody needs an account. The teacher sets up one machine: files, a database, a web server that is already running. They press **Fork class**. A few seconds later every student has their own copy in the browser, with the same programs still running from the same point. Students join with the code, the password and their name. They install nothing, and a phone is enough.

![The teacher's dashboard with 28 student machines on one server](docs/dashboard.png)

*28 real machines on one 16 GB server, 28 December 2026. The names are made up.*

- **I'm stuck.** The student presses a button and their tile turns black on the teacher's screen. The teacher opens a live copy of that student's machine and debugs it. The student never stops typing.
- **Reset.** A broken machine is replaced by a fresh one from the start of the lesson, in under a second.
- **Memory.** The dashboard shows how much memory the machines were promised and how much the server really uses.

## Why it needs virtax

A container image or a virtual machine image holds files. Start 30 of them and you get 30 machines booting from zero. Whatever was running in the teacher's machine is gone.

[virtax](https://github.com/boxd-sh/virtax) can freeze a *running* machine into a **point**: its memory and its disks at one instant. Every fork starts from there, in the middle of what it was doing. Forks share the memory that nobody has changed, so 28 machines of 1 GiB fit in a server that does not have 28 GiB.

Our proof is a counter that lives only in a program's memory. The teacher's counter says 43. Every student's next answer is 44.

## How it works

```
 browser ── HTTPS and WebSocket ──► Classfork API (Go, SQLite)
                                        │
                                        │  our Go SDK (sdk/go)
                                        ▼
                                      virtax
                                        │
     teacher's machine ── capture ──► point ──┬─► Ada's machine
                                              ├─► Bola's machine
                                              └─► ... five at a time

     Ada is stuck ── capture ──► point ──► the teacher's copy of Ada's machine
```

- Every student machine has its own network, so students cannot reach each other. Machines reach the internet, but not our server, private networks or mail ports.
- A new fork gets its own machine ID and SSH host keys, because a copy would otherwise share them.
- If a tab closes or the network drops, the shell keeps running and the terminal joins it again.

| Folder | What is in it |
|---|---|
| [`sdk/go`](sdk/go) | the virtax SDK for Go |
| [`internal/machines`](internal/machines) | lessons, student copies and debug copies, on top of the SDK |
| [`internal/api`](internal/api) | classes, sign-in, live updates and terminals |
| [`apps/web`](apps/web) | the web app (React) |
| [`cmd/futures`](cmd/futures) | the 2048 search, on top of the SDK |
| [`infra`](infra) | the lesson image, deploying, and tests for a real server |

## What is new

**A Go SDK for virtax.** virtax has SDKs for TypeScript, Rust and Python, but none for Go. We wrote one, and Classfork runs on it. It covers machines, points, forks, disks, networks, internet rules, commands and interactive shells you can leave and join again. It never repeats a call that may already have worked. It is a separate Go module, so you can use it without Classfork. See its [README](sdk/go/README.md).

**A search that forks a running computer.** [`cmd/futures`](cmd/futures) plays 2048 inside a virtax machine. The game cannot save or undo, so the program saves the whole computer: it freezes the machine while the game runs, forks it 24 times, plays on differently in every fork, keeps the best one and forks that one again. The forks never restart the game. They join the terminal it is already running in.

On 1 January 2027 it reached 2048 after 49 generations and 1,176 forks, in 257 seconds on one server. No fork failed, and the game had the same process ID and start time from the first machine to the last. The server was promised 24 GiB for each generation and used 1.1 GiB more at the peak. Every move is in [`docs/futures-run.jsonl.gz`](docs/futures-run.jsonl.gz), and the video is drawn from that file.

```bash
# needs a virtax server with room for 25 machines of 1 GiB, and VIRTAX_API and VIRTAX_API_KEY
go run ./cmd/futures -rounds 120 -wide 24
```

When every fork of a generation loses, the program goes back to an earlier frozen moment. Our tests cover that, but it was not needed in either full run on the real server.

## Numbers

Measured on 28 December 2026 with `cmd/bench` on a boxd machine with 4 vCPU (AMD EPYC) and 16 GB of memory, running virtax 0.1.24. Each student machine has 1 CPU and 1 GiB.

| Students | Freeze the teacher's machine | Whole class forked | One fork, middle | One fork, slowest |
|---|---|---|---|---|
| 1 | 69 ms | 0.21 s | 210 ms | 210 ms |
| 5 | 65 ms | 0.54 s | 467 ms | 543 ms |
| 24 | 72 ms | 2.40 s | 457 ms | 648 ms |
| 28 | 76 ms | 2.97 s | 511 ms | 771 ms |

The 28 machines were promised 28 GiB. They added 0.46 GiB to what the server was using while idle, and 2.1 GiB while each one kept 50 MiB of its own data in memory, edited files and ran a small Python program. Real lessons can use more or less.

A test class of 27 through the web address, on the same server: all 27 terminals answered at once and carried on from the teacher's counter. Ten rounds of stuck, debug, remove copy and reset passed 50 of 50 checks.

Commands and full output are in [docs/results.md](docs/results.md).

## Try it without a server

The API can run with fake machines, which echo what you type. You need Go 1.27 and Node 22 or later.

```bash
git clone https://github.com/shellhaki/classfork && cd classfork
npm --prefix apps/web ci && npm --prefix apps/web run build
MACHINES=fake go run ./cmd/api
```

Open <http://localhost:3000> and create a class, then join it from a private window. The fake machines invent their memory figures.

Tests: `go test -race ./...`. The SDK is its own module, and its tests need virtax's fake server:

```bash
npm --prefix sdk/go/internal/faketest ci
(cd sdk/go && go test -race ./...)
```

## Run it on a real server

On [boxd](https://boxd.sh), one command makes the machine, installs virtax, prepares the lesson and starts Classfork. It took 3 minutes for the live site.

```bash
./infra/setup.sh my-classfork --new   # uses boxd credits while it runs
```

For any other x86-64 Linux server with KVM, see [infra/README.md](infra/README.md) for virtax and the lesson image, and [infra/DEPLOY.md](infra/DEPLOY.md) for Classfork.

## What does not work yet

- Every class starts from the same lesson. To change it, someone has to make a new template on the server.
- Anyone who can open the site can create a class, and its machines reach the internet. The limits are how many classes and students fit, ten new classes a minute, and that a class ends after a day or an idle hour. A public server would need more than that.
- All classes share the room of one server.
- Nothing is kept when a class ends.
- If the server restarts, the running machines are lost, as in a power cut.
- We have tested up to 28 students through the benchmark and 27 through the web app, on one server. We have not tested it with a real class yet.
