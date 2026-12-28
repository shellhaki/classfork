import type { CSSProperties } from "react";

// Every machine has its own colour, worked out from its id, so a student's
// screen and their tile on the dashboard always match. The blocks are only for
// screens with nothing else on them: on the dashboard they were noise.
const COLOURS = [
  ["#ff8f63", "#d93f0b"], ["#8fd3ff", "#1583d8"], ["#b9e769", "#5a9a10"],
  ["#d6b8ff", "#8b4be0"], ["#ffc2d9", "#ec4a8b"], ["#7fe0c3", "#0c9a77"],
];
// On a square of 100 by 100.
const SHAPES = [
  "M0 0H100A100 100 0 0 1 0 100Z",
  "M50 0A50 50 0 0 1 50 100A50 50 0 0 1 50 0Z",
  "M0 100V50A50 50 0 0 1 100 50V100Z",
  "M0 100H100V0Z",
  "M0 0H100L62 50H38Z M0 100H100L62 50H38Z",
  "M0 0H100V33H0Z M0 66H100V100H0Z",
];

function numbers(id: string) {
  let n = 2166136261;
  for (const c of id) n = Math.imul(n ^ c.charCodeAt(0), 16777619);
  return () => {
    n = Math.imul(n ^ (n >>> 15), 2246822519) + 0x9e3779b9;
    return (n ^ (n >>> 13)) >>> 0;
  };
}

export function colours(id: string) {
  const [tint, deep] = COLOURS[numbers(id)() % COLOURS.length];
  return { "--tint": tint, "--deep": deep } as CSSProperties;
}

export function Blocks({ id, className = "", filling, count = 3 }: { id: string; className?: string; filling?: boolean; count?: number }) {
  const next = numbers(id);
  next(); // the colour
  return (
    <svg viewBox={`0 0 ${count * 100} 100`} aria-hidden className={`${filling ? "filling" : "blocks"} ${className}`}>
      {Array.from({ length: count }, (_, i) => {
        const shape = next() % SHAPES.length;
        return <g key={i}><path d={SHAPES[shape]} fill="currentColor" transform={`translate(${i * 100}) rotate(${(next() % 4) * 90} 50 50)`} /></g>;
      })}
    </svg>
  );
}

// A wall of blocks in every colour, for the way in.
export function Wall({ className = "" }: { className?: string }) {
  return (
    <div aria-hidden className={`grid auto-rows-min grid-cols-6 content-start overflow-hidden lg:grid-cols-4 ${className}`}>
      {Array.from({ length: 32 }, (_, i) => {
        const [tint, deep] = i % 7 === 3 ? ["#17120f", "#ffd43a"] : COLOURS[(i * 5 + Math.floor(i / 4)) % 6];
        return <div key={i} style={{ background: tint, color: deep }}><Blocks id={`wall ${i}`} count={1} className="block w-full" /></div>;
      })}
    </div>
  );
}
