import { useEffect, useRef, useState } from "react";
import { Link, Outlet, useNavigate, useOutletContext, useParams } from "react-router";
import type { ClassView, LiveMessage, MemorySample } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { useLive } from "./live";
import { Notice } from "./ui";

interface Shared {
  view: ClassView;
  samples: MemorySample[];
  connected: boolean;
  forkFailed: boolean;
}
export const useClass = () => useOutletContext<Shared>();

const KEEP = 150; // five minutes, one every 2 seconds

// Holds the class while the teacher moves between the dashboard and terminals.
export function ClassPage() {
  const { classId } = useParams();
  return <Loaded key={classId} classId={classId!} />;
}

function Loaded({ classId }: { classId: string }) {
  const [view, setView] = useState<ClassView | null>(null);
  const [samples, setSamples] = useState<MemorySample[]>([]);
  const [missing, setMissing] = useState(false);
  const [forkFailed, setForkFailed] = useState(false);
  const fork = useRef({ running: false, replaced: false });
  const go = useNavigate();

  const connected = useLive<LiveMessage>(`/classes/${classId}/live`, (message) => {
    if (message.type === "memory") {
      setSamples((old) => [...old, message.sample].slice(-KEEP));
      return;
    }
    const next = message.class;
    setView(next);
    // The API has no error for a failed class fork: it just stops, and no
    // student's machine was touched.
    const seen = fork.current;
    if (next.forking) {
      if (!seen.running) { fork.current = { running: true, replaced: false }; setForkFailed(false); }
      if (next.students.some((s) => s.state !== "waiting" && s.state !== "live")) fork.current.replaced = true;
    } else if (seen.running) {
      fork.current = { running: false, replaced: false };
      setForkFailed(next.students.some((s) => s.state === "waiting") || (next.students.length > 0 && !seen.replaced));
    }
  }, () => void go("/teach", { replace: true }));

  useEffect(() => {
    let gone = false;
    api<ClassView>("GET", `/classes/${classId}`).then(
      (loaded) => { if (!gone) setView((now) => now ?? loaded); },
      (e: unknown) => {
        if (gone || !(e instanceof CallFailed)) return;
        if (e.code === "not-found") setMissing(true);
        if (e.code === "not-signed-in" || e.code === "not-yours") void go("/teach", { replace: true });
      });
    return () => { gone = true; };
  }, [classId, go]);

  if (missing) return <Notice text="This class does not exist."><Link className="underline" to="/teach">Your classes</Link></Notice>;
  if (!view) return <Notice working text="Opening the class..." />;
  return <Outlet context={{ view, samples, connected, forkFailed } satisfies Shared} />;
}
