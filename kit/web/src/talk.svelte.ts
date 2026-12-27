// The talk with the app's agent: one at a time, open over any page.
import { asFault, call, post, upload, whole, type Fault, type Uploaded } from "./api.ts";
import type { TalkEvent } from "./data.svelte.ts";
import { draft } from "./draft.ts";
import { laters } from "./later.svelte.ts";
import { net } from "./net.svelte.ts";
import { tell } from "./say.svelte.ts";
import { spoken } from "./voice.ts";
import { t } from "./words.ts";

export type Step = { op: string; title: string; ok: boolean; /** Kept although nobody had said it. */ assumed?: string[] };
export type Turn = { id: number; role: "user" | "agent"; text?: string; steps?: Step[]; cards?: number[]; files?: { id?: number; name: string; mime: string }[]; fault?: { error: string; code: string; detail?: string; next?: string; raw?: string }; at: string };
export type Head = { id: number; title: string; ref?: string; at: string; lastAt: string };
type Whole = { talk: Head; turns: Turn[]; running: boolean };

const KEY = "app.talk";
/** ask: what the line then asks for, in place of what should be different. */
export type About = { ref: string; label: string; ask?: string };

class Talk {
  /** The panel is open. */
  open = $state(false);
  /** The page needed the room, so it folded by itself: the line leads back to it. */
  aside = $state(false);
  /** An answer came while it was folded. */
  news = $state(false);
  id = $state(0);
  turns = $state.raw<Turn[]>([]);
  /** The answer on its way. */
  live = $state.raw<{ text: string; steps: Step[]; cards: number[] }>();
  fault = $state.raw<Fault>();
  /** What the page shows, such as company/12: the agent knows what "this" is. */
  ref = $state("");
  /** What the next message is about, when it is not the page: a card someone wants changed. */
  about = $state<About>();
  /** Files that go along. */
  files = $state.raw<(Uploaded | { name: string; wait: true })[]>([]);
  /** Asks the line to take the keyboard. */
  focus = $state(0);
  draft = $state("");

  get busy() {
    return !!this.live;
  }

  /** Makes room for the page. The talk goes on where it was. */
  fold() {
    if (!this.open) return;
    this.open = this.news = false;
    this.aside = this.turns.length > 0;
  }
  /** Somebody is done with it for now. */
  close() {
    this.open = this.aside = false;
  }

  /** ref: the thing it is about, such as invoice/12, where that is not what the page shows. */
  async say(text: string, o: { ref?: string } = {}) {
    const files = this.files.filter((f): f is Uploaded => "id" in f), about = o.ref ?? this.about?.ref ?? this.ref;
    // What they changed on the card before them, and nobody but this page knows.
    const changed = about.startsWith("proposal/") ? draft.get<Record<string, unknown>>(about.replace("proposal", "card")) : undefined;
    const said = { talk: this.id || undefined, text, files: files.map((f) => f.id), ref: about || undefined, changed };
    const wait = "sayLater" in laters();
    if (wait && (net.away || files.some((f) => spoken(f.name)))) return this.later(said);
    this.open = true;
    this.fault = undefined;
    this.turns = [...this.turns, { id: -Date.now(), role: "user", text, files, at: new Date().toISOString() }];
    this.live = { text: "", steps: [], cards: [] };
    this.files = [];
    this.about = undefined;
    try {
      const r = await post<Whole>("say", await whole(said), {}, 15_000);
      this.id = r.talk.id;
      sessionStorage.setItem(KEY, String(this.id));
      // What came before the number was known is in the talk itself.
      const now = await call<Whole>("getTalk", { talk: this.id });
      if (!now.running) this.took(now);
    } catch (e) {
      this.live = undefined;
      this.turns = this.turns.slice(0, -1);
      const fault = asFault(e);
      if (wait && fault.code === "away") return this.later({ ...said, tried: true });
      this.fault = fault;
      this.draft = text; // nothing typed is lost
    }
  }
  /** Without a network it waits on this device; the agent answers once it arrives. */
  private async later(said: { text: string; tried?: boolean }) {
    this.files = [];
    this.about = undefined;
    this.open = this.turns.length > 0;
    try {
      if ((await call("sayLater", said)) !== undefined) this.arrived();
    } catch (e) {
      this.fault = asFault(e);
      this.draft = said.text;
      this.open = true;
    }
  }
  /** What waited is with the agent now. */
  arrived() {
    // Pressed at once, it may not be in a talk yet: the newest one would be another.
    const press = async () => {
      for (let i = 0; ; i++) {
        const { talks, coming } = await call<{ talks: Head[]; coming?: boolean }>("listTalks");
        if (!coming || i === 20) return void (talks[0] && this.show(talks[0].id));
        await new Promise((r) => setTimeout(r, 300));
      }
    };
    tell(t("Ist angekommen. Ich kümmere mich darum.", "It arrived. I am taking care of it."), { button: { label: t("Ansehen", "Show"), press: () => void press() } });
  }

  heard(e: TalkEvent) {
    if (e.talk !== this.id) return;
    const l = this.live ?? { text: "", steps: [], cards: [] };
    if (e.kind === "text") this.live = { ...l, text: l.text + (e.text ?? "") };
    else if (e.kind === "again") this.live = { ...l, text: e.text ?? "" }; // a number in it was not right: the answer comes once more
    else if (e.kind === "step") this.live = { text: l.text && !l.text.endsWith("\n\n") ? l.text + "\n\n" : l.text, steps: [...l.steps, ...(e.steps ?? [])], cards: [...new Set([...l.cards, ...(e.cards ?? [])])] };
    else {
      this.news = !this.open;
      void this.load(this.id);
    }
  }

  private took(w: Whole) {
    this.id = w.talk.id;
    // What was just said stays the same thing on the page when it comes back with its number: a file opened from it finds its way back.
    this.turns = w.turns.map((x, i) => ((this.turns[i]?.id ?? 0) < 0 ? { ...x, id: this.turns[i]!.id } : x));
    this.live = w.running ? (this.live ?? { text: "", steps: [], cards: [] }) : undefined;
  }
  async load(id: number) {
    try {
      const w = await call<Whole>("getTalk", { talk: id });
      if (this.id === id || !this.id) this.took(w);
    } catch (e) {
      if (this.id === id) (this.fault = asFault(e)), (this.live = undefined);
    }
  }
  async show(id: number) {
    this.fresh();
    this.id = id;
    this.open = true;
    sessionStorage.setItem(KEY, String(id));
    await this.load(id);
  }
  /** The talk one was in, after a reload. */
  resume() {
    const id = Number(sessionStorage.getItem(KEY));
    if (id && !this.id) void ((this.id = id), this.load(id).then(() => this.fault && this.fresh()));
  }
  fresh() {
    this.id = 0;
    this.aside = false;
    this.turns = [];
    this.live = undefined;
    this.fault = undefined;
    this.about = undefined;
    sessionStorage.removeItem(KEY);
  }
  stop() {
    void call("stopTalk", { talk: this.id }).then(() => this.load(this.id));
  }
  /** Takes files that were dropped, pasted or picked. */
  async take(list: Iterable<File>) {
    this.focus++;
    await Promise.all(
      [...list].map(async (f) => {
        const wait = { name: f.name, wait: true as const };
        this.files = [...this.files, wait];
        try {
          const up = await upload(f);
          this.files = this.files.map((x) => (x === wait ? up : x));
        } catch (e) {
          this.files = this.files.filter((x) => x !== wait);
          this.fault = asFault(e);
          this.open = true;
        }
      }),
    );
  }
  /** Begins a sentence for the person, about something they pressed. */
  begin(about: About | undefined, draft = "") {
    this.about = about;
    if (draft) this.draft = draft;
    this.focus++;
  }
}
export const talk = new Talk();
