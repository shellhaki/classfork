# Classfork

One server gives every student in a class their own real Linux machine, in the browser. The teacher sets up one live machine, and Classfork forks it, running programs included, for everyone.

This is our entry for the virtax hackathon. **Deadline: 2 January 2027, 23:59 Lagos time (CET).** Judges score what we do with virtax, how hard the problem is and how well it is built. They do not score the business idea or the presentation. When choices compete, pick the one that makes forking more solid.

## Who owns what

| Folder | What | Owner |
|---|---|---|
| `sdk/go` | The virtax SDK for Go, which we wrote because virtax has none | Haki |
| `apps/web` | Student page and teacher dashboard | Haki, after the SDK |
| `internal/machines`, `cmd/bench`, `infra` | Uses the SDK to fork machines. Server setup, lesson image, benchmark | Teammate A |
| `internal/api`, `cmd/api` | API, database, sign-in, terminal relay, live updates | Teammate B |
| `packages/shared`, `internal/machines/machines.go` | The contract below | All three |

- **Do only the task you were given, in its folder.** Do not create or fill in folders that belong to someone else. If another folder must change, say so and stop.
- Never change the contract on your own. Propose the change, and the person you are helping gets a yes from the other two. This file changes in the same commit.
- If a guide or older document disagrees with this file, this file wins.

## Stack

- **Behind the browser: Go**, latest stable. `net/http` for routes, `github.com/coder/websocket`, and SQLite through `modernc.org/sqlite`.
- **In the browser:** Vite, React, TypeScript with `strict`, Tailwind CSS v4, xterm.js.
- Two Go modules: `github.com/shellhaki/classfork` at the root and `github.com/shellhaki/classfork/sdk/go`. A `go.work` file at the root joins them.
- Do not add a dependency, framework, queue, ORM or second database without asking. We have one server and a few days.
- The web talks only to the API. The API talks to virtax only through the `Machines` interface. Only `internal/machines` and `cmd/bench` import the SDK.
- **Safety net:** if the SDK cannot fork a machine and open a shell by the night of 28 December, we switch to virtax's own TypeScript SDK.

## Commands

```bash
go test -race ./...                            # at the root, and again in sdk/go
go vet ./...
MACHINES=fake go run ./cmd/api
npm --prefix apps/web run dev                  # web on 5173, API on 3000
go run ./cmd/bench -n 30                       # real server only: forks, measures, cleans up
```

Develop with `MACHINES=fake`. `MACHINES=virtax` touches the shared real server.

## Contract: types

`packages/shared/src/contract.ts` is what the web and the API agree on. The API mirrors these types as Go structs with the same JSON names.

```ts
// packages/shared/src/contract.ts: the only place these types are defined.

export type MachineState =
  | "waiting"    // joined, no machine yet
  | "forking"    // machine is being made
  | "live"       // terminal can be opened
  | "resetting"  // being replaced with a fresh fork
  | "error";     // see `problem`

export interface MachineView {
  id: string;                // our id. Stays the same after a reset or a new fork
  kind: "teacher" | "student" | "debug";
  owner: string;             // display name
  state: MachineState;
  stuckSince: string | null; // ISO time, or null when not stuck
  debugOf: string | null;    // for kind "debug": the student machine it copies
  forkMs: number | null;     // how long the last fork took
  problem: string | null;    // plain words, only when state is "error"
}

export interface MemorySample {
  at: string;          // ISO time
  machines: number;    // machines that exist now
  givenBytes: number;  // RAM promised to all machines
  usedBytes: number;   // RAM the server is really using
  totalBytes: number;  // RAM the server has
}

export interface ClassView {
  id: string;
  name: string;
  code: string;            // what students type, e.g. "K7M2QX"
  forking: boolean;        // true while "Fork class" is running
  teacher: MachineView;
  students: MachineView[];
  debugs: MachineView[];
}

export interface StudentView {
  className: string;
  name: string;
  machine: MachineView;
}

export type ErrorCode =
  | "bad-request" | "not-signed-in" | "not-yours" | "not-found"
  | "busy" | "no-room" | "machine-failed";
export interface ApiError { error: { code: ErrorCode; message: string } }

// WS /api/classes/:id/live  (teacher)
export type LiveMessage =
  | { type: "class"; class: ClassView }       // on connect, then after every change
  | { type: "memory"; sample: MemorySample }; // every 2 seconds

// WS /api/me/live  (student)
export type StudentMessage = { type: "me"; me: StudentView };

// WS /api/machines/:id/terminal
// Binary frames are raw terminal bytes, in both directions.
// Text frames, browser to server only:
export type TerminalControl = { type: "resize"; cols: number; rows: number };
export const CLOSE = {
  notSignedIn: 4001, // go to the join page, do not retry
  notYours: 4003,    // do not retry
  notReady: 4004,    // retry when the state is "live"
  replaced: 4009,    // machine was reset: clear the screen, reconnect when "live"
  tooSlow: 4008,     // reconnect
} as const;
```

`internal/machines/machines.go` is what the API may ask of virtax.

```go
package machines

type Ref struct{ Machine, Network string } // virtax ids, never sent to a browser
type PointRef struct{ Point string }

type Memory struct {
	At                    time.Time
	Machines              int
	Given, Used, Total    uint64 // bytes
}

type Shell interface {
	io.Writer
	Resize(cols, rows uint32) error
	Wait() error  // until the shell ends
	Close() error // lets go of it, the shell runs on
}

type Machines interface {
	StartTeacher(ctx context.Context, name string) (Ref, error) // from the lesson template
	CaptureLesson(ctx context.Context, teacher Ref) (PointRef, error)
	ForkStudent(ctx context.Context, from PointRef, name string) (Ref, error)
	ResetStudent(ctx context.Context, old Ref, from PointRef, name string) (Ref, error)
	ForkForTeacher(ctx context.Context, student Ref, name string) (Ref, error) // "I'm stuck"
	RemoveMachine(ctx context.Context, ref Ref) error
	RemovePoint(ctx context.Context, ref PointRef) error
	// ctx lives as long as the shell, so never pass a request's context.
	OpenShell(ctx context.Context, ref Ref, cols, rows uint32, out io.Writer) (Shell, error)
	SetInternet(ctx context.Context, ref Ref, on bool) error // exam mode
	ReadMemory(ctx context.Context) (Memory, error)
}
```

## Contract: routes

JSON in and out. Sign-in is an HttpOnly cookie (`cf_teacher` or `cf_student`), so the web never handles a token. Errors are always an `ApiError`.

| Call | Who | Body | Answer |
|---|---|---|---|
| `POST /api/teacher/login` | anyone | `{ key }` | `{ id, name, code }` and cookie |
| `GET /api/classes` | anyone signed in | | `{ id, name, code }[]`, only this browser's own |
| `POST /api/classes` | anyone | `{ name, password }` | 201 `ClassView` and cookie |
| `GET /api/classes/:id` | teacher | | `ClassView` |
| `DELETE /api/classes/:id` | teacher | | 202, removes every machine in it |
| `POST /api/classes/:id/key` | teacher | | 201 `{ key }`, signs in one more browser, once |
| `POST /api/classes/:id/fork` | teacher | `{ replace: true }` | 202 |
| `POST /api/join` | anyone | `{ code, password, name }` | 201 `StudentView` and cookie |
| `GET /api/me` | student | | `StudentView` |
| `POST /api/machines/:id/stuck` | owner | `{ stuck: boolean }` | 204 |
| `POST /api/machines/:id/reset` | owner, teacher | | 202 |
| `POST /api/machines/:id/debug` | teacher | | 202 `MachineView` of the copy |
| `DELETE /api/machines/:id` | teacher | | 204, debug copies only |
| `WS /api/machines/:id/terminal` | owner, teacher | | bytes, see above |
| `WS /api/classes/:id/live` | teacher | | `LiveMessage` |
| `WS /api/me/live` | student | | `StudentMessage` |

| Error code | HTTP status |
|---|---|
| `bad-request` | 400 |
| `not-signed-in` | 401 |
| `not-yours` | 403 |
| `not-found` | 404 |
| `busy` | 409 |
| `no-room`, `machine-failed` | 503 |

"Teacher" always means a teacher of that class. The browser that creates a class is one, and so is a browser that used a key.

## How it behaves

- **The class password is for joining, and students know it.** It never gives teacher rights.
- **A class ends** when the teacher ends it, when nobody has it open for an hour, or after 24 hours. Its sign-ins stop at once and its machines are removed in the background.
- **202 means started.** Slow work runs in the background and is reported on the live sockets.
- **Live messages carry the whole state.** Replace, never merge.
- **Our machine `id` is stable.** A reset or a new class fork swaps the virtax machine behind it. virtax IDs never reach the browser.
- **Fork class** freezes the teacher's machine as it is now and replaces every student's machine. It can be used again mid-lesson. One failed fork does not stop the others.
- **Joining after a fork** gives that student a machine at once. Joining before it means `waiting`. Joining again from the same browser with the same name gives back the same machine.
- **"I'm stuck"** only raises a flag. **Debug** makes the teacher a copy, and the student keeps working on the original.
- **Reset** goes back to the last class fork. The new machine is made before the old one is removed. If that fails, the old one stays `live` and its `forkMs` is `null`.
- Reset and Fork class erase student work, so the web always asks first.

## virtax facts that bite

- Docs: https://docs.virtax.dev. The truth for the API is the `.proto` files in the `virtax` npm package. Never invent a call or a field.
- That package also has a fake control server, `virtax/testing`. The SDK's tests run against it.
- A **point** is a frozen machine: memory, processors and disks. A fork is a machine made from a point.
- A fork has the point's size and runs what it ran. Neither can be set when forking.
- Forks share machine ID, SSH host keys and secrets. Run `/opt/classfork/new-identity.sh` before anyone uses one.
- Machines on one network reach each other on every port. Give each fork its own network.
- Do not rely on internet rules being carried over to a fork. Set them on every create. First match wins, and what matches no rule is allowed out.
- Commands run as root unless you give a user.
- Joining a missing shell may fail only on the first read. The SDK's `Inside.Attach` handles this.
- A fork copies running processes, so names of kept shells must include the machine's ID.
- Only stopped or hibernated machines can be removed. Remove the machine, its disks, then its network.
- `outcome-unknown` means it may have happened. Look before retrying a create.
- Machines may be promised up to 2 times the server's memory by default. Past that, creates fail with `no-room`.
- For the memory graph, use `MemoryGiven` and `MemoryInUse` from the SDK's `Cluster.Nodes`.

## Safety rules

- Never commit, log or print `VIRTAX_API_KEY`, `.virtax-state/`, class passwords, teacher keys, cookies or terminal contents. `.gitignore` covers `.env*`, `.virtax-state/` and `*.db*`.
- Every route and socket that names a machine checks that this session may use it first. Sockets also check that `Origin` matches `Host`.
- Treat student names and terminal output as hostile. No `dangerouslySetInnerHTML`, SQL only with `?` parameters, and commands to machines as arrays, never as built strings.
- **On the real server, ask a person before** you remove a machine, point, disk or network you did not make in this task, change the firewall, rerun the installer or restart anything. Never remove the point `lesson-ready`.

## Honest numbers

- Only quote times and memory from a real `cmd/bench` run saved in `docs/results.md`, with the server type and date.
- The fake machines invent their memory numbers. Never put them in the README, the video or the demo.
- If something has not been run on the real server, say so.

## Working style

- Small branches named `sdk/...`, `web/...`, `machines/...` or `api/...`. Merge to `main` at least daily. `main` must always run.
- Before calling a task done: the tests and `go vet` (or the web type check) pass, and you have used the feature once yourself. Report what you ran and what you did not.
- Write the simplest thing that works. No features outside the plan. Exam mode is last, and only if everything else is finished.
- Comments explain why, not what. Text on screen is short, plain English.
- Fix the cause of a failing test. Do not delete it, loosen it or hide the error.

## Plan

| Date | Everyone is here |
|---|---|
| 26 Dec | Contract agreed, repository runs, server rented |
| 27 Dec | SDK can fork. virtax runs on the real server. API works with fakes. If virtax is not running tonight, Teammate B helps Teammate A |
| 28 Dec | 30 real forks and a real shell in the browser, through our SDK. If not, use the safety net |
| 29 Dec | Join, live updates, access checks and phones |
| 30 Dec | Stuck, debug and reset. Features stop here |
| 31 Dec | Final numbers, memory graph, rehearsal |
| 1 Jan | README tried by someone who did not write it. Video of 3 minutes or less |
| 2 Jan | Submit before the evening |

The entry needs a public repository, a README (what it does, how to run it, what is new) and the video. Every member must star `boxd-sh/virtax` and join the boxd Discord.
