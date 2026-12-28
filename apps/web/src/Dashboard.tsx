import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ClassView, MachineView } from "@classfork/shared";
import { api } from "./api";
import { useClass } from "./ClassPage";
import { colours } from "./Blocks";
import { Memory } from "./Memory";
import { TopBar } from "./TopBar";
import { AskFirst, Problem, State, useAction, WORD } from "./ui";

// Students, the teacher's machine and Fork class are all the same kind of tile.
const TILE = "flex h-20 w-full flex-col justify-between rounded-2xl px-3.5 py-3 text-left transition-[background-color,translate] duration-300 hover:not-disabled:-translate-y-0.5 motion-reduce:transition-none sm:h-28";
const TILE_NAME = "text-lg leading-tight font-bold tracking-tight";
const TILE_TEXT = "text-[.8125rem] leading-snug font-medium";

export function Dashboard() {
  const { view, samples, connected, forkFailed } = useClass();
  const fork = useAction();
  const stuck = view.students.filter((s) => s.stuckSince).sort((a, b) => a.stuckSince!.localeCompare(b.stuckSince!));
  const others = view.students.filter((s) => !s.stuckSince);
  const problem = fork.error || (forkFailed ? "Fork class did not work. Student machines were not replaced. Try again." : "");

  return (
    <div className="flex min-h-dvh flex-col">
      <TopBar />

      <div className="grid flex-1 grid-cols-1 content-start gap-2 px-4 pb-4 lg:grid-cols-[minmax(0,1fr)_18.25rem] lg:grid-rows-[auto_auto_1fr] lg:gap-x-5 lg:px-6">
        <section aria-label="How students join" className="rounded-3xl bg-sun px-5 py-4 lg:col-start-2">
          <p className="text-sm font-medium">Join at <span className="break-all">{location.host}</span></p>
          <strong data-code className="block text-5xl leading-tight font-extrabold tracking-[.03em] select-all">{view.code}</strong>
          <p className="text-sm font-medium">and the class password</p>
        </section>
        <div className="grid grid-cols-2 gap-2 lg:col-start-2">
          <Link to={view.teacher.id} className={`${TILE} bg-sand hover:bg-line`}>
            <span className={TILE_NAME}>My machine</span>
            <span className={TILE_TEXT}>{WORD[view.teacher.state]}</span>
          </Link>
          <AskFirst {...question(view)} disabled={view.forking || fork.busy || view.teacher.state !== "live"}
            className={`${TILE} bg-orange hover:bg-[#ff7d4d] disabled:cursor-default disabled:bg-sand disabled:text-muted`}
            label={<>
              <span className={TILE_NAME}>{view.forking ? "Forking..." : "Fork class"}</span>
              <span className={TILE_TEXT}>{view.students.length === 1 ? "To 1 student" : `To ${view.students.length} students`}</span>
            </>}
            onYes={() => void fork.run(() => api("POST", `/classes/${view.id}/fork`, { replace: true }))} />
        </div>
        <main className="min-w-0 pt-3 lg:col-start-1 lg:row-span-3 lg:row-start-1 lg:pt-0">
          <div className="mb-3 flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
            <h1 className="min-w-0 truncate pb-1 text-[2.75rem] leading-tight"><bdi>{view.name}</bdi></h1>
            <p role="status" className="font-medium text-muted">
              {view.students.length} {view.students.length === 1 ? "student" : "students"}
              {stuck.length > 0 && <>, <strong className="rounded-full bg-ink px-3 py-1 font-semibold text-sun">{stuck.length} stuck</strong></>}
            </p>
          </div>
          {(problem || !connected) && (
            <div className="mb-3">
              {problem && <Problem text={problem} />}
              {!connected && <p role="status" className="text-sm text-muted">Connection lost. Reconnecting...</p>}
            </div>
          )}
          {view.students.length === 0
            ? <p className="rounded-3xl bg-sand px-6 py-20 text-center text-2xl font-semibold tracking-tight text-balance">Nobody has joined yet. Give students the code, and set up your machine while they come in.</p>
            : (
              <ul className="grid grid-cols-2 gap-1.5 sm:grid-cols-3 lg:grid-cols-5 xl:grid-cols-6">
                {[...stuck, ...others].map((s) => <li key={s.id} style={colours(s.id)}><Student machine={s} /></li>)}
              </ul>
            )}
        </main>

        <aside className="flex flex-col gap-2 lg:col-start-2">
          <div className="rounded-3xl bg-sand p-5"><Memory samples={samples} /></div>
          {view.debugs.length > 0 && (
            <nav aria-label="Your copies" className="rounded-3xl bg-sand px-5 py-4">
              <h2 className="text-muted">Your copies</h2>
              {view.debugs.map((d) => (
                <Link key={d.id} to={d.id} className="flex min-h-11 items-center justify-between gap-3 text-sm font-semibold hover:underline">
                  <bdi className="min-w-0 truncate">{d.owner}</bdi><State state={d.state} removing={d.state === "resetting"} />
                </Link>
              ))}
            </nav>
          )}
          <Manage view={view} />
        </aside>
      </div>
    </div>
  );
}

function Manage({ view }: { view: ClassView }) {
  const [link, setLink] = useState("");
  const { run, busy, error } = useAction();
  const go = useNavigate();
  const row = "flex min-h-11 w-full items-center text-left text-sm font-semibold hover:underline disabled:text-muted";
  return (
    <section aria-label="This class" className="rounded-3xl bg-sand px-5 py-3">
      {link ? (
        <label className="block py-2 text-sm font-medium">
          Open this link on your other device. It works once and makes that device a teacher, so keep it from students.
          <input readOnly value={link} autoFocus onFocus={(e) => e.target.select()} className="mt-2 block min-h-11 w-full rounded-xl bg-white px-3 font-mono text-sm" />
        </label>
      ) : (
        <button type="button" className={row} disabled={busy} onClick={() => void run(async () => {
          const { key } = await api<{ key: string }>("POST", `/classes/${view.id}/key`);
          setLink(`${location.origin}/teach#${key}`);
        })}>Teach from another device</button>
      )}
      <AskFirst className={row} disabled={busy} label="End class" title="End this class?" yes="End class"
        lost="Every machine in it is deleted, with all work on it. This cannot be undone."
        onYes={() => void run(async () => { await api("DELETE", `/classes/${view.id}`); await go("/teach", { replace: true }); })} />
      {error && <Problem text={error} />}
      <p className="pb-2 text-xs text-muted">Ends by itself after a day, or when nobody has it open for an hour.</p>
    </section>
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
  const look = stuckSince ? "bg-ink text-white"
    : state === "live" ? "bg-(--tint)"
    : state === "error" ? "bg-white inset-ring-3 inset-ring-alarm"
    : state === "waiting" ? "bg-sand" : "bg-sand animate-pulse motion-reduce:animate-none";
  return (
    <button type="button" onClick={() => void go(machine.id)}
      className={`${TILE} ${look}`}>
      <bdi className={`block w-full truncate ${TILE_NAME}`}>{machine.owner}</bdi>
      <span className={`line-clamp-2 ${TILE_TEXT} ${stuckSince ? "text-sun" : ""}`}>
        {stuckSince && <Stuck since={stuckSince} />}
        {(!stuckSince || state !== "live") && WORD[state]}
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
