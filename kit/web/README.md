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
      <Pages {me} />
    </Frame>
  {/snippet}
</Start>
```

Which page stands where the app says once. The first one comes with the frame,
the others when somebody goes there: the file is on its way as soon as the
pointer or the finger is on the link. A page gets what `Pages` is given, and a
number in its address as `id`:

```ts
pages({
  "/": Home,
  "/notes": lazy(() => import("./pages/Notes.svelte")),
  "/notes/:id": lazy(() => import("./pages/Note.svelte")),
  "/settings*": lazy(() => import("./pages/Settings.svelte")),
});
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
| `Start`, `Frame` | waits for who is here; sidebar, light, tabs, the one line. On a phone up to four areas lie at the bottom with the line's face among them (`short` where a label is long); only an app with more has the menu as well |
| `Pages`, `pages`, `lazy` | the page of the address; no network, a newer release and an address there is none for are taken care of |
| `Line`, `Talk` | ask, tell, find, speak, drop a file (`offer`: what the app does with one by itself); the talk above it (`talk.begin`, `talk.ref`) |
| `Proposal` | a prepared step with its yes, change and not now. A look's `acts` says what of that it needs: `"yes"` alone where later makes no sense, `"none"` for something to read that goes by itself. A look's `then` gets what the operation answered, to go on from there; `lasting` offers no undo. `by` carries out the yes with an operation of the app's own, also one that may wait for a network. `first` is what comes before the yes and stands in its place until then: calling, on a phone, or connecting a mailbox (`or`: another way beside it) |
| `Routines` | what the agent does for the person again and again, for the settings page: `<section class="card" id="routines"><h2>…</h2><Routines ideas={["…"]} /></section>`. The report of a run is a card of kind `report`, `Proposal` knows it (read it, ask on) |
| `Fault`, `Empty`, `Toasts` (`tell`, `wrong`) | what did not work, what is empty, news with undo; `about` names what it is about |
| `draft.get(name)`, `draft.set(name, what?)` | what somebody typed and did not send yet, on this device. The line and every card do it by themselves |
| `view(file, others?)` | a file over the page: PDF, picture, text; anything else is offered as a download |
| `Avatar` | someone by their letters; with `web` (a website, domain or mail address) a company by its logo, if it has a good one |
| `Drop` | give a list: a file dropped anywhere, chosen or pasted, or copied rows; `read` gets `{ file }` or `{ words }`, with `many` also `{ files }`, what it throws is shown |
| `download`, `tableURL` | an operation that answers a table, as Excel or CSV: `download("exportCompanies", { q })` |
| `Calendar` | a card for the settings: the person's days from here in their own calendar (`App.Calendar`); `about` says what stands in it |
| `Install` | for the settings: how the app gets onto the home screen; nothing where it is there already |
| `Forget` | deletes somebody for good, after one look at it: what goes, what stays, why and until when, which papers are still needed, the answer they get, and a copy first: `<Forget ref="person/12" name={p.name} onclose={…} ongone={…} />`. Where an AI prepared it the card shows the same, by itself |
| `Privacy` | a card for the settings (`#privacy`): everything about oneself to take along, and how long what stays |
| `copyOf(ref?)` of `@cell/app/person` | puts everything about somebody into one file and downloads it; without a ref about oneself |
| `signOut()` | signs out, asks first about what still waits here, and clears the device. Never link to `/auth/logout` |
| `titled(() => company?.name)` | the page's name in the browser's tab, where it is not that of its area or tab |
| `later`, `net.away` | what waits on this device (`later.inputs`), and whether the server is out of reach |
| `Said`, `Say`, `Mark`, `Tell` | a form a sentence fills in, see [Forms](../README.md#forms); `Tell` is the field alone, typed or spoken |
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

## Pages for visitors

For people without an account, served by `k.Front`, with a `main.ts` of its own
that only mounts the page:

```svelte
<script lang="ts">
  import Fault from "@cell/app/Fault.svelte";
  import Public from "@cell/app/Public.svelte";
  import { asFault, house, visit } from "@cell/app/visit";
  import { t } from "@cell/app/words";
</script>

<Public>
  <h1 class="headline">{t("Wie können wir helfen?", "How can we help?")}</h1>
  <form class="card" onsubmit={…}>…</form>   <!-- await visit("/ask/api/new", { text }) -->
</Public>
```

- `Public` brings the company's logo and name, the light, a width to read in,
  privacy and imprint, and the language. `end` puts something right of the name.
- `visit(address, input?)` is `call` for visitors: the same `Fault`, never a way
  to a sign-in. `house` is what the page knows of the company, `framed` says it
  stands on another website. `?lang=en` in a link opens it in English.
- After an `app.Form` that did not get through, `house.fault` says why and
  `house.kept` has what they wrote, by the names of its fields.
- Import from `@cell/app/…`, never from `@cell/app` or `@cell/ui/theme`: those
  bring the signed-in frame. Without them a page is about 34 KB of code and
  styles over the wire (gzip), a quarter of an app.
- Visitors are strangers: "Sie", and nothing they would have to know from inside.

## Without a network

The page opens, keeps what it shows and says so in one line above the one line,
all by itself. An operation the app marks `Later` waits on the device:

```ts
const r = await api.clockIn({ site: 4 });   // undefined: it waits, and the person was told
```

What one has to look up on the way, the app names. It is kept for who is signed
in, readable without a network with the time it is from, and gone when they sign
out or somebody else signs in. Name no more than one person needs for a day, and
nothing that comes from another app:

```ts
keep([["getToday", {}, today.value], ["getCompany", { id: 7 }]]);   // the answer, where the page has it
```

A card's yes whose operation (`by`) is `Later` takes the card off the desk at once
(`later.settled(id)`) and brings it back when it is discarded. A recording made
where nobody can write it down is a file like any other: `listen()`, then
`stop((tape) => …)` gives its number.

So a page shows what was pressed without waiting for `r`. A file taken without a
network has a number below zero until it is sent; `fileURL` shows it, and in the
input of a `Later` operation it becomes the real one. All other operations throw
the usual fault. Under `npm run dev` nothing is kept.

`talk.say("Was fehlt hier noch?", { ref: "invoice/12" })` sends a sentence about
a thing. `/?say` opens the app with the cursor in the line. The count of the
first area stands in the title and on the app's icon.

The microphone stands in the line, and `listen` from `@cell/app/voice` brings it to
a field. An example without a speech model gives `App.Features` a `said`: a
sentence for each kind of thing one may be at (`"": …, "invoice": …`). It comes out
as what one said, and nothing is recorded.

The icons are made from `web/public/favicon.svg` and committed beside it. Run it
again when the mark changes:

```json
"scripts": { "icons": "node kit/web/icons.js" }
```

Rules: every text in both languages (`t("…", "…")`), no status codes or field
names on a page, no inline `style="…"` (the page's policy refuses it, use
`style:x`), light and dark, 390 px, keyboard, and still with reduced motion.
