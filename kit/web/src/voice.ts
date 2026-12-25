// Speaking into the line: the browser records, the cell's own speech model
// writes it down. The recording is not kept. Without a network it goes along
// as a file, and is written down when it arrives (kit/app/later.go).
import { asFault, Fault, hear } from "./api.ts";
import { talk } from "./talk.svelte.ts";
import { t } from "./words.ts";

/** Whether a file is such a recording, by its name. */
export const spoken = (name: string) => /^(Aufnahme|Recording)\.\w+$/.test(name);

export const canSpeak = "mediaDevices" in navigator && "MediaRecorder" in globalThis;
const why = (name: string) =>
  name === "NotAllowedError"
    ? t("Dein Browser lässt mich nicht an das Mikrofon. | | Erlaube es neben der Adresse der Seite.", "Your browser does not let me use the microphone. | | Allow it next to the page's address.")
    : name === "NotFoundError"
      ? t("Ich finde kein Mikrofon. | | Schließ eines an oder schreib es mir.", "I find no microphone. | | Connect one, or write to me.")
      : t("Das Mikrofon ging nicht an. | | Schließ andere Programme, die es nutzen, oder schreib es mir.", "The microphone did not start. | | Close other programs that use it, or write to me.");

export type Listening = { level(): number; stop(): Promise<string>; cancel(): void };

/** Listens until stop, which answers what was said. */
export async function listen(): Promise<Listening> {
  const stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true } }).catch((e: unknown) => {
    const [error = "", detail = "", next = ""] = why(e instanceof DOMException ? e.name : "").split(" | ");
    throw new Fault({ error, detail, next, code: "input" });
  });
  const audio = new AudioContext(), see = audio.createAnalyser(), rec = new MediaRecorder(stream), parts: Blob[] = [];
  see.fftSize = 512;
  audio.createMediaStreamSource(stream).connect(see);
  const buf = new Uint8Array(see.fftSize);
  rec.ondataavailable = (e) => e.data.size && parts.push(e.data);
  const over = new Promise<void>((r) => (rec.onstop = () => r()));
  rec.start(250);
  const end = () => {
    if (rec.state !== "inactive") rec.stop();
    stream.getTracks().forEach((x) => x.stop());
    void audio.close();
  };
  const limit = setTimeout(end, 5 * 60_000);
  return {
    level() {
      see.getByteTimeDomainData(buf);
      return Math.min(1, Math.sqrt(buf.reduce((a, x) => a + ((x - 128) / 128) ** 2, 0) / buf.length) * 5);
    },
    async stop() {
      clearTimeout(limit);
      end();
      await over;
      const sound = new Blob(parts, { type: rec.mimeType || "audio/webm" });
      return hear(sound).catch(async (e: unknown) => {
        if (asFault(e).code !== "away") throw e;
        await talk.take([new File([sound], `${t("Aufnahme", "Recording")}.${sound.type.includes("mp4") ? "m4a" : "webm"}`, { type: sound.type })]);
        return "";
      });
    },
    cancel() {
      clearTimeout(limit);
      end();
    },
  };
}
