<script lang="ts" module>
  export type Hit = { href: string; title: string; sub?: string; company?: boolean; web?: string; icon?: import("@cell/ui/icons").IconName };
</script>

<script lang="ts">
  // The one line: ask, tell, find, speak, or drop something in. It stands at
  // the same place on every page, and the talk rises above it.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { tick, untrack } from "svelte";
  import { fileURL, type Uploaded } from "./api.ts";
  import Avatar from "./Avatar.svelte";
  import Away from "./Away.svelte";
  import { moves } from "./alive.ts";
  import { onTalk } from "./data.svelte.ts";
  import { go } from "./router.svelte.ts";
  import { wrong } from "./say.svelte.ts";
  import { talk } from "./talk.svelte.ts";
  import Talk from "./Talk.svelte";
  import { canSpeak, listen, type Listening } from "./voice.ts";
  import { announce } from "./dialog.ts";
  import { t } from "./words.ts";

  let {
    ideas,
    find,
    offer,
    speech = false,
    model = true,
  }: {
    ideas: string[];
    find?: (q: string) => Promise<Hit[]>;
    /** What the app does with a file by itself, such as taking in a list: it stands above the line, and a click takes the file there. */
    offer?: (file: Uploaded) => Hit | undefined;
    speech?: boolean;
    model?: boolean;
  } = $props();
  let field = $state<HTMLTextAreaElement>(), pick = $state<HTMLInputElement>(), dock = $state<HTMLElement>();
  let text = $state(""), named = $state.raw<Hit[]>([]), at = $state(-1), over = $state(false), focused = $state(false);
  let ear = $state.raw<Listening>(), writing = $state(false), level = $state(0);
  let turn = $state(0);
  // The page may change them at any time: the first of the new ones shows.
  const idea = $derived(ideas[turn % ideas.length] ?? t("Frag, erzähl oder such etwas", "Ask, tell or find something"));

  onTalk((e) => talk.heard(e), () => void (talk.id && talk.load(talk.id)));
  $effect(() => talk.resume());
  $effect(() => {
    if (talk.focus) void tick().then(() => field?.focus());
  });
  $effect(() => {
    if (talk.draft) (text = talk.draft), (talk.draft = "");
  });
  // At rest it shows what one can say, one after the other.
  $effect(() => {
    if (text || focused || !moves()) return;
    const i = setInterval(() => turn++, 5200);
    return () => clearInterval(i);
  });
  const offers = $derived(offer ? talk.files.flatMap((f) => ("id" in f && offer(f)) || []) : []);
  const hits = $derived([...offers, ...named]);
  $effect(() => {
    if (offers.length) announce(t(`Vorschlag: ${offers[0]!.title}, mit den Pfeiltasten auswählen`, `Suggestion: ${offers[0]!.title}, pick with the arrow keys`));
  });
  // Few words may be a name: what carries it shows above the line.
  $effect(() => {
    const q = text.trim();
    at = -1;
    if (!find || q.length < 2 || q.length > 40 || q.includes("\n") || talk.about) return void (named = []);
    let on = true;
    const w = setTimeout(() => void find(q).then((h) => on && found(h.slice(0, 6))).catch(() => {}), 120);
    return () => ((on = false), clearTimeout(w));
  });
  $effect(() => {
    if (!ear) return;
    const now = ear;
    let raf = requestAnimationFrame(function step() {
      level = now.level();
      raf = requestAnimationFrame(step);
    });
    return () => cancelAnimationFrame(raf);
  });

  function found(h: Hit[]) {
    if (h.length && h.length !== named.length) announce(h.length === 1 ? t(`Gefunden: ${h[0]!.title}`, `Found: ${h[0]!.title}`) : t(`${h.length} gefunden, mit den Pfeiltasten auswählen`, `${h.length} found, pick with the arrow keys`));
    named = h;
  }
  const waiting = $derived(talk.files.some((f) => "wait" in f));
  const can = $derived((!!text.trim() || talk.files.length > 0) && !waiting && !writing);
  function send() {
    if (at >= 0 && hits[at]) return open(hits[at]!);
    if (!can) return;
    const said = text.trim();
    text = "";
    named = [];
    void talk.say(said);
  }
  function open(h: Hit) {
    if (offers.includes(h)) talk.files = []; // it goes along to the page
    text = "";
    named = [];
    field?.blur();
    talk.open = false;
    void go(h.href);
  }
  function keys(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Enter" && !e.shiftKey) (e.preventDefault(), send());
    else if (e.key === "Escape") {
      if (named.length) named = [];
      else if (talk.about) talk.about = undefined;
      else (talk.open = false), field?.blur();
    } else if (hits.length && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      e.preventDefault();
      const n = hits.length;
      at = e.key === "ArrowUp" ? (at < 0 ? n - 1 : at - 1) : at + 1 >= n ? -1 : at + 1;
    }
  }
  function anywhere(e: KeyboardEvent) {
    const typing = e.target instanceof HTMLElement && (e.target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(e.target.tagName));
    if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) (e.preventDefault(), field?.focus());
  }
  async function speak() {
    try {
      if (!ear) return void (ear = await listen());
      const now = ear;
      ear = undefined;
      writing = true;
      const said = await now.stop();
      text = [text.trim(), said.trim()].filter(Boolean).join(" ");
      field?.focus();
    } catch (e) {
      wrong(e);
    } finally {
      writing = false;
    }
  }
  const has = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");
  $effect(() => () => untrack(() => ear)?.cancel());
</script>

<svelte:window
  onkeydown={anywhere}
  ondragenter={(e) => has(e) && (over = true)}
  ondragover={(e) => has(e) && e.preventDefault()}
  ondragleave={(e) => !e.relatedTarget && (over = false)}
  ondrop={(e) => {
    if (!has(e)) return;
    e.preventDefault();
    over = false;
    void talk.take(e.dataTransfer!.files);
  }}
/>

{#if over}<div class="drop" aria-hidden="true"><Mascot mood="wow" size={72} ring /><b>{t("Einfach loslassen, ich kümmere mich darum.", "Just let go, I will take care of it.")}</b></div>{/if}

<div class="dock" class:talking={talk.open} bind:this={dock}>
  {#if talk.open}<Talk />{/if}
  {#if hits.length}
    <div class="hits" id="line-hits" role="listbox" aria-label={offers.length ? t("Vorschläge", "Suggestions") : t("Gefunden", "Found")}>
      {#each hits as h, i (h.href)}
        <a class="row" id="line-hit-{i}" tabindex="-1" class:on={i === at} role="option" aria-selected={i === at} href={h.href} onclick={(e) => (e.preventDefault(), open(h))}>
          {#if h.icon}<Icon name={h.icon} size={18} />{:else}<Avatar name={h.title} company={h.company} web={h.web} size={28} />{/if}
          <span class="mid"><span class="cut">{h.title}</span>{#if h.sub}<small class="cut">{h.sub}</small>{/if}</span>
        </a>
      {/each}
    </div>
  {/if}
  <Away />
  <form class="line" class:focused onsubmit={(e) => (e.preventDefault(), send())}>
    {#if talk.about}
      <span class="about"><Icon name="arrow" size={12} /><span class="cut">{talk.about.label}</span><button type="button" aria-label={t("Nicht dazu", "Not about this")} onclick={() => (talk.about = undefined)}><Icon name="x" size={10} /></button></span>
    {/if}
    {#if talk.files.length}
      <div class="files">
        {#each talk.files as f, i (i)}
          <span class="tag" class:wait={"wait" in f}>
            {#if "id" in f && f.mime.startsWith("image/")}<img src={fileURL(f.id)} alt="" />{:else}<Icon name="clip" size={12} />{/if}
            <span class="cut">{f.name}</span>
            <button type="button" aria-label={t(`${f.name} weglassen`, `Leave out ${f.name}`)} onclick={() => (talk.files = talk.files.filter((x) => x !== f))}><Icon name="x" size={10} /></button>
          </span>
        {/each}
      </div>
    {/if}
    <div class="in1">
      <button type="button" class="face" aria-label={talk.open ? t("Gespräch schließen", "Close the talk") : t("Gespräch öffnen", "Open the talk")} aria-expanded={talk.open} onclick={() => (talk.open = !talk.open)}>
        <Mascot mood={!model ? "sleep" : talk.busy ? "think" : ear || text ? "listen" : "neutral"} hover="happy" size={36} ring />
      </button>
      <div class="box">
        {#if !text}
          {#key idea}<span class="ph" class:still={focused || ear || writing || talk.about} aria-hidden="true">{ear ? t("Ich höre zu …", "I am listening …") : writing ? t("Ich schreibe mit …", "Writing it down …") : talk.about ? (talk.about.ask ?? t("Was soll anders sein?", "What should be different?")) : talk.open && talk.turns.length ? t("Antworten …", "Answer …") : idea}</span>{/key}
        {/if}
        <textarea bind:this={field} bind:value={text} rows="1" autocomplete="off" enterkeyhint="send" aria-autocomplete={find || offer ? "list" : undefined} aria-controls={hits.length ? "line-hits" : undefined} aria-activedescendant={at >= 0 ? `line-hit-${at}` : undefined} aria-label={t("Frag, erzähl oder such etwas", "Ask, tell or find something")} onkeydown={keys} onfocus={() => (focused = true)} onblur={() => (focused = false)} onpaste={(e) => e.clipboardData?.files.length && (e.preventDefault(), void talk.take(e.clipboardData.files))}></textarea>
      </div>
      <button type="button" class="ic" aria-label={t("Datei dazugeben", "Add a file")} title={t("Datei dazugeben", "Add a file")} onclick={() => pick?.click()}><Icon name="clip" size={18} /></button>
      <input bind:this={pick} type="file" multiple hidden onchange={() => (pick!.files && void talk.take([...pick!.files]), (pick!.value = ""))} />
      {#if speech && canSpeak}
        <button type="button" class="ic" class:rec={ear} style:--lv={level} disabled={writing} aria-pressed={!!ear} aria-label={ear ? t("Fertig gesprochen", "Done speaking") : t("Sprechen", "Speak")} title={t("Sprechen", "Speak")} onclick={speak}><Icon name={ear ? "stop" : "mic"} size={18} /></button>
      {/if}
      {#if talk.busy && !text.trim()}
        <button type="button" class="go" aria-label={t("Anhalten", "Stop")} onclick={() => talk.stop()}><Icon name="stop" size={14} /></button>
      {:else}
        <button class="go" aria-label={t("Losschicken", "Go")} disabled={!can}><Icon name="up" size={18} /></button>
      {/if}
    </div>
  </form>
</div>

<style>
  .dock {
    position: fixed;
    z-index: 48;
    bottom: 20px;
    left: calc(var(--nav-w) + (100vw - var(--nav-w)) / 2);
    translate: -50% 0;
    width: min(680px, calc(100vw - var(--nav-w) - 48px));
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    pointer-events: none;
  }
  .dock > :global(*) {
    pointer-events: auto;
  }
  .line {
    position: relative;
    padding: 6px;
    border-radius: 30px;
    background: color-mix(in oklch, var(--ink) 7%, var(--bg-page));
    box-shadow: var(--shadow-lg), inset 0 0 0 1px var(--edge);
    transition: box-shadow var(--d2) var(--ease);
  }
  .line.focused {
    box-shadow: var(--shadow-lg), inset 0 0 0 2px var(--focus);
  }
  .in1 {
    display: flex;
    align-items: flex-end;
    gap: 4px;
  }
  .face {
    flex: none;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
  }
  .box {
    position: relative;
    flex: 1;
    min-width: 0;
    padding: 11px 6px;
  }
  textarea,
  textarea:focus-visible {
    display: block;
    width: 100%;
    max-height: 200px;
    padding: 0;
    border: 0;
    outline: 0;
    background: none;
    font-size: var(--t-lead);
    line-height: 22px;
    resize: none;
    field-sizing: content;
  }
  .ph {
    position: absolute;
    inset: 11px 6px auto;
    overflow: hidden;
    color: var(--mute);
    font-size: var(--t-lead);
    line-height: 22px;
    text-overflow: ellipsis;
    white-space: nowrap;
    pointer-events: none;
    animation: popin 0.5s var(--ease) both;
  }
  .ph.still {
    animation: none;
  }
  .ic,
  .go {
    flex: none;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--t2);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .ic:hover {
    background: var(--tint-ink);
    color: var(--ink);
  }
  .rec {
    color: var(--bg-page) !important;
    background: var(--ink) !important;
    box-shadow: 0 0 0 calc(var(--lv) * 14px) color-mix(in oklch, var(--ink) 18%, transparent);
  }
  .go {
    background: var(--ink);
    color: var(--bg-page);
  }
  .go:disabled {
    background: var(--field);
    color: var(--mute);
    opacity: 1;
  }
  .about,
  .files {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 10px 6px 14px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .files {
    flex-wrap: wrap;
    padding-left: 8px;
  }
  .files .tag {
    max-width: 240px;
    height: 30px;
    padding-right: 6px;
  }
  .files img {
    width: 20px;
    height: 20px;
    margin-left: -4px;
    border-radius: 5px;
    object-fit: cover;
  }
  .about button,
  .files button {
    display: grid;
    place-items: center;
    flex: none;
    width: 20px;
    height: 20px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--field);
  }
  .hits {
    padding: 6px;
    border-radius: 24px;
    background: var(--surface);
    box-shadow: var(--shadow-lg), inset 0 0 0 1px var(--hl);
    animation: popin 0.18s var(--ease) both;
  }
  .hits .mid {
    display: flex;
    align-items: baseline;
    gap: 10px;
    font-weight: 500;
  }
  .hits .mid > span {
    flex: none;
    max-width: 60%;
  }
  .hits small {
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 400;
  }
  .drop {
    position: fixed;
    inset: 0;
    z-index: 95;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 20px;
    background: color-mix(in oklch, var(--bg-page) 82%, transparent);
    backdrop-filter: blur(18px);
    font-size: var(--t-title);
    letter-spacing: var(--tr-t);
    animation: fadein 0.2s ease both;
    pointer-events: none;
  }
  @media (max-width: 720px) {
    .dock {
      left: 0;
      bottom: 0;
      translate: none;
      width: 100vw;
      padding: 0 10px max(10px, env(safe-area-inset-bottom));
    }
  }
</style>
