import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ClassView } from "@classfork/shared";
import { api, CallFailed } from "./api";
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

  if (classes === null) return <Notice text="Loading..." />;
  if (classes === "failed")
    return <Notice text="Cannot reach the server."><Button onClick={() => void load()}>Try again</Button></Notice>;
  if (classes === "sign-in") return <SignIn onDone={load} />;
  return <Classes classes={classes} />;
}

function SignIn({ onDone }: { onDone: () => Promise<void> }) {
  const [password, setPassword] = useState("");
  const { run, busy, error } = useAction();
  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center gap-8 p-6">
      <h1 className="text-3xl font-semibold tracking-tight">Teacher sign-in</h1>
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
    </main>
  );
}

function Classes({ classes }: { classes: Summary[] }) {
  const [name, setName] = useState("");
  const { run, busy, error } = useAction();
  const go = useNavigate();
  return (
    <main className="mx-auto flex max-w-2xl flex-col gap-8 px-6 py-12">
      <h1 className="text-3xl font-semibold tracking-tight">Your classes</h1>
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
        <Button solid type="submit" className="h-12" disabled={busy}>{busy ? "Making it..." : "New class"}</Button>
        <div className="w-full empty:hidden">{error && <Problem text={error} />}</div>
      </form>
      {classes.length === 0 ? <p className="text-neutral-700">No classes yet.</p> : (
        <ul className="border-t border-neutral-300">
          {classes.map((c) => (
            <li key={c.id} className="border-b border-neutral-300">
              <Link to={`/teach/${c.id}`} className="flex min-h-12 items-center justify-between gap-4 px-2 hover:bg-neutral-100">
                <bdi className="min-w-0 truncate font-medium">{c.name}</bdi>
                <span className="font-mono tracking-widest">{c.code}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </main>
  );
}
