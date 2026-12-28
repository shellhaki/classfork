import { useEffect, useRef, useState } from "react";
import type { ComponentProps, ReactNode } from "react";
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
    ? "bg-black text-white hover:bg-neutral-700"
    : "bg-white text-black hover:bg-neutral-100";
  return (
    <button type="button" {...rest}
      className={`min-h-11 border border-black px-4 text-sm font-medium whitespace-nowrap disabled:cursor-default disabled:border-neutral-300 disabled:bg-neutral-100 disabled:text-neutral-600 ${look} ${className}`} />
  );
}

export function Field({ label, className = "", ...rest }: ComponentProps<"input"> & { label: string }) {
  return (
    <label className="block text-sm font-medium">
      {label}
      <input {...rest} className={`mt-1 block h-12 w-full border border-neutral-500 bg-white px-3 text-base font-normal ${className}`} />
    </label>
  );
}

export function Problem({ text }: { text: string }) {
  return <p role="alert" className={text ? "text-sm font-medium" : "sr-only"}>{text}</p>;
}

export function Notice({ text, children }: { text: string; children?: ReactNode }) {
  return (
    <div className="flex h-full min-h-64 flex-col items-center justify-center gap-4 p-6 text-center">
      <p role="status" className="max-w-md text-lg text-balance">{text}</p>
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
          className="w-[min(26rem,calc(100vw-2rem))] border border-black bg-white p-6 text-black backdrop:bg-black/60">
          <h2 id="ask-title" className="text-lg font-semibold">{title}</h2>
          <p id="ask-lost" className="mt-2">{lost}</p>
          <div className="mt-6 flex flex-wrap justify-end gap-2">
            <Button autoFocus onClick={() => box.current?.close()}>Cancel</Button>
            <Button solid onClick={() => { box.current?.close(); onYes(); }}>{yes}</Button>
          </div>
        </dialog>
      )}
    </>
  );
}
