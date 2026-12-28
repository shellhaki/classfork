import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { colours } from "./Blocks";
import { Terminal } from "./Terminal";
import type { TerminalHandle } from "./Terminal";
import { KEYS, withCtrl } from "./keys";

// Fills exactly what the on-screen keyboard leaves free. iPhones do not shrink
// the page for the keyboard, they slide it, so follow the offset too.
export function FullPage({ children, id }: { children: ReactNode; id?: string }) {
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
  return <div ref={box} style={id === undefined ? undefined : colours(id)} className={`fixed inset-x-0 top-0 flex h-dvh flex-col ${id === undefined ? "bg-sun" : "bg-(--tint)"}`}>{children}</div>;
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
  const size = "h-12 min-w-0 rounded-lg font-mono text-sm select-none focus-visible:outline-sun";

  return (
    <div className="flex h-full flex-col bg-ink lg:overflow-hidden lg:rounded-2xl">
      <div className="min-h-0 flex-1 overflow-hidden p-2 lg:p-4">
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
        className="hidden shrink-0 grid-cols-7 gap-1.5 bg-[#2b2420] p-2 pb-3 text-white any-pointer-coarse:grid">
        <button type="button" aria-pressed={ctrl} onClick={() => arm(!armed.current)}
          className={`${size} ${ctrl ? "bg-sun text-ink underline" : "bg-white/12 active:bg-white/30"}`}>Ctrl</button>
        {BAR.map(([label, text, name]) => (
          <button key={name} type="button" aria-label={name} className={`${size} bg-white/12 active:bg-white/30`}
            onClick={() => handle.current?.send(text)}>{label}</button>
        ))}
      </div>
    </div>
  );
}
