import { useEffect, useRef, useState } from "react";
import type { ComponentProps, ReactNode } from "react";
import type { MachineState } from "@classfork/shared";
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
    ? "bg-ink text-white hover:bg-[#24395f]"
    : "bg-sheet text-ink inset-ring inset-ring-[#b9c1cf] hover:bg-paper";
  return (
    <button type="button" {...rest}
      className={`inline-flex min-h-11 items-center justify-center rounded-lg px-4 text-sm font-medium whitespace-nowrap disabled:cursor-default disabled:bg-[#e6e9ef] disabled:text-muted disabled:inset-ring-0 ${look} ${className}`} />
  );
}

export function Field({ label, className = "", ...rest }: ComponentProps<"input"> & { label: string }) {
  return (
    <label className="block text-sm font-medium">
      {label}
      <input {...rest} className={`mt-2 block min-h-12 w-full rounded-lg border border-[#8a94a8] bg-sheet px-3.5 text-base font-normal hover:border-ink ${className}`} />
    </label>
  );
}

export function Problem({ text }: { text: string }) {
  return <p role="alert" className={text ? "text-sm font-medium text-alarm" : "sr-only"}>{text}</p>;
}

const LAMP: Record<MachineState, string> = {
  waiting: "bg-[#9aa3b4]", live: "bg-live", forking: "bg-ink animate-pulse motion-reduce:animate-none",
  resetting: "bg-ink animate-pulse motion-reduce:animate-none", error: "bg-alarm",
};
const WORD: Record<MachineState, string> = {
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

export function Notice({ text, children, working }: { text: string; children?: ReactNode; working?: boolean }) {
  return (
    <div className="flex h-full min-h-64 flex-col items-center justify-center gap-6 p-6 text-center">
      <Mark className="size-14 text-ink" filling={working} />
      <p role="status" className="max-w-md font-serif text-2xl text-balance">{text}</p>
      {children}
    </div>
  );
}

// A button that says what will be lost before it does anything.
export function AskFirst({ label, title, lost, yes, onYes, disabled, solid }: {
  label: string; title: string; lost: string; yes: string;
  onYes: () => void; disabled?: boolean; solid?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDialogElement>(null);
  useEffect(() => { if (open) box.current?.showModal(); }, [open]);
  return (
    <>
      <Button solid={solid} disabled={disabled} onClick={() => setOpen(true)}>{label}</Button>
      {open && (
        <dialog ref={box} onClose={() => setOpen(false)} aria-labelledby="ask-title" aria-describedby="ask-lost"
          className="w-[min(27rem,calc(100vw-2rem))] rounded-2xl bg-sheet p-6 text-ink shadow-2xl backdrop:bg-ink/40">
          <h2 id="ask-title" className="font-serif text-xl font-semibold">{title}</h2>
          <p id="ask-lost" className="mt-2 text-muted">{lost}</p>
          <div className="mt-6 flex flex-wrap justify-end gap-2">
            <Button autoFocus onClick={() => box.current?.close()}>Cancel</Button>
            <Button solid onClick={() => { box.current?.close(); onYes(); }}>{yes}</Button>
          </div>
        </dialog>
      )}
    </>
  );
}
