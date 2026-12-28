import { useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import type { StudentView } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { Button, Field, Problem, useAction } from "./ui";

export function Join() {
  const [query] = useSearchParams();
  const [code, setCode] = useState(query.get("code")?.toUpperCase() ?? "");
  const [name, setName] = useState("");
  const { run, busy, error } = useAction();
  const go = useNavigate();

  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center gap-8 p-6">
      <div>
        <h1 className="text-3xl font-semibold tracking-tight">Join your class</h1>
        <p className="mt-2 text-neutral-700">You get your own Linux machine, already set up by your teacher.</p>
      </div>
      <form className="flex flex-col gap-4" onSubmit={(event) => {
        event.preventDefault();
        void run(async () => {
          try {
            await api<StudentView>("POST", "/join", { code, name });
          } catch (e) {
            if (e instanceof CallFailed && e.code === "not-found")
              throw new CallFailed(e.code, "No class has that code. Check it with your teacher.");
            throw e;
          }
          await go("/machine");
        });
      }}>
        <Field label="Class code" value={code} onChange={(e) => setCode(e.target.value.toUpperCase())}
          required autoFocus={!code} autoComplete="off" autoCapitalize="characters" autoCorrect="off" spellCheck={false}
          className="font-mono tracking-widest" />
        <Field label="Your name" value={name} onChange={(e) => setName(e.target.value)}
          required autoFocus={!!code} maxLength={40} autoComplete="name" />
        <Button solid type="submit" disabled={busy}>{busy ? "Joining..." : "Join"}</Button>
        <Problem text={error} />
      </form>
    </main>
  );
}
