import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import type { ClassView, MachineView } from "@classfork/shared";
import { api } from "./api";
import { useClass } from "./ClassPage";
import { Logo } from "./Mark";
import { Memory } from "./Memory";
import { AskFirst, Problem, State, useAction } from "./ui";

export function Dashboard() {
  const { view, samples, connected, forkFailed } = useClass();
  const fork = useAction();
  const stuck = view.students.filter((s) => s.stuckSince).sort((a, b) => a.stuckSince!.localeCompare(b.stuckSince!));
  const others = view.students.filter((s) => !s.stuckSince);
  const problem = fork.error || (forkFailed ? "Fork class did not work. Student machines were not replaced. Try again." : "");

  return (
    <div className="grid min-h-dvh content-start lg:grid-cols-[15rem_minmax(0,1fr)] lg:content-stretch">
      <aside className="flex flex-col gap-4 p-4 lg:sticky lg:top-0 lg:h-dvh lg:gap-6 lg:overflow-y-auto lg:border-r lg:border-line lg:pt-6">
        <div className="flex items-center justify-between lg:block lg:px-2"><Logo /></div>
        <div className="key pointer-events-none rounded-xl p-4">
          <h1 className="truncate text-base font-medium"><bdi>{view.name}</bdi></h1>
          <p className="mt-3 text-xs text-muted">Join at <span className="break-all">{location.host}</span></p>
          <strong data-code className="pointer-events-auto mt-1 block font-mono text-3xl font-medium tracking-[.08em] text-chalk select-all">{view.code}</strong>
        </div>
        <nav aria-label="Class" className="grid gap-1 text-sm">
          <Row to="/teach">← All classes</Row>
          <Row to={view.teacher.id}>My machine <State state={view.teacher.state} /></Row>
          {view.debugs.length > 0 && <h2 className="px-3 pt-3 text-xs tracking-normal text-muted">Your copies</h2>}
          {view.debugs.map((d) => (
            <Row key={d.id} to={d.id}>
              <bdi className="min-w-0 truncate">{d.owner}</bdi><State state={d.state} removing={d.state === "resetting"} />
            </Row>
          ))}
        </nav>
      </aside>

      <main className="flex min-w-0 flex-col gap-4 p-4 lg:p-6">
        <Memory samples={samples} />
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <h2 className="text-xl font-medium" role="status">
            {view.students.length} {view.students.length === 1 ? "student" : "students"}
            {stuck.length > 0 && `, ${stuck.length} stuck`}
          </h2>
          <div className="flex min-w-0 flex-1 flex-wrap items-center justify-end gap-x-4 gap-y-2">
            {!connected && <p role="status" className="text-sm text-muted">Connection lost. Reconnecting...</p>}
            {problem && <Problem text={problem} />}
            <AskFirst solid label={view.forking ? "Forking..." : "Fork class"} {...question(view)}
              disabled={view.forking || fork.busy || view.teacher.state !== "live"}
              onYes={() => void fork.run(() => api("POST", `/classes/${view.id}/fork`, { replace: true }))} />
          </div>
        </div>
        {view.students.length === 0
          ? <p className="rounded-2xl border border-dashed border-white/20 px-6 py-12 text-center text-muted">Nobody has joined yet. Give students the code, and set up your machine while they come in.</p>
          : (
            <ul className="grid grid-cols-2 gap-x-2 gap-y-2.5 sm:grid-cols-3 lg:grid-cols-5 xl:grid-cols-6">
              {[...stuck, ...others].map((s) => <li key={s.id}><Tile machine={s} /></li>)}
            </ul>
          )}
      </main>
    </div>
  );
}

function Row({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="flex min-h-11 items-center justify-between gap-3 rounded-xl px-3 text-muted hover:bg-white/6 hover:text-ink">
      {children}
    </Link>
  );
}

function question(view: ClassView) {
  const replaced = view.students.filter((s) => s.state !== "waiting").length;
  const machines = `${replaced} ${replaced === 1 ? "machine" : "machines"}`;
  return replaced > 0
    ? { title: `Replace ${machines}?`, yes: "Replace them", lost: "Everyone gets a copy of your machine as it is now. What students changed in theirs will be gone." }
    : { title: "Fork your machine for the class?", yes: "Fork class", lost: "Everyone gets a copy of your machine as it is now. No student work is lost." };
}

function Tile({ machine }: { machine: MachineView }) {
  const go = useNavigate();
  const { state, stuckSince, forkMs, problem } = machine;
  return (
    <button type="button" onClick={() => void go(machine.id)}
      className={`flex h-17 w-full flex-col justify-between rounded-xl px-3 py-2 text-left ${stuckSince
        ? "bg-ink text-canvas shadow-[0_3px_0_#b9c4bb] hover:bg-white"
        : "key"}`}>
      <bdi className="block w-full truncate text-sm font-medium">{machine.owner}</bdi>
      <span className={`line-clamp-2 w-full text-xs leading-tight ${stuckSince ? "font-medium" : "text-muted"}`}>
        {stuckSince && <Stuck since={stuckSince} />}
        {(!stuckSince || state !== "live") && <State state={state} />}
        {state === "live" && !stuckSince && forkMs !== null &&
          <span className="font-mono"> in {(forkMs / 1000).toFixed(1)} s</span>}
        {state === "error" && ` ${problem}`}
      </span>
    </button>
  );
}

function Stuck({ since }: { since: string }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 10_000);
    return () => clearInterval(timer);
  }, []);
  const minutes = Math.floor((now - Date.parse(since)) / 60_000);
  return <>Stuck for {minutes < 1 ? "under 1" : minutes} min. </>;
}
