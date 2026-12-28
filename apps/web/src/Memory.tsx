import type { MemorySample } from "@classfork/shared";

const gib = (bytes: number) => (bytes / 2 ** 30).toFixed(1);
const SLOTS = 150;

export function Memory({ samples }: { samples: MemorySample[] }) {
  const last = samples.at(-1);
  return (
    <section aria-label="Server memory">
      <dl className="grid grid-cols-2 gap-4">
        <Figure label="RAM promised" bytes={last?.givenBytes} />
        <Figure label="RAM really used" bytes={last?.usedBytes} />
      </dl>
      {last ? <Graph samples={samples} last={last} /> : <p className="mt-4 text-sm text-muted">Measuring...</p>}
    </section>
  );
}

function Figure({ label, bytes }: { label: string; bytes: number | undefined }) {
  return (
    <div className="flex flex-col-reverse">
      <dt className="text-sm text-muted">{label}</dt>
      <dd className="font-serif text-5xl font-semibold tracking-tight whitespace-nowrap tabular-nums">
        {bytes === undefined ? "–" : gib(bytes)}<span className="font-sans text-sm font-normal tracking-normal"> GiB</span>
      </dd>
    </div>
  );
}

function Graph({ samples, last }: { samples: MemorySample[]; last: MemorySample }) {
  // Promised memory may go past what the server has.
  const top = Math.max(last.totalBytes, ...samples.map((s) => s.givenBytes), 1) * 1.08;
  const y = (bytes: number) => 100 - (bytes / top) * 100;
  const x = (i: number) => SLOTS - samples.length + i + 1;
  const line = (pick: (s: MemorySample) => number) => samples.map((s, i) => `${x(i)},${y(pick(s))}`).join(" ");
  const used = line((s) => s.usedBytes);

  // Labels sit at their line's end, pushed apart where lines meet.
  const labels = [
    { text: "Server", bytes: last.totalBytes },
    { text: "Promised", bytes: last.givenBytes },
    { text: "Used", bytes: last.usedBytes },
  ].sort((a, b) => b.bytes - a.bytes).map((l) => ({ ...l, at: Math.min(Math.max(y(l.bytes), 7), 93) }));
  const gap = 14;
  for (let i = 1; i < labels.length; i++) labels[i].at = Math.max(labels[i].at, labels[i - 1].at + gap);
  for (let i = labels.length - 1; i >= 0; i--)
    labels[i].at = Math.min(labels[i].at, i === labels.length - 1 ? 93 : labels[i + 1].at - gap);

  return (
    <figure className="mt-4">
      <div className="flex h-32 gap-2">
        <svg viewBox={`0 0 ${SLOTS} 100`} preserveAspectRatio="none" role="img"
          aria-label={`Memory over the last 5 minutes. Now ${gib(last.givenBytes)} GiB promised, ${gib(last.usedBytes)} GiB used, ${gib(last.totalBytes)} GiB in the server.`}
          className="h-full min-w-0 flex-1 border-b border-ink">
          <polygon points={`${x(0)},100 ${used} ${SLOTS},100`} className="fill-ink/12" />
          <g fill="none">
            <line x1="0" x2={SLOTS} y1={y(last.totalBytes)} y2={y(last.totalBytes)} className="stroke-muted" strokeDasharray="4 4" vectorEffect="non-scaling-stroke" />
            <polyline points={line((s) => s.givenBytes)} className="stroke-muted" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
            <polyline points={used} className="stroke-ink" strokeWidth="2.5" vectorEffect="non-scaling-stroke" />
          </g>
        </svg>
        <div aria-hidden className="relative w-24 text-xs text-muted">
          {labels.map((l) => (
            <span key={l.text} style={{ top: `${l.at}%` }}
              className={`absolute left-0 -translate-y-1/2 whitespace-nowrap ${l.text === "Used" ? "font-semibold text-ink" : ""}`}>
              {l.text} {gib(l.bytes)}
            </span>
          ))}
        </div>
      </div>
      <figcaption className="mt-1.5 text-xs text-muted">GiB over the last 5 minutes, from 0</figcaption>
    </figure>
  );
}
