import type { ReactNode } from "react";
import { Link } from "react-router";
import { Logo } from "./Mark";

export function TopBar({ children }: { children?: ReactNode }) {
  return (
    <header className="flex min-h-16 flex-wrap items-center justify-between gap-x-6 gap-y-2 border-b border-line bg-sheet px-4 py-2 lg:px-6">
      <Link to="/teach" aria-label="Classfork, all classes"><Logo /></Link>
      {children && <div className="flex flex-wrap items-center gap-2">{children}</div>}
    </header>
  );
}
