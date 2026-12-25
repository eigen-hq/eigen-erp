// How a prepared step looks on its card. The app says it per operation:
//   cards({ sendMail: { card: MailCard, yes: { de: "Senden", en: "Send" } } })
// A card gets the step's input and changes it through change(); what a person
// changed goes along with their yes.
import type { Component } from "svelte";
import type { T } from "./words.ts";

export type Proposal = {
  id: number;
  op?: string;
  input: Record<string, any>;
  kind: string;
  title: string;
  why?: string;
  without?: string;
  ref?: string;
  for?: string;
  talk?: number;
  rank: number;
  /** timed has its yes and is done at until; failed says why in result. */
  state: "open" | "later" | "timed" | "done" | "no" | "gone" | "failed";
  until?: string;
  answer?: string;
  result?: string;
  at: string;
  decidedBy?: string;
  decidedAt?: string;
};
export type CardProps = { p: Proposal; input: Record<string, any>; change: (patch: Record<string, any>) => void; done: boolean };
export type Look = { card?: Component<CardProps>; yes?: T; /** Said once it is done. */ did?: T; icon?: string; /** May also be done later, such as a mail that leaves on Monday at eight. */ later?: boolean };

const known: Record<string, Look> = {};
export const cards = (all: Record<string, Look>) => void Object.assign(known, all);
export const lookOf = (p: Proposal): Look => known[p.kind] ?? known[p.op ?? ""] ?? {};
