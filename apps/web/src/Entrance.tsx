import type { ReactNode } from "react";
import { Logo } from "./Mark";

// The way in, for students and for the teacher.
export function Entrance({ title, text, children }: { title: string; text: string; children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col bg-sheet">
      <header className="border-b border-line px-5 py-4 sm:px-8"><Logo /></header>
      <main className="mx-auto w-full max-w-md px-5 pt-10 pb-16 sm:pt-[14vh]">
        <h1 className="text-5xl leading-none">{title}</h1>
        <p className="mt-4 mb-9 text-lg text-pretty text-muted">{text}</p>
        {children}
      </main>
    </div>
  );
}
