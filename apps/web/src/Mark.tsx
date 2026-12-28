// The Classfork mark: three identical desks round one machine, a C.
// Drawn by hand in .hstack/ui/logo, so change it there first.
const DESKS = [
  "M29.6 14 236.4 14 180.4 70 85.6 70Z",
  "M19 24.6 75 80.6 75 175.4 19 231.4Z",
  "M29.6 242 236.4 242 180.4 186 85.6 186Z",
];

export function Mark({ className, filling }: { className?: string; filling?: boolean }) {
  return (
    <svg viewBox="0 0 256 256" aria-hidden className={`${className} ${filling ? "filling" : ""}`}>
      {DESKS.map((d) => <path key={d} d={d} fill="currentColor" />)}
      <rect className="fill-orange" x="102" y="97" width="62" height="62" />
    </svg>
  );
}

export function Logo({ mono }: { mono?: boolean }) {
  return <img src={mono ? "/classfork-ink.svg" : "/classfork.svg"} alt="Classfork" width="125" height="28" className="h-7 w-auto" />;
}
