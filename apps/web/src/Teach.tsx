import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import type { ClassView } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { colours } from "./Blocks";
import { Entrance } from "./Entrance";
import { TopBar } from "./TopBar";
import { Button, Field, Notice, Problem, useAction } from "./ui";

type Summary = Pick<ClassView, "id" | "name" | "code">;

export function Teach() {
  const key = useLocation().hash.slice(1);
  return key ? <UseKey secret={key} /> : <Classes />;
}

// A link that the teacher made on another device. It works once.
function UseKey({ secret }: { secret: string }) {
  const [failed, setFailed] = useState("");
  const go = useNavigate();
  const sent = useRef(false);
  useEffect(() => {
    if (sent.current) return; // the first call spends the key
    sent.current = true;
    // Out of the address bar and the history first.
    history.replaceState(null, "", "/teach");
    api<Summary>("POST", "/teacher/login", { key: secret }).then(
      (c) => void go(`/teach/${c.id}`, { replace: true }),
      (e: unknown) => setFailed(e instanceof CallFailed && e.code === "not-signed-in"
        ? "This link was used already, or the class has ended." : "Cannot open this link now. Make a new one."));
  }, [secret, go]);
  return failed
    ? <Notice text={failed}><Button onClick={() => void go("/teach", { replace: true })}>Your classes</Button></Notice>
    : <Notice working text="Opening your class..." />;
}

function Classes() {
  const [classes, setClasses] = useState<Summary[] | "failed" | null>(null);
  const load = useCallback(async () => {
    try {
      setClasses(await api<Summary[]>("GET", "/classes"));
    } catch (e) {
      setClasses(e instanceof CallFailed && e.code === "not-signed-in" ? [] : "failed");
    }
  }, []);
  useEffect(() => { void load(); }, [load]);

  if (classes === null) return <Notice working text="Opening your classes..." />;
  if (classes === "failed")
    return <Notice text="Cannot reach the server."><Button onClick={() => void load()}>Try again</Button></Notice>;
  if (classes.length === 0) return (
    <Entrance title="Create a class" text="You get a Linux machine and a class code. No account needed.">
      <Create />
      <p className="mt-8 text-muted">Here to learn? <Link className="font-bold text-ink underline underline-offset-4" to="/join">Join a class</Link></p>
    </Entrance>
  );
  return (
    <><TopBar />
    <main className="mx-auto grid max-w-5xl gap-x-14 gap-y-12 px-5 py-10 lg:grid-cols-[1.4fr_1fr]">
      <section>
        <h1 className="mb-8 text-6xl">Your classes</h1>
        <ul className="flex flex-col gap-2">
          {classes.map((c) => (
            <li key={c.id} style={colours(c.id)}>
              <Link to={`/teach/${c.id}`} className="flex h-20 items-center gap-5 rounded-2xl bg-(--tint) px-6 hover:brightness-105">
                <bdi className="min-w-0 flex-1 truncate text-2xl font-bold tracking-tight">{c.name}</bdi>
                <span className="font-semibold tracking-widest">{c.code}</span>
              </Link>
            </li>
          ))}
        </ul>
      </section>
      <section className="self-start rounded-3xl bg-sand p-7">
        <h2 className="mb-5 text-2xl font-bold tracking-tight">Create another</h2>
        <Create />
      </section>
    </main></>
  );
}

function Create() {
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const { run, busy, error } = useAction();
  const go = useNavigate();
  return (
    <form className="flex flex-col gap-4" onSubmit={(event) => {
      event.preventDefault();
      void run(async () => {
        const made = await api<ClassView>("POST", "/classes", { name, password });
        await go(`/teach/${made.id}`);
      });
    }}>
      <Field label="Class name" value={name} onChange={(e) => setName(e.target.value)} required maxLength={40} autoComplete="off" />
      <div>
        {/* Shown as typed: the teacher reads it out to the class anyway. */}
        <Field label="Class password" value={password} onChange={(e) => setPassword(e.target.value)} aria-describedby="password-help"
          required minLength={4} maxLength={100} autoComplete="off" autoCapitalize="none" autoCorrect="off" spellCheck={false} />
        <p id="password-help" className="mt-2 text-sm text-muted">Students type it to join, so do not use one of your own.</p>
      </div>
      <Button solid type="submit" className="min-h-12 text-base" disabled={busy}>{busy ? "Creating..." : "Create class"}</Button>
      <Problem text={error} />
    </form>
  );
}
