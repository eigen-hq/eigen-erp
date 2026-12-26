// How a prepared step looks on its card. The app says it per operation:
//   cards({ sendMail: { card: MailCard, yes: { de: "Senden", en: "Send" } } })
// A card gets the step's input and changes it through change(); what a person
// changed goes along with their yes.
import type { IconName } from "@cell/ui/icons";
import type { Component } from "svelte";
import ForgetCard from "./ForgetCard.svelte";
import There from "./There.svelte";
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
/** What stands in the yes's place as long as something comes before it. press gets the yes itself, to go on with it. */
export type First = { label: string; icon?: IconName; href?: string; press?: (yes: () => void) => void; /** Another way, for whoever does not want that now. */ or?: { label: string; icon?: IconName; press: () => void } };
type Input = Record<string, any>;
export type Look = {
  card?: Component<CardProps>;
  yes?: T;
  /** Said once it is done. */
  did?: T;
  /** Carries out the yes, where an operation of the app's own does it. One that may wait for a network (op.Later) answers undefined then. Left out: acceptProposal. */
  by?: (input: Input, p: Proposal) => Promise<unknown>;
  /** What comes before the yes, if anything does: calling, on a phone, or connecting a mailbox. */
  first?: (input: Input, p: Proposal) => First | undefined;
  /** What the page does once it is done, with what the operation answered, such as opening the draft it wrote. */
  then?: (result: any) => void;
  /** Its operation is Lasting: no undo is offered. */
  lasting?: boolean;
  icon?: string;
  /** May also be done later, such as a mail that leaves on Monday at eight. */
  later?: boolean;
  /** A question to the person or something to read: there is nothing in it the agent could change. */
  fixed?: boolean;
  /** Which buttons it has where not all make sense: "yes" alone for what later has passed anyway, "none" for something that stays until it is over. */
  acts?: "yes" | "none";
  /** Whether the card holds enough for a yes. */
  ready?: (input: Input) => boolean;
  /** What depends on the step itself, such as the word on its button. */
  of?: (input: Input) => Partial<Look>;
  /** Where a link from outside to this card leads, such as the request it belongs to. Left out: the card on a page of its own. */
  at?: (p: Proposal) => string | undefined;
};

const known: Record<string, Look> = {
  // What a standing order found. The same in every app.
  report: { yes: { de: "Gelesen", en: "Got it" }, did: { de: "Gelesen.", en: "Read." }, icon: "clock" },
  // Everything about somebody, deleted for good (App.Person).
  forgetPerson: { card: ForgetCard, yes: { de: "Für immer löschen", en: "Delete for good" }, did: { de: "Gelöscht.", en: "Deleted." }, lasting: true },
  // What another app wants a yes for. Its tools say by their names what they do.
  doElsewhere: { card: There, did: { de: "Erledigt.", en: "Done." }, icon: "out", lasting: true, of: (x) => (/_send(?![a-z])/.test(x.tool) ? { yes: { de: "Senden", en: "Send" }, did: { de: "Ist raus.", en: "It is out." }, icon: "mail" } : {}) },
};
export const cards = (all: Record<string, Look>) => void Object.assign(known, all);
export const lookOf = (p: Proposal): Look => {
  const look = known[p.kind] ?? known[p.op ?? ""] ?? {};
  return look.of ? { ...look, ...look.of(p.input ?? {}) } : look;
};
