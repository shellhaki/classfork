import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ClassView, MachineView } from "@classfork/shared";
import { api } from "./api";
import { useClass } from "./ClassPage";
import { Memory } from "./Memory";
import { AskFirst, Problem, useAction } from "./ui";

const WORD = { waiting: "Waiting", forking: "Forking", live: "Live", resetting: "Resetting", error: "Error" } as const;

export function Dashboard() {
  const { view, samples, connected, forkFailed } = useClass();
  const fork = useAction();
  const stuck = view.students.filter((s) => s.stuckSince).sort((a, b) => a.stuckSince!.localeCompare(b.stuckSince!));
  const others = view.students.filter((s) => !s.stuckSince);
  const problem = fork.error || (forkFailed ? "Fork class did not work. Student machines were not replaced. Try again." : "");

  return (
    <div className="flex min-h-dvh flex-col gap-4 px-4 py-3 lg:px-6">
      <header className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <div className="min-w-0 flex-1 basis-48">
          <Link to="/teach" className="text-sm underline">All classes</Link>
          <h1 className="truncate text-xl font-semibold"><bdi>{view.name}</bdi></h1>
        </div>
        <p className="text-sm">
          Join at {location.host} with
          <strong className="ml-3 align-middle font-mono text-3xl tracking-widest select-all">{view.code}</strong>
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Link to={view.teacher.id} className="inline-flex min-h-11 items-center border border-black px-4 text-sm font-medium hover:bg-neutral-100">
            My machine: {WORD[view.teacher.state]}
          </Link>
          <AskFirst solid label={view.forking ? "Forking..." : "Fork class"} {...question(view)}
            disabled={view.forking || fork.busy || view.teacher.state !== "live"}
            onYes={() => void fork.run(() => api("POST", `/classes/${view.id}/fork`, { replace: true }))} />
        </div>
        <div className="w-full text-right empty:hidden">
          {problem && <Problem text={problem} />}
          {!connected && <p role="status" className="text-sm">Connection lost. Reconnecting...</p>}
        </div>
      </header>

      <div className="border-y border-neutral-300 py-3"><Memory samples={samples} /></div>

      <main className="flex flex-col gap-3">
        <h2 className="text-sm font-semibold" role="status">
          {view.students.length} {view.students.length === 1 ? "student" : "students"}
          {stuck.length > 0 && `, ${stuck.length} stuck`}
        </h2>
        {view.students.length === 0
          ? <p className="text-neutral-700">Nobody has joined yet. Give students the code above.</p>
          : (
            <ul className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
              {[...stuck, ...others].map((s) => <li key={s.id}><Tile machine={s} /></li>)}
            </ul>
          )}
        {view.debugs.length > 0 && (
          <p className="flex flex-wrap gap-x-4 text-sm">
            <span className="font-semibold">Your copies</span>
            {view.debugs.map((d) => (
              <Link key={d.id} to={d.id} className="underline">
                <bdi>{d.owner}</bdi>: {d.state === "resetting" ? "Removing" : WORD[d.state]}
              </Link>
            ))}
          </p>
        )}
      </main>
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

function Tile({ machine }: { machine: MachineView }) {
  const go = useNavigate();
  return (
    <button type="button" onClick={() => void go(machine.id)}
      className={`flex h-18 w-full flex-col justify-between border px-3 py-2 text-left ${machine.stuckSince
        ? "border-black bg-black text-white hover:bg-neutral-800"
        : "border-neutral-400 bg-white hover:border-black hover:bg-neutral-100"}`}>
      <bdi className="block w-full truncate font-medium">{machine.owner}</bdi>
      <span className="line-clamp-2 w-full text-xs leading-tight">
        {machine.stuckSince && <Stuck since={machine.stuckSince} />}
        {(!machine.stuckSince || machine.state !== "live") && WORD[machine.state]}
        {machine.state === "live" && !machine.stuckSince && machine.forkMs !== null &&
          <span className="font-mono">, forked in {(machine.forkMs / 1000).toFixed(1)} s</span>}
        {machine.state === "error" && `: ${machine.problem}`}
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
