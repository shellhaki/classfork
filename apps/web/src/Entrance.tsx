import type { ReactNode } from "react";
import { Logo, Mark } from "./Mark";

// The way in, for students and for the teacher.
export function Entrance({ title, text, children }: { title: string; text: string; children: ReactNode }) {
  return (
    <div className="grid min-h-dvh lg:grid-cols-2">
      <main className="flex flex-col p-6 sm:p-10">
        <Logo />
        <div className="mx-auto flex w-full max-w-sm flex-1 flex-col justify-center gap-8 py-10">
          <div>
            <h1 className="text-4xl leading-tight font-medium">{title}</h1>
            <p className="mt-3 text-muted">{text}</p>
          </div>
          {children}
        </div>
      </main>
      <div aria-hidden className="display relative hidden overflow-hidden lg:block">
        <Mark className="absolute top-1/2 left-[18%] h-[88%] -translate-y-1/2 text-white/8" />
      </div>
    </div>
  );
}
