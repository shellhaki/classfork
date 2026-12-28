import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ClassView } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { Entrance } from "./Entrance";
import { Logo } from "./Mark";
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
    <main className="mx-auto flex max-w-3xl flex-col gap-10 px-6 py-8 sm:py-10">
      <Logo />
      <h1 className="text-4xl font-medium">Your classes</h1>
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
        <Button solid type="submit" className="min-h-12" disabled={busy}>{busy ? "Making it..." : "New class"}</Button>
        <div className="w-full empty:hidden">{error && <Problem text={error} />}</div>
      </form>
      {classes.length === 0 ? <p className="text-muted">No classes yet. Name one above to start your machine.</p> : (
        <ul className="overflow-hidden rounded-2xl bg-plate inset-ring inset-ring-white/8">
          {classes.map((c) => (
            <li key={c.id} className="border-line not-first:border-t">
              <Link to={`/teach/${c.id}`} className="flex min-h-16 items-center justify-between gap-4 px-5 -outline-offset-2 hover:bg-white/6">
                <bdi className="min-w-0 truncate font-medium">{c.name}</bdi>
                <span className="font-mono tracking-widest text-chalk">{c.code}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </main>
  );
}
