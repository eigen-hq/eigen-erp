// What everybody has a right to: a copy of what there is about them, and that it goes (App.Person).
import { call, fileURL, type Uploaded } from "./api.ts";

export type Portion = { what: string; count?: number; until?: string; why?: string };
export type Look = { name?: string; goes: Portion[]; stays: Portion[]; loose: { id: string; title: string; made?: string }[]; first: string[]; mail?: string; letter?: { subject: string; text: string } };
/** What a person decides about it: which loose papers are still needed, and whether an answer goes out. */
export type Choice = { keep?: string[]; tell?: boolean };

/** Puts everything about somebody into one file and downloads it; without ref: about whoever asks. */
export async function copyOf(ref?: string) {
  const c = await (ref ? call<{ file: Uploaded; until: string }>("exportPerson", { ref }) : call<{ file: Uploaded; until: string }>("exportMe"));
  const a = document.createElement("a");
  a.href = fileURL(c.file.id);
  a.download = c.file.name;
  a.click();
  return c;
}
