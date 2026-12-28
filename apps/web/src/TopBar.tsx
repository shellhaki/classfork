import { Link } from "react-router";
import { Logo } from "./Mark";

export function TopBar() {
  return (
    <header className="flex min-h-16 items-center px-4 lg:px-6">
      <Link to="/teach" aria-label="Classfork, all classes"><Logo /></Link>
    </header>
  );
}
