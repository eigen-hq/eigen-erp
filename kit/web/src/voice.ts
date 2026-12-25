// Speaking into the line: the browser records, the cell's own speech model
// writes it down. The recording is not kept. Without a network it goes along
// as a file, and is written down when it arrives (kit/app/later.go): with the
// line, or with the field it was spoken into. So does one the model had no
// room for.
import { asFault, Fault, hear, upload } from "./api.ts";
import { here } from "./me.svelte.ts";
import { tell, wrong } from "./say.svelte.ts";
import { talk } from "./talk.svelte.ts";
import { t } from "./words.ts";

/** Whether a file is a recording, by its name: such a one, or what a phone or a messenger made. The server knows them the same way (kit/app/later.go). */
export const spoken = (name: string) => /^(Aufnahme|Recording)\.\w+$|\.(m4a|mp3|wav|ogg|oga|opus|aac|flac|amr)$/i.test(name);

/** How long one may speak at a time. */
const longest = 60 * 60_000;

export const canSpeak = "mediaDevices" in navigator && "MediaRecorder" in globalThis;
const why = (name: string) =>
  name === "NotAllowedError"
    ? t("Dein Browser lässt mich nicht an das Mikrofon. | | Erlaube es neben der Adresse der Seite.", "Your browser does not let me use the microphone. | | Allow it next to the page's address.")
    : name === "NotFoundError"
      ? t("Ich finde kein Mikrofon. | | Schließ eines an oder schreib es mir.", "I find no microphone. | | Connect one, or write to me.")
      : t("Das Mikrofon ging nicht an. | | Schließ andere Programme, die es nutzen, oder schreib es mir.", "The microphone did not start. | | Close other programs that use it, or write to me.");

/** A recording that waits to be written down, by its file's number. */
export type Tape = { id: number; seconds: number };
export type Listening = { level(): number; /** keep takes the recording where nobody can write it down now; left out, it goes to the line. */ stop(keep?: (x: Tape) => void): Promise<string>; cancel(): void };
/** Whether the keyboard may come up by itself: not on a phone, where it would cover what was just said. */
export const typed = () => matchMedia("(pointer: fine)").matches;

/** The example has nothing that listens: the app gives it a sentence for each kind of thing one may be at, and nothing is recorded. */
function example(said: string): Listening {
  const from = performance.now();
  return {
    level: () => Math.abs(Math.sin((performance.now() - from) / 90) * Math.sin((performance.now() - from) / 410)) * 0.8,
    async stop() {
      await new Promise((r) => setTimeout(r, 600));
      tell(t("Das ist ein vorbereiteter Satz: Im Beispiel höre ich nicht wirklich zu.", "This is a prepared sentence: in the example I am not really listening."));
      return said;
    },
    cancel() {},
  };
}

/** Listens until stop, which answers what was said. about: the kind of thing it belongs to, when that is not what the page shows. */
export async function listen(about = talk.ref.split("/")[0]!): Promise<Listening> {
  const said: Record<string, string> | undefined = here.me?.more.said;
  if (said) return example(said[about] ?? said[""] ?? "");
  const stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true } }).catch((e: unknown) => {
    const [error = "", detail = "", next = ""] = why(e instanceof DOMException ? e.name : "").split(" | ");
    throw new Fault({ error, detail, next, code: "input" });
  });
  const audio = new AudioContext(), see = audio.createAnalyser(), buf = new Uint8Array(512);
  see.fftSize = buf.length;
  audio.createMediaStreamSource(stream).connect(see);
  const level = () => (see.getByteTimeDomainData(buf), Math.min(1, Math.sqrt(buf.reduce((a, x) => a + ((x - 128) / 128) ** 2, 0) / buf.length) * 5));

  // A long talk goes in pieces, each written down while the next is recorded: no speech model takes an hour at once.
  type Missed = { why: Fault; sound: Blob; seconds: number };
  const pieces: Promise<string | Missed>[] = [], began = Date.now();
  let rec!: MediaRecorder, from = 0, quiet = 0, off = false;
  function piece() {
    const r = new MediaRecorder(stream), parts: Blob[] = [], at = Date.now();
    r.ondataavailable = (e) => e.data.size && parts.push(e.data);
    pieces.push(
      new Promise((done) => {
        r.onstop = () => {
          const sound = new Blob(parts, { type: r.mimeType || "audio/webm" }), seconds = Math.round((Date.now() - at) / 1000);
          done(off || !parts.length ? "" : hear(sound).catch((e: unknown) => ({ why: asFault(e), sound, seconds })));
        };
      }),
    );
    r.start(250);
    [rec, from, quiet] = [r, at, 0];
  }
  piece();
  // A phone that goes dark stops listening.
  const awake = navigator.wakeLock?.request("screen").catch(() => undefined);
  const watch = setInterval(() => {
    const now = Date.now();
    quiet = level() < 0.05 ? quiet + 1 : 0;
    if (now - began > longest) {
      end();
      tell(t("Eine Stunde habe ich mitgehört, mehr passt nicht in eine Aufnahme. Tipp auf Fertig, dann steht alles da.", "I have listened for an hour, and one recording holds no more. Press Done and it is all there."));
    } else if (rec.state === "recording" && (now - from > 5 * 60_000 || (now - from > 4 * 60_000 && quiet > 3))) {
      const last = rec; // between two sentences, when there is a pause
      piece();
      last.stop();
    }
  }, 100);
  const end = () => {
    clearInterval(watch);
    if (rec.state !== "inactive") rec.stop();
    stream.getTracks().forEach((x) => x.stop());
    if (audio.state !== "closed") void audio.close();
    void awake?.then((x) => x?.release());
  };
  return {
    level: () => (audio.state === "closed" ? 0 : level()),
    async stop(keep) {
      end();
      const all = await Promise.all(pieces), said = all.filter((x) => typeof x === "string" && x).join(" "), missed = all.filter((x) => typeof x !== "string");
      const first = missed.find((x) => x.why.code !== "away" && x.why.code !== "speech-away") ?? missed[0];
      if (!first) return said;
      const { message, code, detail, raw } = first.why;
      if (code !== "away" && code !== "speech-away" && !said) throw first.why;
      const files = missed.map(({ sound }) => new File([sound], `${t("Aufnahme", "Recording")}.${sound.type.includes("mp4") ? "m4a" : "webm"}`, { type: sound.type }));
      if (keep) {
        for (const [i, x] of files.entries()) keep({ id: (await upload(x)).id, seconds: missed[i]!.seconds });
        return said;
      }
      await talk.take(files);
      if (code === "away") return said;
      const fault = new Fault({ error: message, code, detail, raw, next: t("Tipp es kurz ein. Oder schick die Aufnahme aus der Zeile ab, dann höre ich sie an, sobald es wieder geht.", "Type it in a few words. Or send the recording from the line, and I will listen to it as soon as I can again.") });
      if (!said) throw fault;
      wrong(fault); // what I did understand stays
      return said;
    },
    cancel() {
      off = true;
      end();
    },
  };
}
