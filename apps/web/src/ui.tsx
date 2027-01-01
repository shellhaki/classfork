import { useEffect, useRef, useState } from "react";
import type { ComponentProps, ReactNode } from "react";
import type { MachineState, MachineView } from "@classfork/shared";
import { Blocks } from "./Blocks";
import { Mark } from "./Mark";
import { CallFailed } from "./api";

// Runs one call at a time and keeps its error, to show beside its button.
export function useAction() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const running = useRef(false);
  async function run(work: () => Promise<void>) {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setError("");
    try {
      await work();
    } catch (e) {
      setError(e instanceof CallFailed ? e.message : "Cannot reach the server. Try again.");
    } finally {
      running.current = false;
      setBusy(false);
    }
  }
  return { run, busy, error };
}

export function Button({ solid, className = "", ...rest }: ComponentProps<"button"> & { solid?: boolean }) {
  const look = solid
    ? "bg-ink text-white hover:bg-[#3a312b]"
    : "bg-white/75 text-ink hover:bg-white";
  return (
    <button type="button" {...rest}
      className={`inline-flex min-h-11 items-center justify-center rounded-xl px-5 text-sm font-bold whitespace-nowrap disabled:cursor-default disabled:bg-line disabled:text-muted ${look} ${className}`} />
  );
}

export function Field({ label, className = "", ...rest }: ComponentProps<"input"> & { label: string }) {
  return (
    <label className="block text-sm font-medium">
      {label}
      <input {...rest} className={`mt-2 block min-h-12 w-full rounded-xl border-2 border-[#8b8179] bg-white px-4 text-base font-medium hover:border-ink ${className}`} />
    </label>
  );
}

export function Problem({ text }: { text: string }) {
  return <p role="alert" className={text ? "text-sm font-medium text-alarm" : "sr-only"}>{text}</p>;
}

// A live machine without a fork time is the old one: its last reset failed.
export const resetFailed = (m: MachineView) => m.state === "live" && m.kind !== "debug" && m.forkMs === null;

const LAMP: Record<MachineState, string> = {
  waiting: "bg-[#8b8179]", live: "bg-[#0c8a5f]", forking: "bg-orange animate-pulse motion-reduce:animate-none",
  resetting: "bg-orange animate-pulse motion-reduce:animate-none", error: "bg-alarm",
};
export const WORD: Record<MachineState, string> = {
  waiting: "Waiting", forking: "Forking", live: "Live", resetting: "Resetting", error: "Error",
};

// A lamp never stands alone: the word is always beside it.
export function State({ state, removing }: { state: MachineState; removing?: boolean }) {
  return (
    <span className="inline-flex items-center gap-1.5 align-bottom">
      <i aria-hidden className={`size-1.5 shrink-0 rounded-full ${LAMP[state]}`} />
      {removing ? "Removing" : WORD[state]}
    </span>
  );
}

export function Notice({ text, children, working, id }: { text: string; children?: ReactNode; working?: boolean; id?: string }) {
  return (
    <div className="flex h-full min-h-64 flex-col items-center justify-center gap-6 p-6 text-center">
      {id === undefined
        ? <Mark className="size-14 text-ink" filling={working} />
        : <Blocks id={id} filling={working} className="w-full max-w-sm text-(--deep)" />}
      <p role="status" className="max-w-md text-3xl font-bold tracking-tight text-balance">{text}</p>
      {children}
    </div>
  );
}

// A button that says what will be lost before it does anything.
export function AskFirst({ label, title, lost, yes, onYes, disabled, className }: {
  label: ReactNode; title: string; lost: string; yes: string;
  onYes: () => void; disabled?: boolean; className?: string; // className: a look of its own
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDialogElement>(null);
  useEffect(() => { if (open) box.current?.showModal(); }, [open]);
  return (
    <>
      {className
        ? <button type="button" className={className} disabled={disabled} onClick={() => setOpen(true)}>{label}</button>
        : <Button disabled={disabled} onClick={() => setOpen(true)}>{label}</Button>}
      {open && (
        <dialog ref={box} onClose={() => setOpen(false)} aria-labelledby="ask-title" aria-describedby="ask-lost"
          className="w-[min(27rem,calc(100vw-2rem))] rounded-3xl bg-sand p-7 text-ink backdrop:bg-ink/60">
          <h2 id="ask-title" className="text-3xl leading-tight font-bold tracking-tight">{title}</h2>
          <p id="ask-lost" className="mt-3 text-muted">{lost}</p>
          <div className="mt-6 flex flex-wrap justify-end gap-2">
            <Button autoFocus onClick={() => box.current?.close()}>Cancel</Button>
            <Button solid onClick={() => { box.current?.close(); onYes(); }}>{yes}</Button>
          </div>
        </dialog>
      )}
    </>
  );
}
