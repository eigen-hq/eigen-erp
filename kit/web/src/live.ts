// One live connection for all tabs of this app. Without HTTP/2 in front a
// browser keeps six connections to a server, so the seventh tab would hang.
// One tab leads: it holds a lock and the connection and passes on what it
// hears. When it closes, the next in line leads. A phone stops a tab without
// taking its lock away, so a tab someone looks at asks now and then whether
// the leading one still answers, and takes over when not. Where the browser
// has no locks (an address without https) each tab has a connection of its own.
export type Hear = {
  news(name: string, data: unknown): void;
  /** Something may have been missed: read again. */
  back(): void;
};
type Word = "back" | "ask" | "here" | { me: string } | { name: string; data: unknown };

const NAME = "live";

/** The number of the news the connection began at, and the oldest an answer stood at. */
let began = 0, oldest = Infinity;
/** An answer holds everything up to this piece of news. What came between it and the connection nobody here heard. */
export function upTo(said: number) {
  if (!said) return;
  oldest = Math.min(oldest, said);
  if (said < began) hearing?.back();
}

/** fresh: the page has just loaded, and most likely shows nothing older than the connection. */
function join(hear: Hear, fresh: boolean) {
  let wire = "locks" in navigator && "BroadcastChannel" in self ? new BroadcastChannel(NAME) : undefined;
  let source: EventSource | undefined, who = "", leads = false, slow = 0;
  let next: ReturnType<typeof setTimeout> | undefined, doubt: ReturnType<typeof setTimeout> | undefined;
  const gone = new AbortController();
  const tell = (w: Word) => wire?.postMessage(w);

  function connect(first: boolean) {
    const s = (source = new EventSource("/api/live"));
    s.addEventListener("hello", (e) => {
      const hello = JSON.parse(e.data) as { who?: string; said?: number };
      who = hello.who ?? "";
      began = hello.said ?? 0;
      slow = 0;
      // After a gap whatever changed meanwhile was not heard, here and in the other tabs. So it is where
      // something changed after the page asked for what it shows and before it was connected.
      if (!first || oldest < began) hear.back();
      first = false;
      oldest = Infinity;
      tell("back");
    });
    for (const name of ["changed", "talk"])
      s.addEventListener(name, (e: MessageEvent<string>) => {
        const data: unknown = JSON.parse(e.data);
        hear.news(name, data);
        tell({ name, data });
      });
    s.addEventListener("error", () => {
      first = false; // a page that opened without a network has missed something too
      // A cut the browser mends by itself. A refusal it takes for final: the app starting anew, a session that ended.
      if (s === source && s.readyState === EventSource.CLOSED) next = setTimeout(() => connect(false), Math.min(60_000, 2000 * 2 ** slow++));
    });
  }
  const cut = () => (clearTimeout(next), source?.close(), (source = undefined), (who = ""));
  const renew = () => (cut(), connect(false));

  /** Leads until this tab goes. */
  const lead = (first: boolean) =>
    new Promise<void>((done) => {
      if (gone.signal.aborted) return done();
      clearTimeout(doubt);
      doubt = undefined;
      leads = true;
      connect(first);
      gone.signal.addEventListener("abort", () => (cut(), done()), { once: true });
    });
  /** Another tab took over, because this one slept. */
  const down = () => leads && ((leads = false), cut(), hear.back());

  async function stand() {
    for (let how: LockOptions = { ifAvailable: true }, first = fresh; !gone.signal.aborted; first = false) {
      let mine = false;
      try {
        await navigator.locks.request(NAME, how, (l) => (l ? ((mine = true), lead(first)) : undefined));
      } catch {
        if (gone.signal.aborted) return;
        if (!mine) return alone(first); // locks are not allowed here
        down();
      }
      how = { signal: gone.signal };
      ask();
    }
  }
  function alone(first: boolean) {
    wire?.close();
    wire = undefined;
    void lead(first);
  }
  function ask() {
    if (!wire || leads || doubt || document.hidden || gone.signal.aborted) return;
    tell("ask");
    doubt = setTimeout(() => {
      doubt = undefined;
      navigator.locks.request(NAME, { steal: true }, () => lead(false)).catch(() => gone.signal.aborted || down());
    }, 4000);
  }

  if (wire) {
    wire.onmessage = ({ data: w }: MessageEvent<Word>) => {
      if (w === "ask") return void (leads && tell("here"));
      if (typeof w === "object" && "me" in w) return void (leads && iam(w.me));
      if (leads) return;
      clearTimeout(doubt); // whoever says this leads
      doubt = undefined;
      if (w === "back") hear.back();
      else if (typeof w === "object") hear.news(w.name, w.data);
    };
    void stand();
  } else alone(fresh);
  const clock = setInterval(ask, 30_000);
  document.addEventListener("visibilitychange", ask, { signal: gone.signal });

  /** Who the sign-in just said is here. All tabs share it, so a connection of someone who was here before is made anew. */
  function iam(sub: string) {
    if (!leads) tell({ me: sub });
    else if (who && who !== sub) renew();
  }
  /** The server is there again: no waiting for the next try. */
  const reach = () => leads && source?.readyState !== EventSource.OPEN && renew();
  return { iam, reach, leave: () => (gone.abort(), clearInterval(clock), clearTimeout(doubt), wire?.close()) };
}

let hearing: Hear | undefined, tab: ReturnType<typeof join> | undefined;
/** Listens from now on. */
export function open(hear: Hear) {
  hearing = hear;
  tab ??= join(hear, true);
}
export const iam = (sub: string) => tab?.iam(sub);
export const reach = () => tab?.reach();

// A page put aside, for the way back or by the phone, holds nothing the others wait for.
const leave = () => (tab?.leave(), (tab = undefined));
const again = () => {
  if (!hearing || tab) return;
  tab = join(hearing, false);
  hearing.back();
};
addEventListener("pagehide", leave);
addEventListener("pageshow", (e) => e.persisted && again());
document.addEventListener("freeze", leave);
document.addEventListener("resume", again);
