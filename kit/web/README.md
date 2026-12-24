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
cards({ sendNote: { card: NoteCard, yes: { de: "Senden", en: "Send" } } });
```

| Part | What it is |
|---|---|
| `Start`, `Frame` | waits for who is here; sidebar, light, tabs, the one line |
| `Line`, `Talk` | ask, tell, find, speak, drop a file; the talk above it (`talk.begin`, `talk.ref`) |
| `Proposal` | a prepared step with its yes, change and not now |
| `Fault`, `Empty`, `Toasts` (`tell`, `wrong`) | what did not work, what is empty, news with undo |
| `Sheet`, `Menu`, `Avatar`, `Prose`, `Log`, `Look` | the rest |
| `app.css` | `.page`, `.headline`, `.card`, `.row`, `.field`, `.seg`, `.sw`, `.tag`, `.wait` |

Rules: every text in both languages (`t("…", "…")`), no status codes or field
names on a page, no inline `style="…"` (the page's policy refuses it, use
`style:x`), light and dark, 390 px, keyboard, and still with reduced motion.
