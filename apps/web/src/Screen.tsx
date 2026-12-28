import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Terminal } from "./Terminal";
import type { TerminalHandle } from "./Terminal";
import { KEYS, withCtrl } from "./keys";

// Fills exactly what the on-screen keyboard leaves free. iPhones do not shrink
// the page for the keyboard, they slide it, so follow the offset too.
export function FullPage({ children }: { children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const view = window.visualViewport;
    if (!view) return;
    const fit = () => {
      if (!box.current || view.scale !== 1) return;
      box.current.style.height = `${view.height}px`;
      box.current.style.top = `${view.offsetTop}px`;
    };
    fit();
    view.addEventListener("resize", fit);
    view.addEventListener("scroll", fit);
    return () => {
      view.removeEventListener("resize", fit);
      view.removeEventListener("scroll", fit);
    };
  }, []);
  return <div ref={box} className="fixed inset-x-0 top-0 flex h-dvh flex-col bg-white">{children}</div>;
}

const BAR = [
  ["Tab", KEYS.Tab, "Tab"], ["Esc", KEYS.Esc, "Escape"],
  ["←", KEYS.Left, "Left"], ["↑", KEYS.Up, "Up"], ["↓", KEYS.Down, "Down"], ["→", KEYS.Right, "Right"],
] as const;

// Mount only while the machine is live.
export function LiveTerminal({ machineId }: { machineId: string }) {
  const handle = useRef<TerminalHandle>(null);
  const armed = useRef(false);
  const [ctrl, setCtrl] = useState(false);
  const arm = (on: boolean) => { armed.current = on; setCtrl(on); };
  const key = "h-12 min-w-0 border-l border-neutral-700 font-mono text-sm first:border-l-0 touch-manipulation select-none active:bg-neutral-600";

  return (
    <div className="flex h-full flex-col bg-black">
      <div className="min-h-0 flex-1 overflow-hidden p-1">
        <Terminal machineId={machineId}
          onReady={(ready) => { handle.current = ready; if (matchMedia("(pointer: fine)").matches) ready.focus(); }}
          mapInput={(text) => {
            // Longer pieces are pastes or the terminal answering a program.
            if (!armed.current || text.length !== 1) return text;
            arm(false);
            return withCtrl(text);
          }} />
      </div>
      <div role="toolbar" aria-label="Terminal keys" onPointerDown={(e) => e.preventDefault()}
        className="hidden shrink-0 grid-cols-7 border-t border-neutral-700 bg-neutral-900 text-white any-pointer-coarse:grid">
        <button type="button" aria-pressed={ctrl} onClick={() => arm(!armed.current)}
          className={`${key} ${ctrl ? "bg-white text-black underline" : ""}`}>Ctrl</button>
        {BAR.map(([label, text, name]) => (
          <button key={name} type="button" aria-label={name} className={key}
            onClick={() => handle.current?.send(text)}>{label}</button>
        ))}
      </div>
    </div>
  );
}
