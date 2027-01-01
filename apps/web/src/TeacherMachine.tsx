import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import type { MachineView } from "@classfork/shared";
import { api } from "./api";
import { useClass } from "./ClassPage";
import { FullPage, LiveTerminal } from "./Screen";
import { AskFirst, Button, Notice, Problem, resetFailed, useAction } from "./ui";

export function TeacherMachine() {
  const { view } = useClass();
  const { machineId } = useParams();
  const machine = [view.teacher, ...view.students, ...view.debugs].find((m) => m.id === machineId);
  // The key gives each machine its own terminal and errors.
  return machine ? <Machine key={machine.id} machine={machine} /> : <Missing key={machineId} />;
}

// A new copy is here a moment before the live message that names it.
function Missing() {
  const [late, setLate] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setLate(true), 2000);
    return () => clearTimeout(timer);
  }, []);
  return (
    <FullPage>
      <Notice working={!late} text={late ? "This machine does not exist any more." : "Opening..."}>
        {late && <Link to=".." relative="path" className="underline">Back to the class</Link>}
      </Notice>
    </FullPage>
  );
}

function Machine({ machine }: { machine: MachineView }) {
  const { view, connected } = useClass();
  const act = useAction();
  const go = useNavigate();
  const back = `/teach/${view.id}`;
  const { kind, state } = machine;
  // A copy looks like the machine it was made from.
  const look = kind === "teacher" ? undefined : machine.debugOf ?? machine.id;
  const copy = view.debugs.find((d) => d.debugOf === machine.id && d.state !== "resetting");

  const reset = kind !== "debug" && (
    <AskFirst label="Reset" disabled={act.busy} yes="Reset it"
      title={kind === "teacher" ? "Reset your machine?" : `Reset ${machine.owner}'s machine?`}
      lost={kind === "teacher"
        ? "Everything you set up in it will be gone. Student machines stay as they are."
        : "Files they changed since the class started will be gone."}
      onYes={() => void act.run(() => api("POST", `/machines/${machine.id}/reset`))} />
  );
  const remove = kind === "debug" && (
    <Button disabled={act.busy} onClick={() => void act.run(async () => {
      await api("DELETE", `/machines/${machine.id}`);
      await go(back);
    })}>Remove copy</Button>
  );

  return (
    <FullPage id={look}>
      <header className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-2 p-3">
        <Link to={back} className="inline-flex min-h-11 items-center rounded-full px-3 text-sm font-medium hover:underline">← Back to the class</Link>
        <h1 className="min-w-0 flex-1 basis-40 truncate text-base font-bold tracking-tight">
          {kind === "teacher" && "Your machine. Fork class copies it as it is."}
          {kind === "student" && <><bdi>{machine.owner}</bdi>'s own machine{machine.stuckSince && ". Stuck"}</>}
          {kind === "debug" && <>Your copy of <bdi>{machine.owner}</bdi>'s machine. They keep working on theirs.</>}
        </h1>
        <div className="flex gap-2">
          {kind === "student" && copy && (
            <Button solid onClick={() => void go(`${back}/${copy.id}`)}>Open your copy</Button>
          )}
          {kind === "student" && !copy && state === "live" && (
            <Button solid disabled={act.busy} onClick={() => void act.run(async () => {
              const made = await api<MachineView>("POST", `/machines/${machine.id}/debug`);
              await go(`${back}/${made.id}`);
            })}>{act.busy ? "Copying..." : "Debug a copy"}</Button>
          )}
          {state === "live" && reset}
          {(state === "live" || state === "error") && remove}
        </div>
        <div className="w-full empty:hidden">
          {act.error && <Problem text={act.error} />}
          {resetFailed(machine) && !act.error && <Problem text="The reset did not work. This is still the old machine." />}
          {!connected && <p role="status" className="text-sm">Connection lost. Reconnecting...</p>}
        </div>
      </header>
      <main className="min-h-0 flex-1 lg:px-3 lg:pb-3">
        {state === "live" && <LiveTerminal machineId={machine.id} />}
        {state === "waiting" && <Notice id={look} text="No machine yet. Fork class makes one." />}
        {state === "forking" && <Notice id={look} working text={kind === "debug" ? "Making your copy..." : "Making the machine..."} />}
        {state === "resetting" && <Notice id={look} working text={kind === "debug" ? "Removing the copy..." : "Getting a fresh machine..."} />}
        {state === "error" && (
          // The API's text says "Press Reset", and a copy has no reset.
          <Notice id={look} text={kind === "debug" ? "This copy did not work. Remove it and try again." : machine.problem ?? "Something went wrong."}>
            {reset}
          </Notice>
        )}
      </main>
    </FullPage>
  );
}
