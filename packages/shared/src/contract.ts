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
