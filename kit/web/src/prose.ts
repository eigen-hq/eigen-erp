// An agent's prose, read as a small set of marks: paragraphs, headings, "- "
// lists, tables, quotes, **bold**, `code` and [names](#thing/12) that lead to
// the thing. An address on the web is a link only where the agent made it one.
// Parsed to tokens and drawn as nodes, never as HTML. Its patterns do not
// overlap: no backtracking on long text. From the console of eigen-platform.

export type Inline = { t: "text"; v: string } | { t: "bold"; parts: Inline[] } | { t: "code"; v: string } | { t: "link"; v: string; href: string };

export type Block = { t: "p"; parts: Inline[] } | { t: "ul" | "ol"; items: Inline[][]; start?: number } | { t: "quote"; blocks: Block[] } | { t: "table"; head: Inline[][]; rows: Inline[][][] };

/** Whether an address is one the person knows: an app of theirs, or this page. */
export type Leads = (address: string) => boolean;

/** Where the things an answer names are in this app: "company/12" to a path. Set once by the app. */
let where: (ref: string) => string | undefined = () => undefined;
export const things = (f: (ref: string) => string | undefined) => (where = f);
// A prepared step has its own page in every app, and what an operation answers as a table is a file.
export const pathOf = (ref: string) => (/^proposal\/\d+$/.test(ref) ? ref.replace("proposal", "/proposals") : /^table\/\w+\?in=/.test(ref) ? `/api/${ref.replace("?", ".xlsx?")}` : where(ref));

/** The inline marks of one line. */
export function inline(text: string, leads: Leads = () => false): Inline[] {
  const out: Inline[] = [];
  // code, bold, a named thing or page, an address. A bold part the text ends in, cut short or still being written, is bold too; a lone backtick stays text.
  const re = /`([^`]+)`|\[(?<name>[^\[\]]+)\]\((?<to>[^()\s]+)\)|\*\*(?<bold>(?:`[^`]*`|[^`*]|\*(?!\*))+?)\*\*|(?<address>https?:\/\/[^\s<>"'`)\]*]*[^\s<>"'`)\]*.,;:!?])|(?<![\w*])\*\*(?<cut>[^\s*/][^*]*)$/g;
  let at = 0;
  const say = (v: string) => v && out.push({ t: "text", v });
  const link = (a: string) => out.push({ t: "link", v: a.replace(/^https?:\/\//, "").replace(/\/$/, ""), href: a });
  for (const m of text.matchAll(re)) {
    say(text.slice(at, m.index));
    at = m.index + m[0].length;
    if (m.groups?.name !== undefined) {
      const to = m.groups.to!, href = to.startsWith("#") ? pathOf(to.slice(1)) : /^https:\/\//.test(to) ? to : undefined;
      href ? out.push({ t: "link", v: m.groups.name, href }) : say(m.groups.name);
    } else if (m[1] !== undefined) leads(m[1]) ? link(m[1]) : out.push({ t: "code", v: m[1] });
    else if (m.groups?.bold !== undefined) out.push({ t: "bold", parts: inline(m.groups.bold, leads) });
    else if (m.groups?.cut !== undefined) out.push({ t: "bold", parts: inline(m.groups.cut, leads) });
    else leads(m[0]) ? link(m[0]) : say(m[0]);
  }
  say(text.slice(at));
  return out;
}

const bullet = /^\s*[-*•]\s+/;
const numbered = /^\s*\d+[.)]\s+/;
const heading = /^#{1,6}\s+/;
const cells = (line: string) => line.trim().replace(/^\||\|$/g, "").split("|").map((c) => c.trim());

/** A paragraph that is a table or a quote as a whole. */
function whole(lines: string[], leads?: Leads): Block | undefined {
  if (lines.every((l) => /^\s*>/.test(l))) return { t: "quote", blocks: prose(lines.map((l) => l.replace(/^\s*> ?/, "")).join("\n"), leads) };
  if (lines.length < 2 || !lines.every((l) => /^\s*\|/.test(l)) || !/^[\s|:-]+$/.test(lines[1]!)) return undefined;
  const [head, , ...rows] = lines.map((l) => cells(l).map((c) => inline(c, leads)));
  return { t: "table", head: head!, rows };
}

/** The blocks of a text: paragraphs split at blank lines, a run of list lines a list. */
export function prose(text: string, leads?: Leads): Block[] {
  const out: Block[] = [];
  // A code span over several lines is one piece: its lines are no paragraphs or list items.
  const spans: string[] = [];
  // Spans pair up in order, so a closing backtick never opens the next.
  const kept = text.trim().replace(/`[^`]*`/g, (m) => (m.includes("\n") ? `\u0000${spans.push(m) - 1}\u0000` : m));
  const back = (t: string) => t.replace(/\u0000(\d+)\u0000/g, (_, i: string) => spans[Number(i)]!);
  for (const para of kept.split(/\n\s*\n/)) {
    const one = whole(para.split("\n").filter((l) => l.trim()).map(back), leads);
    if (one && para.trim()) {
      out.push(one);
      continue;
    }
    // Lines first, inline marks once an item or paragraph is whole.
    const raw: ({ t: "p"; text: string } | { t: "ul" | "ol"; items: string[]; start?: number })[] = [];
    for (const line of para.split("\n")) {
      const kind = bullet.test(line) ? "ul" : numbered.test(line) ? "ol" : null;
      const prev = raw.at(-1);
      if (kind) {
        const item = line.replace(kind === "ul" ? bullet : numbered, "");
        if (prev?.t === kind) prev.items.push(item);
        // A numbered list keeps its first number: a blank line may split it.
        else raw.push(kind === "ol" ? { t: kind, items: [item], start: parseInt(line) } : { t: kind, items: [item] });
      } else if (prev && prev.t !== "p" && /^\s+\S/.test(line)) {
        // An indented line goes on with the item above.
        prev.items[prev.items.length - 1] += `\n${line}`;
      } else if (line.trim()) {
        // Line breaks and indentation inside a paragraph stay: they may be part of a command.
        if (heading.test(line)) raw.push({ t: "p", text: `**${line.replace(heading, "").replace(/\*\*/g, "")}**` });
        else if (prev?.t === "p") prev.text += `\n${line}`;
        else raw.push({ t: "p", text: line });
      }
    }
    for (const r of raw) out.push(r.t === "p" ? { t: "p", parts: inline(back(r.text), leads) } : { ...r, items: r.items.map((i) => inline(back(i), leads)) });
  }
  return out;
}

/** The text without its marks: for the clipboard. */
export function plain(text: string): string {
  const flat = (parts: Inline[]): string => parts.map((x) => (x.t === "bold" ? flat(x.parts) : x.v)).join("");
  const block = (b: Block): string => {
    if (b.t === "p") return flat(b.parts);
    if (b.t === "quote") return b.blocks.map(block).join("\n\n");
    if (b.t === "table") return [b.head, ...b.rows].map((r) => r.map(flat).join("\t")).join("\n");
    return b.items.map((it, i) => (b.t === "ol" ? `${(b.start ?? 1) + i}. ` : "") + flat(it)).join("\n");
  };
  return prose(text).map(block).join("\n\n");
}
