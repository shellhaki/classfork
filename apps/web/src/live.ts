import { useEffect, useRef, useState } from "react";
import { CLOSE } from "@classfork/shared";

// Keeps a live socket open and hands over every message. Says whether it is
// connected. onRefused runs when the server will never let this browser in.
export function useLive<T>(path: string, onMessage: (message: T) => void, onRefused: () => void) {
  const [connected, setConnected] = useState(false);
  const handlers = useRef({ onMessage, onRefused });
  useEffect(() => { handlers.current = { onMessage, onRefused }; });

  useEffect(() => {
    let socket: WebSocket | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let tries = 0;
    let done = false;

    function open() {
      clearTimeout(timer);
      const scheme = location.protocol === "https:" ? "wss" : "ws";
      socket = new WebSocket(`${scheme}://${location.host}/api${path}`);
      socket.onmessage = (event) => {
        if (done) return;
        tries = 0;
        setConnected(true);
        handlers.current.onMessage(JSON.parse(event.data as string) as T);
      };
      socket.onclose = (event) => {
        if (done) return;
        setConnected(false);
        if (event.code === CLOSE.notSignedIn || event.code === CLOSE.notYours) {
          handlers.current.onRefused();
          return;
        }
        timer = setTimeout(open, Math.min(500 * 2 ** tries++, 8000));
      };
    }
    // A phone that wakes up or finds its network should not wait out the timer.
    const hurry = () => {
      if (document.visibilityState === "visible" && socket?.readyState === WebSocket.CLOSED) open();
    };
    open();
    window.addEventListener("online", hurry);
    document.addEventListener("visibilitychange", hurry);

    return () => {
      done = true;
      clearTimeout(timer);
      window.removeEventListener("online", hurry);
      document.removeEventListener("visibilitychange", hurry);
      socket?.close();
    };
  }, [path]);

  return connected;
}
