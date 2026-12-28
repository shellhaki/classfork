import type { MemorySample } from "@classfork/shared";

const GIB = 2 ** 30;
const gib = (bytes: number) => (bytes / GIB).toFixed(1);
const SLOTS = 150;

export function Memory({ samples }: { samples: MemorySample[] }) {
  const last = samples.at(-1);
  return (
    <section aria-label="Server memory" className="display grid items-center gap-x-10 gap-y-4 rounded-2xl p-5 md:grid-cols-[auto_1fr]">
      <dl className="flex gap-8">
        <Figure label="RAM promised" bytes={last?.givenBytes} />
        <Figure label="RAM really used" bytes={last?.usedBytes} />
      </dl>
      {last ? <Graph samples={samples} last={last} /> : <p className="text-sm text-muted">Waiting for the first measurement...</p>}
    </section>
  );
}

function Figure({ label, bytes }: { label: string; bytes: number | undefined }) {
  return (
    <div className="flex flex-col-reverse">
      <dt className="text-sm text-muted">{label}</dt>
      <dd className="font-mono text-4xl font-medium tracking-tighter text-chalk whitespace-nowrap tabular-nums xl:text-5xl">
        {bytes === undefined ? "–" : gib(bytes)}<span className="text-lg font-normal"> GiB</span>
      </dd>
    </div>
  );
}

function Graph({ samples, last }: { samples: MemorySample[]; last: MemorySample }) {
  // Promised memory may go past what the server has.
  const top = Math.max(last.totalBytes, ...samples.map((s) => s.givenBytes), 1) * 1.08;
  const y = (bytes: number) => 100 - (bytes / top) * 100;
  const line = (pick: (s: MemorySample) => number) =>
    samples.map((s, i) => `${SLOTS - samples.length + i + 1},${y(pick(s))}`).join(" ");

  // Labels sit at their line's end, pushed apart where lines meet.
  const labels = [
    { text: "Server has", bytes: last.totalBytes },
    { text: "Promised", bytes: last.givenBytes },
    { text: "Used", bytes: last.usedBytes },
  ].sort((a, b) => b.bytes - a.bytes).map((l) => ({ ...l, at: Math.min(Math.max(y(l.bytes), 8), 92) }));
  const gap = 19;
  for (let i = 1; i < labels.length; i++) labels[i].at = Math.max(labels[i].at, labels[i - 1].at + gap);
  for (let i = labels.length - 1; i >= 0; i--)
    labels[i].at = Math.min(labels[i].at, i === labels.length - 1 ? 92 : labels[i + 1].at - gap);

  return (
    <figure className="min-w-0">
      <div className="flex h-24 gap-2">
        <svg viewBox={`0 0 ${SLOTS} 100`} preserveAspectRatio="none" role="img"
          aria-label={`Memory over the last 5 minutes. Now ${gib(last.givenBytes)} GiB promised, ${gib(last.usedBytes)} GiB used, ${gib(last.totalBytes)} GiB in the server.`}
          className="h-full min-w-0 flex-1 border-b border-line">
          <g fill="none" vectorEffect="non-scaling-stroke">
            <line x1="0" x2={SLOTS} y1={y(last.totalBytes)} y2={y(last.totalBytes)} className="stroke-muted" strokeDasharray="5 4" vectorEffect="non-scaling-stroke" />
            <polyline points={line((s) => s.givenBytes)} className="stroke-ink" strokeWidth="2" vectorEffect="non-scaling-stroke" />
            <polyline points={line((s) => s.usedBytes)} className="stroke-chalk" strokeWidth="3" vectorEffect="non-scaling-stroke" />
          </g>
        </svg>
        <div aria-hidden className="relative w-32 text-xs">
          {labels.map((l) => (
            <span key={l.text} style={{ top: `${l.at}%` }}
              className={`absolute left-0 -translate-y-1/2 whitespace-nowrap ${l.text === "Used" ? "font-medium text-chalk" : ""}`}>
              {l.text} <span className="font-mono">{gib(l.bytes)}</span>
            </span>
          ))}
        </div>
      </div>
      <figcaption className="mt-1 text-xs text-muted">GiB, last 5 minutes, starting at 0</figcaption>
    </figure>
  );
}
