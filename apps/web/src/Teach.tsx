import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ClassView } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { colours } from "./Blocks";
import { Entrance } from "./Entrance";
import { TopBar } from "./TopBar";
import { Button, Field, Notice, Problem, useAction } from "./ui";

type Summary = Pick<ClassView, "id" | "name" | "code">;

export function Teach() {
  const [classes, setClasses] = useState<Summary[] | "sign-in" | "failed" | null>(null);
  const load = useCallback(async () => {
    try {
      setClasses(await api<Summary[]>("GET", "/classes"));
    } catch (e) {
      // A student's cookie gives "not-yours" here. They may still know the password.
      const signIn = e instanceof CallFailed && (e.code === "not-signed-in" || e.code === "not-yours");
      setClasses(signIn ? "sign-in" : "failed");
    }
  }, []);
  useEffect(() => { void load(); }, [load]);

  if (classes === null) return <Notice working text="Opening your classes..." />;
  if (classes === "failed")
    return <Notice text="Cannot reach the server."><Button onClick={() => void load()}>Try again</Button></Notice>;
  if (classes === "sign-in") return <SignIn onDone={load} />;
  return <Classes classes={classes} />;
}

function SignIn({ onDone }: { onDone: () => Promise<void> }) {
  const [password, setPassword] = useState("");
  const { run, busy, error } = useAction();
  return (
    <Entrance title="Teacher sign-in" text="Set up one machine, then give every student a live copy of it.">
      <form className="flex flex-col gap-4" onSubmit={(event) => {
        event.preventDefault();
        void run(async () => {
          try {
            await api("POST", "/teacher/login", { password });
          } catch (e) {
            if (e instanceof CallFailed && e.code === "not-signed-in") throw new CallFailed(e.code, "Wrong password.");
            throw e;
          }
          await onDone();
        });
      }}>
        <Field label="Password" type="password" value={password} onChange={(e) => setPassword(e.target.value)}
          required autoFocus autoComplete="current-password" />
        <Button solid type="submit" disabled={busy}>{busy ? "Signing in..." : "Sign in"}</Button>
        <Problem text={error} />
      </form>
    </Entrance>
  );
}

function Classes({ classes }: { classes: Summary[] }) {
  const [name, setName] = useState("");
  const { run, busy, error } = useAction();
  const go = useNavigate();
  return (
    <><TopBar />
    <main className="mx-auto flex max-w-3xl flex-col gap-8 px-5 py-10">
      <h1 className="text-6xl">Your classes</h1>
      <form className="flex flex-wrap items-end gap-3" onSubmit={(event) => {
        event.preventDefault();
        void run(async () => {
          const made = await api<ClassView>("POST", "/classes", { name });
          await go(`/teach/${made.id}`);
        });
      }}>
        <div className="min-w-48 flex-1">
          <Field label="Name of the new class" value={name} onChange={(e) => setName(e.target.value)} required maxLength={40} autoComplete="off" />
        </div>
        <Button solid type="submit" className="min-h-12 px-7" disabled={busy}>{busy ? "Making it..." : "New class"}</Button>
        <div className="w-full empty:hidden">{error && <Problem text={error} />}</div>
      </form>
      {classes.length === 0 ? <p className="text-muted">No classes yet. Name one above to start your machine.</p> : (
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
      )}
    </main></>
  );
}
