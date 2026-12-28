import { useEffect, useRef } from "react";
import { Terminal as Xterm } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { CLOSE } from "@classfork/shared";

export interface TerminalHandle { send(text: string): void; focus(): void }

// Mount this only while the machine's state is "live".
export function Terminal({ machineId, onReady, mapInput }: {
  machineId: string;
  onReady?: (handle: TerminalHandle) => void;
  mapInput?: (text: string) => string; // the key bar uses this for a sticky Ctrl
}) {
  const box = useRef<HTMLDivElement>(null);
  const map = useRef(mapInput);
  map.current = mapInput;

  useEffect(() => {
    const term = new Xterm({ fontFamily: getComputedStyle(document.documentElement).getPropertyValue("--font-mono"), theme: { background: "#17120f", foreground: "#f7f2ec", cursor: "#ffd43a", selectionBackground: "#ffd43a44" }, fontSize: 14, cursorBlink: true, scrollback: 5000 });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(box.current!);
    fit.fit();

    const encoder = new TextEncoder();
    let socket: WebSocket | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let tries = 0;
    let done = false;

    const send = (text: string) => {
      if (socket?.readyState === WebSocket.OPEN) socket.send(encoder.encode(text));
    };
    const sendSize = () => {
      if (socket?.readyState === WebSocket.OPEN)
        socket.send(JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }));
    };

    function open() {
      const scheme = location.protocol === "https:" ? "wss" : "ws";
      socket = new WebSocket(`${scheme}://${location.host}/api/machines/${machineId}/terminal`);
      socket.binaryType = "arraybuffer";
      socket.onopen = () => { tries = 0; term.reset(); sendSize(); };
      socket.onmessage = (event) => term.write(new Uint8Array(event.data as ArrayBuffer));
      socket.onclose = (event) => {
        if (done || event.code === CLOSE.notSignedIn || event.code === CLOSE.notYours) return;
        timer = setTimeout(open, Math.min(500 * 2 ** tries++, 8000));
      };
    }
    open();

    const typed = term.onData((text) => send(map.current ? map.current(text) : text));
    const sized = term.onResize(sendSize);
    const watcher = new ResizeObserver(() => fit.fit());
    watcher.observe(box.current!);
    onReady?.({ send, focus: () => term.focus() });

    return () => {
      done = true;
      clearTimeout(timer);
      watcher.disconnect();
      typed.dispose();
      sized.dispose();
      socket?.close();
      term.dispose();
    };
  }, [machineId]);

  return <div ref={box} className="h-full w-full" />;
}
