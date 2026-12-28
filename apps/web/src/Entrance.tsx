import type { ReactNode } from "react";
import { Wall } from "./Blocks";
import { Logo } from "./Mark";

// The way in, for students and for the teacher.
export function Entrance({ title, text, children }: { title: string; text: string; children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col lg:grid lg:grid-cols-2">
      <Wall className="h-[33vw] max-h-52 shrink-0 lg:order-2 lg:h-dvh lg:max-h-none" />
      <div className="flex flex-col px-5 py-6 sm:px-10 lg:min-h-dvh lg:px-16 lg:py-10">
        <Logo />
        <main className="w-full max-w-md py-10 lg:m-auto">
          <h1 className="text-5xl leading-none sm:text-6xl">{title}</h1>
          <p className="mt-4 mb-8 text-lg text-pretty text-muted">{text}</p>
          {children}
        </main>
      </div>
    </div>
  );
}
