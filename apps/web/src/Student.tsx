import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import type { StudentMessage, StudentView } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { useLive } from "./live";
import { FullPage, LiveTerminal } from "./Screen";
import { AskFirst, Button, Notice, Problem, useAction } from "./ui";

export function Student() {
  const [me, setMe] = useState<StudentView | null>(null);
  const go = useNavigate();
  const stuck = useAction();
  const reset = useAction();
  const leave = () => void go("/", { replace: true });
  const connected = useLive<StudentMessage>("/me/live", (message) => setMe(message.me), leave);

  useEffect(() => {
    let gone = false;
    api<StudentView>("GET", "/me").then(
      // The live socket may have been faster, and what it sent is newer.
      (view) => { if (!gone) setMe((now) => now ?? view); },
      (e: unknown) => {
        if (!gone && e instanceof CallFailed && (e.code === "not-signed-in" || e.code === "not-found"))
          void go("/", { replace: true });
      });
    return () => { gone = true; };
  }, [go]);

  if (!me) return <FullPage><Notice text="Loading your machine..." /></FullPage>;
  const { machine } = me;
  const isStuck = machine.stuckSince !== null;
  const resetButton = (
    <AskFirst label="Reset my machine" title="Reset your machine?" yes="Reset it"
      lost="Files you changed since the class started will be gone." disabled={reset.busy}
      onYes={() => void reset.run(() => api("POST", `/machines/${machine.id}/reset`))} />
  );

  return (
    <FullPage>
      <header className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-2 px-3 py-2">
        <h1 className="min-w-0 flex-1 basis-40 truncate text-sm">
          <bdi className="font-semibold">{me.name}</bdi> in <bdi>{me.className}</bdi>
        </h1>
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
          {isStuck && machine.state === "live" && <p role="status" className="text-sm">Your teacher has been told. You can keep working.</p>}
          {!connected && <p role="status" className="text-sm">Connection lost. Reconnecting...</p>}
          {(stuck.error || reset.error) && <Problem text={stuck.error || reset.error} />}
        </div>
      </header>
      <main className="min-h-0 flex-1 border-t border-black">
        {machine.state === "live" && <LiveTerminal machineId={machine.id} />}
        {machine.state === "waiting" && <Notice text="You're in. Your teacher will start the class soon." />}
        {machine.state === "forking" && <Notice text="Making your machine..." />}
        {machine.state === "resetting" && <Notice text="Getting you a fresh machine..." />}
        {machine.state === "error" && <Notice text={machine.problem ?? "Something went wrong."}>{resetButton}</Notice>}
      </main>
    </FullPage>
  );
}
