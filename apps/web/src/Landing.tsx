import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { Logo } from "./Mark";
import type { Stage } from "./stage";

const CODE = "https://github.com/shellhaki/classfork";
const calm = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

export function Landing() {
  return (
    <div className="overflow-x-clip">
      <Hero />
      <main>
        <section id="lesson" aria-labelledby="fork-title" className="bg-ink text-white">
          <div className="mx-auto max-w-7xl px-5 py-20 sm:px-8 lg:py-28">
            <div className="grid items-end gap-x-16 gap-y-5 lg:grid-cols-[1.3fr_1fr]">
              <h2 id="fork-title" className={BIG}>27 students, one click, 3.4 seconds</h2>
              <p className="max-w-lg text-lg text-pretty text-[#cfc6be]">
                This is a recording of the live server at normal speed. Each tile gets its colour when that student's machine is running and ready to type in.
              </p>
            </div>
            <Film name="fork" size={[1920, 1080]} label="Recording of the teacher's dashboard. The teacher presses Fork class and 27 grey tiles turn to colour, five at a time." className="mt-12 rounded-2xl lg:rounded-3xl" />
          </div>
        </section>

        <section aria-labelledby="stuck-title" className="bg-[#8fd3ff]">
          <div className="mx-auto max-w-7xl px-5 py-20 sm:px-8 lg:py-28">
            <h2 id="stuck-title" className={`${BIG} max-w-4xl`}>Help one student without taking their keyboard</h2>
            <p className="mt-5 max-w-2xl text-lg text-pretty">
              Ada presses "I'm stuck". The teacher opens a copy of Ada's machine, with everything still running in it, and looks for the bug there. Ada keeps typing.
            </p>
            <div className="mt-12 grid gap-5 md:grid-cols-2">
              <figure>
                <Film name="stuck-student" size={[1140, 584]} label="Recording of Ada's screen. Ada gets an error, presses I'm stuck, and goes on typing commands." className="rounded-2xl" />
                <figcaption className="mt-3 font-semibold">Ada's screen</figcaption>
              </figure>
              <figure>
                <Film name="stuck-teacher" size={[1140, 584]} label="Recording of the teacher's screen at the same time. Ada's tile turns black, the teacher opens a copy and finds the bug in shop.py." className="rounded-2xl" />
                <figcaption className="mt-3 font-semibold">The teacher's screen, at the same time</figcaption>
              </figure>
            </div>
          </div>
        </section>

        <section aria-labelledby="reset-title" className="bg-[#ffc2d9]">
          <div className="mx-auto grid max-w-7xl items-center gap-x-16 gap-y-10 px-5 py-20 sm:px-8 lg:grid-cols-[1fr_1.6fr] lg:py-28">
            <div>
              <h2 id="reset-title" className={BIG}>Let them break it</h2>
              <p className="mt-5 max-w-md text-lg text-pretty">
                Students are root on their own machine. If one deletes everything, "Reset my machine" brings back the start of the lesson, with the shop still running.
              </p>
            </div>
            <Film name="reset" size={[1600, 480]} label="Recording. A student deletes their files and Python, presses Reset my machine, and gets the files and the running shop back." className="rounded-2xl" />
          </div>
        </section>

        <Memory />
        <Questions />
      </main>

      <footer className="bg-orange">
        <div className="mx-auto max-w-7xl px-5 pt-20 pb-8 sm:px-8 lg:pt-28">
          <h2 className={`${BIG} max-w-3xl`}>Got a class code?</h2>
          <div className="mt-8 flex flex-wrap items-end gap-x-8 gap-y-5">
            <CodeForm id="code-below" />
            <Link to="/teach" className={`${LINK} sm:min-h-19`}>Or create a class</Link>
          </div>
          <div className="mt-24 flex flex-wrap items-center justify-between gap-x-8 gap-y-4 border-t-2 border-ink pt-6 text-sm font-semibold">
            <Logo mono />
            <nav aria-label="More" className="flex flex-wrap gap-x-7">
              <a className={SMALL} href={CODE}>Source code</a>
              <a className={SMALL} href={`${CODE}/tree/main/sdk/go`}>Go SDK for virtax</a>
              <a className={SMALL} href={`${CODE}/blob/main/docs/results.md`}>All measurements</a>
              <a className={SMALL} href="https://github.com/boxd-sh/virtax">virtax</a>
            </nav>
          </div>
        </div>
      </footer>
    </div>
  );
}

const BIG = "text-[2.75rem] leading-[1.02] font-bold tracking-[-.045em] text-balance sm:text-6xl lg:text-7xl";
const LINK = "inline-flex min-h-11 items-center text-lg font-bold underline decoration-2 underline-offset-4 hover:decoration-4";
const SMALL = "inline-flex min-h-11 items-center hover:underline";

function Hero() {
  const canvas = useRef<HTMLCanvasElement>(null);
  const stage = useRef<Stage>(null);
  const [forked, setForked] = useState(false);
  const [works, setWorks] = useState<boolean | null>(null);

  useEffect(() => {
    let gone = false;
    let first: ReturnType<typeof setTimeout> | undefined;
    // The 3D code is loaded after the page itself, which works without it.
    void import("./stage").then(({ makeStage }) => {
      if (gone || !canvas.current) return;
      stage.current = makeStage(canvas.current, { still: calm(), onState: setForked });
      setWorks(true);
      first = setTimeout(() => stage.current?.fork(), 1400);
    }).catch(() => { if (!gone) setWorks(false); });
    return () => { gone = true; clearTimeout(first); stage.current?.stop(); stage.current = null; };
  }, []);

  return (
    <header className="relative flex min-h-dvh flex-col bg-sand lg:h-dvh lg:max-h-[62rem] lg:min-h-[42rem]">
      <div className="z-10 flex min-h-20 items-center justify-between gap-6 px-5 sm:px-8">
        <Logo />
        <nav aria-label="Main" className="flex items-center gap-x-7 text-sm font-bold">
          <a className={`${SMALL} max-md:hidden`} href="#lesson">A lesson</a>
          <a className={`${SMALL} max-md:hidden`} href="#questions">Questions</a>
          <a className={`${SMALL} max-sm:hidden`} href={CODE}>GitHub</a>
          <Link to="/teach" className="inline-flex min-h-11 items-center rounded-xl bg-ink px-5 text-white hover:bg-[#3a312b]">Create a class</Link>
        </nav>
      </div>

      <div className="z-10 px-5 pt-6 sm:px-8 lg:pointer-events-none lg:flex lg:max-w-[37rem] lg:flex-1 lg:flex-col lg:justify-center lg:pt-0 lg:pb-16 lg:*:pointer-events-auto">
        <h1 className="text-[3.25rem] leading-[.95] sm:text-7xl xl:text-[5.5rem]">Fork a live computer to your class</h1>
        <p className="mt-6 max-w-md text-lg text-pretty text-[#4c443e]">
          Set up one Linux machine. Every student gets a copy in their browser, with your programs still running. Nothing to install.
        </p>
        <div className="mt-8"><CodeForm id="code" /></div>
        <p className="mt-5 text-[#4c443e]">Teaching? <Link to="/teach" className="inline-flex min-h-11 items-center font-bold text-ink underline decoration-2 underline-offset-4 hover:decoration-4">Create a class</Link>, no account needed.</p>
      </div>

      <div className="relative min-h-[27rem] flex-1 lg:absolute lg:inset-y-0 lg:right-0 lg:left-[42%] xl:left-[34%]">
        {works === false
          ? <img src="/film/fork.jpg" alt="The teacher's dashboard with 27 live student machines" className="mx-auto w-full max-w-3xl rounded-2xl p-5 lg:absolute lg:top-1/4 lg:right-8 lg:w-[90%]" />
          : <canvas ref={canvas} role="img" className={`absolute inset-0 size-full touch-pan-y transition-opacity duration-500 ${works ? "" : "opacity-0"}`}
              aria-label="A yellow computer that shows the number 43, and 28 smaller copies of it in other colours that all show 43 too." />}
        {works && (
          <div className="absolute inset-x-5 bottom-5 flex flex-wrap items-center justify-center gap-x-5 gap-y-2 sm:bottom-7 lg:justify-end lg:px-3">
            <p aria-live="polite" className="text-sm font-medium text-[#4c443e]">
              {forked ? "28 copies, all at the same count. Click one: only that one goes on." : "One machine. Its count lives only in memory."}
            </p>
            <button type="button" onClick={() => (forked ? stage.current?.gather() : stage.current?.fork())}
              className="min-h-12 min-w-36 rounded-xl bg-orange px-6 font-bold hover:bg-[#ff7d4d]">
              {forked ? "Start over" : "Fork class"}
            </button>
          </div>
        )}
      </div>
    </header>
  );
}

function CodeForm({ id }: { id: string }) {
  const [code, setCode] = useState("");
  const go = useNavigate();
  return (
    <form className="w-full max-w-md" onSubmit={(event) => { event.preventDefault(); void go(`/join?code=${encodeURIComponent(code.trim())}`); }}>
      <label htmlFor={id} className="text-sm font-bold">Class code from your teacher</label>
      <div className="mt-2 flex rounded-2xl bg-white p-1.5 outline-offset-2 focus-within:outline-3 focus-within:outline-ink">
        <input id={id} value={code} onChange={(e) => setCode(e.target.value.toUpperCase())} required maxLength={12}
          autoComplete="off" autoCapitalize="characters" autoCorrect="off" spellCheck={false}
          className="h-13 min-w-0 flex-1 bg-transparent px-4 text-2xl font-bold tracking-[.12em] outline-none" />
        <button type="submit" className="h-13 rounded-xl bg-ink px-7 text-lg font-bold text-white hover:bg-[#3a312b]">Join</button>
      </div>
    </form>
  );
}

// Plays while it is on screen. The last frame is the picture for everyone else.
function Film({ name, size: [width, height], label, className }: { name: string; size: [number, number]; label: string; className: string }) {
  const video = useRef<HTMLVideoElement>(null);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    if (calm()) return;
    const watch = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) void video.current?.play().catch(() => {});
      else video.current?.pause();
    }, { threshold: 0.35 });
    watch.observe(video.current!);
    return () => watch.disconnect();
  }, []);
  return (
    <div className="relative">
      <video ref={video} src={`/film/${name}.mp4`} poster={`/film/${name}.jpg`} width={width} height={height} aria-label={label}
        muted loop playsInline preload="none" onPlay={() => setPlaying(true)} onPause={() => setPlaying(false)} className={`block h-auto w-full ${className}`} />
      <button type="button" onClick={() => void (playing ? video.current?.pause() : video.current?.play())}
        className="absolute right-3 bottom-3 min-h-11 rounded-xl bg-sun px-4 text-sm font-bold text-ink hover:bg-[#ffe07a]">
        {playing ? "Pause" : "Play"}
      </button>
    </div>
  );
}

// Both bars use the same scale: 28 GiB is the full width.
function Memory() {
  return (
    <section aria-labelledby="memory-title" className="bg-sun">
      <div className="mx-auto max-w-7xl px-5 py-20 sm:px-8 lg:py-28">
        <h2 id="memory-title" className={`${BIG} max-w-5xl`}>28 GiB of machines on a 16 GB server</h2>
        <p className="mt-5 max-w-2xl text-lg text-pretty">
          Copies share all the memory that nobody has changed. So a class needs far less than its machines add up to.
        </p>
        <dl className="mt-14 flex flex-col gap-8">
          <Bar label="Promised to 28 student machines" value="28 GiB" share={100} className="bg-ink" />
          <Bar label="Added to the server while all 28 work with files and Python" value="2.1 GiB" share={7.5} className="bg-orange" />
          <Bar label="Added to the server while they wait" value="0.46 GiB" share={1.64} className="bg-orange" />
        </dl>
        <p className="mt-10 max-w-2xl text-sm">
          Measured on 28 December 2026 on a boxd machine with 4 vCPU and 16 GB. The work was 50 MiB of data per machine, file edits and a small program. A real lesson can use more.{" "}
          <a className="font-bold underline underline-offset-2" href={`${CODE}/blob/main/docs/results.md`}>How we measured</a>
        </p>
      </div>
    </section>
  );
}

function Bar({ label, value, share, className }: { label: string; value: string; share: number; className: string }) {
  return (
    <div>
      <dt className="font-semibold">{label}</dt>
      <dd className="mt-2 flex items-center gap-4">
        <span aria-hidden style={{ width: `${share}%` }} className={`h-14 shrink rounded-lg lg:h-20 ${className}`} />
        <span className="shrink-0 text-3xl font-bold tracking-tight lg:text-5xl">{value}</span>
      </dd>
    </div>
  );
}

const QUESTIONS: [string, ReactNode][] = [
  ["What does a student need?", "A browser, the class code and the class password. No account and no installation. It works on a phone too, with keys for Ctrl, Tab and the arrows above the keyboard."],
  ["How is this different from a container or a virtual machine image?", "An image holds files, so every copy starts from zero. A fork also holds the memory. If your web server, database or editor is running when you press Fork class, it is running in every copy, at the same point."],
  ["Can students get into each other's machines?", "No. Every machine has its own network. Machines reach the internet, but not each other, not our server, not private networks and not mail ports."],
  ["What if a tab closes or the Wi-Fi drops?", "The machine keeps running. Open the page again and the terminal continues where it was."],
  ["What is virtax?", <>The open source platform underneath. It can freeze a running machine and start copies from that instant. It had no SDK for Go, so we wrote <a className="font-bold underline underline-offset-2" href={`${CODE}/tree/main/sdk/go`}>one</a>, and Classfork runs on it.</>],
  ["What is missing?", "Every class starts from the same lesson: a small web shop with a bug in it. One server holds about 27 students, shared by all its classes. We have tested up to 28 machines at once, and not yet with a real class."],
  ["How long does a class last?", "Until the teacher ends it, or for one day. A class that nobody has open for an hour ends by itself, to make room for others. Nothing is kept after that, so copy out what you need."],
  ["Can I run my own?", <>Yes. One command makes a server on boxd and sets everything up. It took 3 minutes for this one.<Command text="./infra/setup.sh my-classfork --new" />The <a className="font-bold underline underline-offset-2" href={`${CODE}#run-it-on-a-real-server`}>README</a> has the rest, and a way to try it with no server at all.</>],
];

function Questions() {
  return (
    <section id="questions" aria-labelledby="questions-title" className="bg-white">
      <div className="mx-auto grid max-w-7xl gap-x-16 gap-y-10 px-5 py-20 sm:px-8 lg:grid-cols-[1fr_1.6fr] lg:py-28">
        <h2 id="questions-title" className={BIG}>Questions</h2>
        <div className="flex flex-col gap-2">
          {QUESTIONS.map(([question, answer]) => (
            <details key={question} name="questions" className="group rounded-2xl bg-sand open:bg-[#b9e769]">
              <summary className="flex min-h-16 cursor-pointer list-none items-center justify-between gap-6 rounded-2xl px-5 py-3 text-lg leading-snug font-bold tracking-tight hover:bg-line group-open:hover:bg-transparent [&::-webkit-details-marker]:hidden">
                {question}
                <span aria-hidden className="relative size-4 shrink-0 before:absolute before:inset-x-0 before:top-[7px] before:h-0.5 before:bg-ink after:absolute after:inset-y-0 after:left-[7px] after:w-0.5 after:bg-ink group-open:after:hidden" />
              </summary>
              <div className="max-w-2xl px-5 pb-6 text-pretty">{answer}</div>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}

function Command({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <span className="my-3 flex items-center gap-3 rounded-xl bg-ink py-1.5 pr-1.5 pl-4 text-white">
      <code className="min-w-0 flex-1 overflow-x-auto font-mono text-sm whitespace-nowrap">{text}</code>
      <button type="button" className="min-h-11 rounded-lg bg-white/15 px-4 text-sm font-bold hover:bg-white/25"
        onClick={() => void navigator.clipboard.writeText(text).then(() => setCopied(true), () => {})}>{copied ? "Copied" : "Copy"}</button>
    </span>
  );
}
