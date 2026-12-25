# @cell/app

The page's half of the kit, in Svelte 5, on top of `@cell/ui` (look, icons,
mascot). An app brings its pages; the frame, the one line, the talk with the
agent, cards that wait for a yes, faults, undo and live updates are here.

The app's `package.json` lies in the root of its repo, so the copy in `kit/web`
finds `svelte` and `@cell/ui` there:

```json
"dependencies": { "@cell/app": "file:kit/web", "@cell/ui": "…", "svelte": "…" }
```

```svelte
<!-- App.svelte -->
<Start>
  {#snippet children(me)}
    <Frame title="Notes" {areas} {me} ideas={["…"]} {find}>
      {#if at.path === "/"}<Home />{/if}
    </Frame>
  {/snippet}
</Start>
```

```ts
import "@cell/app";            // before the theme
import "@cell/ui/theme";
import "@cell/ui/base.css";
import "@cell/app/app.css";

export const api = ops<paths>();   // types: <app> openapi | openapi-typescript
const notes = data(() => api.listNotes({ q }), ["note"]);  // reads again when a note changes
things((ref) => ref.startsWith("note/") ? "/notes/" + ref.slice(5) : undefined);
cards({ sendNote: { card: NoteCard, yes: { de: "Senden", en: "Send" }, later: true } });
```

| Part | What it is |
|---|---|
| `Start`, `Frame` | waits for who is here; sidebar, light, tabs, the one line |
| `Line`, `Talk` | ask, tell, find, speak, drop a file; the talk above it (`talk.begin`, `talk.ref`) |
| `Proposal` | a prepared step with its yes, change and not now |
| `Fault`, `Empty`, `Toasts` (`tell`, `wrong`) | what did not work, what is empty, news with undo |
| `view(file, others?)` | a file over the page: PDF, picture, text; anything else is offered as a download |
| `Avatar` | someone by their letters; with `web` (a website, domain or mail address) a company by its logo, if it has a good one |
| `Drop` | give a list: a file dropped anywhere, chosen or pasted, or copied rows; `read` gets `{ file }` or `{ words }`, what it throws is shown |
| `download`, `tableURL` | an operation that answers a table, as Excel or CSV: `download("exportCompanies", { q })` |
| `Sheet`, `Menu`, `Prose`, `Log`, `Look` | the rest |
| `app.css` | `.page`, `.headline`, `.card`, `.row`, `.field`, `.seg`, `.sw`, `.tag`, `.wait` |

`view({ id, name, mime, size }, others)` works from anywhere, `others` are the
files it came with. Never link to a file with `target="_blank"`: a phone
downloads a PDF then. The browser's way back closes the viewer. An app whose
`main` does not answer `scan.Command` cannot show a PDF.

All tabs of a browser share one live connection (`live.ts`): one leads and
passes the news on, another takes over when it goes, and then every tab reads
again. `data` and `onChange` do that by themselves; whoever uses `onTalk` gives
it a second function for what may have been missed.

Rules: every text in both languages (`t("…", "…")`), no status codes or field
names on a page, no inline `style="…"` (the page's policy refuses it, use
`style:x`), light and dark, 390 px, keyboard, and still with reduced motion.
