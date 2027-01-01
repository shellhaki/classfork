import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import type { StudentMessage, StudentView } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { useLive } from "./live";
import { FullPage, LiveTerminal } from "./Screen";
import { AskFirst, Button, Notice, Problem, resetFailed, useAction } from "./ui";

export function Student() {
  const [me, setMe] = useState<StudentView | null>(null);
  const go = useNavigate();
  const stuck = useAction();
  const reset = useAction();
  const leave = () => void go("/join", { replace: true, state: me && "left" });
  const connected = useLive<StudentMessage>("/me/live", (message) => setMe(message.me), leave);

  useEffect(() => {
    let gone = false;
    api<StudentView>("GET", "/me").then(
      // The live socket may have been faster, and what it sent is newer.
      (view) => { if (!gone) setMe((now) => now ?? view); },
      (e: unknown) => {
        if (!gone && e instanceof CallFailed && (e.code === "not-signed-in" || e.code === "not-found"))
          void go("/join", { replace: true });
      });
    return () => { gone = true; };
  }, [go]);

  if (!me) return <FullPage><Notice working text="Finding your machine..." /></FullPage>;
  const { machine } = me;
  const isStuck = machine.stuckSince !== null;
  const resetButton = (
    <AskFirst label="Reset my machine" title="Reset your machine?" yes="Reset it"
      lost="Files you changed since the class started will be gone." disabled={reset.busy}
      onYes={() => void reset.run(() => api("POST", `/machines/${machine.id}/reset`))} />
  );

  return (
    <FullPage id={machine.id}>
      <header className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-2 p-3">
        <div className="flex min-w-0 flex-1 basis-40 items-center gap-3">
          <h1 className="min-w-0 text-sm leading-snug font-normal tracking-normal">
            <bdi className="block truncate text-base font-bold tracking-tight">{me.name}</bdi>
            <bdi className="block truncate">{me.className}</bdi>
          </h1>
        </div>
        {machine.state === "live" && (
          <div className="flex gap-2">
            {/* Asking for help must not take the keyboard away from the terminal. */}
            <Button solid={!isStuck} aria-disabled={stuck.busy} onPointerDown={(e) => e.preventDefault()} onMouseDown={(e) => e.preventDefault()} onClick={() =>
              void stuck.run(() => api("POST", `/machines/${machine.id}/stuck`, { stuck: !isStuck }))}>
              {isStuck ? "I'm fine now" : "I'm stuck"}
            </Button>
            {resetButton}
          </div>
        )}
        <div className="w-full empty:hidden">
          {isStuck && machine.state === "live" && <p role="status" className="rounded-xl bg-ink px-4 py-2.5 text-sm font-semibold text-sun">Your teacher has been told. You can keep working.</p>}
          {!connected && <p role="status" className="text-sm">Connection lost. Reconnecting...</p>}
          {resetFailed(machine) && !reset.error && <Problem text="The reset did not work. This is still your old machine, with your files." />}
          {(stuck.error || reset.error) && <Problem text={stuck.error || reset.error} />}
        </div>
      </header>
      <main className="min-h-0 flex-1 lg:px-3 lg:pb-3">
        {machine.state === "live" && <LiveTerminal machineId={machine.id} />}
        {machine.state === "waiting" && <Notice id={machine.id} working text="You're in. Your teacher will start the class soon." />}
        {machine.state === "forking" && <Notice id={machine.id} working text="Making your machine..." />}
        {machine.state === "resetting" && <Notice id={machine.id} working text="Getting you a fresh machine..." />}
        {machine.state === "error" && <Notice id={machine.id} text={machine.problem ?? "Something went wrong."}>{resetButton}</Notice>}
      </main>
    </FullPage>
  );
}
