import { useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import type { StudentView } from "@classfork/shared";
import { api, CallFailed } from "./api";
import { Entrance } from "./Entrance";
import { Button, Field, Problem, useAction } from "./ui";

export function Join() {
  const [query] = useSearchParams();
  const [code, setCode] = useState(query.get("code")?.toUpperCase() ?? "");
  const [name, setName] = useState("");
  const { run, busy, error } = useAction();
  const go = useNavigate();

  return (
    <Entrance title="Join your class" text="You get your own Linux machine, already set up by your teacher.">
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
          className="h-14 text-2xl font-bold tracking-[.12em]" />
        <Field label="Your name" value={name} onChange={(e) => setName(e.target.value)}
          required autoFocus={!!code} maxLength={40} autoComplete="name" />
        <Button solid type="submit" className="min-h-12 text-base" disabled={busy}>{busy ? "Joining..." : "Join"}</Button>
        <Problem text={error} />
      </form>
    </Entrance>
  );
}
