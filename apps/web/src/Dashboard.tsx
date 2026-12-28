import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ClassView, MachineView } from "@classfork/shared";
import { api } from "./api";
import { useClass } from "./ClassPage";
import { Memory } from "./Memory";
import { TopBar } from "./TopBar";
import { AskFirst, Problem, State, useAction } from "./ui";

export function Dashboard() {
  const { view, samples, connected, forkFailed } = useClass();
  const fork = useAction();
  const stuck = view.students.filter((s) => s.stuckSince).sort((a, b) => a.stuckSince!.localeCompare(b.stuckSince!));
  const others = view.students.filter((s) => !s.stuckSince);
  const problem = fork.error || (forkFailed ? "Fork class did not work. Student machines were not replaced. Try again." : "");

  return (
    <div className="flex min-h-dvh flex-col">
      <TopBar>
        <Link to={view.teacher.id} className="inline-flex min-h-11 items-center gap-3 rounded-lg px-4 text-sm font-medium inset-ring inset-ring-[#b9c1cf] hover:bg-paper">
          My machine <span className="text-muted"><State state={view.teacher.state} /></span>
        </Link>
        <AskFirst solid label={view.forking ? "Forking..." : "Fork class"} {...question(view)}
          disabled={view.forking || fork.busy || view.teacher.state !== "live"}
          onYes={() => void fork.run(() => api("POST", `/classes/${view.id}/fork`, { replace: true }))} />
      </TopBar>

      <div className="grid flex-1 content-start gap-x-8 gap-y-7 px-4 py-5 lg:grid-cols-[minmax(0,1fr)_19rem] lg:grid-rows-[auto_1fr] lg:px-6">
        <section aria-label="How students join" className="lg:col-start-2">
          <p className="text-sm text-muted">Join at <span className="break-all text-ink">{location.host}</span></p>
          <strong data-code className="mt-1 block font-mono text-4xl font-semibold tracking-[.12em] select-all">{view.code}</strong>
        </section>
        <main className="min-w-0 lg:col-start-1 lg:row-span-2 lg:row-start-1">
          <div className="mb-4 flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
            <h1 className="min-w-0 truncate pb-1 text-4xl"><bdi>{view.name}</bdi></h1>
            <p role="status" className="text-muted">
              {view.students.length} {view.students.length === 1 ? "student" : "students"}
              {stuck.length > 0 && <>, <strong className="rounded bg-marker px-1.5 py-0.5 font-medium text-ink">{stuck.length} stuck</strong></>}
            </p>
          </div>
          {(problem || !connected) && (
            <div className="mb-3">
              {problem && <Problem text={problem} />}
              {!connected && <p role="status" className="text-sm text-muted">Connection lost. Reconnecting...</p>}
            </div>
          )}
          {view.students.length === 0
            ? <p className="border-y border-line bg-sheet px-6 py-16 text-center text-lg text-muted">Nobody has joined yet. Give students the code, and set up your machine while they come in.</p>
            : (
              // One ruled sheet, like a class register.
              <ul className="grid grid-cols-2 border-t border-l border-line sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
                {[...stuck, ...others].map((s) => <li key={s.id} className="border-r border-b border-line bg-sheet"><Student machine={s} /></li>)}
              </ul>
            )}
        </main>

        <aside className="flex flex-col gap-7 lg:col-start-2">
          <div className="border-t border-line pt-6"><Memory samples={samples} /></div>
          {view.debugs.length > 0 && (
            <nav aria-label="Your copies" className="border-t border-line pt-5">
              <h2 className="text-sm text-muted">Your copies</h2>
              {view.debugs.map((d) => (
                <Link key={d.id} to={d.id} className="flex min-h-11 items-center justify-between gap-3 text-sm font-medium hover:underline">
                  <bdi className="min-w-0 truncate">{d.owner}</bdi><State state={d.state} removing={d.state === "resetting"} />
                </Link>
              ))}
            </nav>
          )}
        </aside>
      </div>
    </div>
  );
}

function question(view: ClassView) {
  const replaced = view.students.filter((s) => s.state !== "waiting").length;
  const machines = `${replaced} ${replaced === 1 ? "machine" : "machines"}`;
  return replaced > 0
    ? { title: `Replace ${machines}?`, yes: "Replace them", lost: "Everyone gets a copy of your machine as it is now. What students changed in theirs will be gone." }
    : { title: "Fork your machine for the class?", yes: "Fork class", lost: "Everyone gets a copy of your machine as it is now. No student work is lost." };
}

function Student({ machine }: { machine: MachineView }) {
  const go = useNavigate();
  const { state, stuckSince, forkMs, problem } = machine;
  return (
    <button type="button" onClick={() => void go(machine.id)}
      className={`flex h-20 w-full flex-col justify-center gap-1 px-4 text-left -outline-offset-2 ${stuckSince ? "bg-marker hover:bg-[#ffcb1f]" : "hover:bg-paper"}`}>
      <bdi className="block w-full truncate font-medium">{machine.owner}</bdi>
      <span className={`line-clamp-2 w-full text-xs leading-tight ${stuckSince ? "font-medium" : "text-muted"}`}>
        {stuckSince && <Stuck since={stuckSince} />}
        {(!stuckSince || state !== "live") && <State state={state} />}
        {state === "live" && !stuckSince && forkMs !== null && <span className="tabular-nums"> in {(forkMs / 1000).toFixed(1)} s</span>}
        {state === "error" && <span className="text-alarm"> {problem}</span>}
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
