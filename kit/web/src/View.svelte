<script lang="ts" module>
  export type Kind = "pdf" | "picture" | "text" | "other";
  const ext = (name: string) => /\.([a-z0-9]+)$/i.exec(name)?.[1]?.toLowerCase() ?? "";
  function kindOf(f: Seen): Kind {
    const x = ext(f.name), m = f.mime ?? "";
    if (m === "application/pdf" || (!m && x === "pdf")) return "pdf";
    if (m.startsWith("image/") || (!m && /^(png|jpe?g|gif|webp|avif|bmp|svg)$/.test(x))) return "picture";
    if (/^(txt|csv|tsv|eml|json|md|log|xml|ics|vcf)$/.test(x) || /^(text\/(plain|csv|markdown|xml)|application\/json|message\/rfc822)\b/.test(m)) return "text";
    return "other";
  }
  /** What it is, for what a page cannot show. */
  function sort(f: Seen): string {
    const x = ext(f.name);
    if (/^docx?$/.test(x)) return t("Das ist ein Word-Dokument.", "This is a Word document.");
    if (/^xls[xm]?$/.test(x)) return t("Das ist eine Excel-Tabelle.", "This is an Excel sheet.");
    if (/^pptx?$/.test(x)) return t("Das ist eine PowerPoint-Präsentation.", "This is a PowerPoint presentation.");
    if (/^(zip|7z|rar|gz|tar)$/.test(x)) return t("Das ist ein Paket mit mehreren Dateien.", "This is a package of several files.");
    if (/^(mp3|m4a|wav|ogg|opus|aac)$/.test(x)) return t("Das ist eine Tonaufnahme.", "This is a recording.");
    if (/^(mp4|mov|webm|avi|mkv)$/.test(x)) return t("Das ist ein Video.", "This is a video.");
    if (kindOf(f) === "picture") return t("Dieses Bild kennt dein Browser nicht.", "Your browser does not know this kind of picture.");
    return t("Diese Art von Datei kenne ich hier nicht.", "I do not know this kind of file here.");
  }
  /** Text as it was meant: many a list out of Excel is not in UTF-8. */
  function read(raw: ArrayBuffer): string {
    const b = new Uint8Array(raw), mark = (b[0] ?? 0) * 256 + (b[1] ?? 0);
    if (mark === 0xfffe || mark === 0xfeff) return new TextDecoder(mark === 0xfffe ? "utf-16le" : "utf-16be").decode(b);
    try {
      return new TextDecoder("utf-8", { fatal: true }).decode(b, { stream: true }); // it may end within a letter
    } catch {
      return new TextDecoder("windows-1252").decode(b);
    }
  }
  const WIDTHS = [600, 1200, 1800, 2400]; // as the server draws them
  const MOST = 512 * 1024; // of a text
</script>

<script lang="ts">
  // A file over the page, on a quiet dark ground: the pages of a PDF, a
  // picture, a text. One stays where one was, and the way back closes it.
  import Icon from "@cell/ui/Icon.svelte";
  import { flushSync } from "svelte";
  import { moves } from "./alive.ts";
  import { asFault, fileURL, get, type Fault as Wrong } from "./api.ts";
  import { dialog } from "./dialog.ts";
  import Empty from "./Empty.svelte";
  import Fault from "./Fault.svelte";
  import Leaf from "./Leaf.svelte";
  import { close, viewer, type Seen } from "./view.svelte.ts";
  import { num, t } from "./words.ts";

  type Size = { width: number; height: number };
  const file = $derived(viewer.files[viewer.at]), many = $derived(viewer.files.length > 1);
  let kind = $state<Kind>("other"), pages = $state.raw<Size[]>([]), text = $state.raw<string>(), cut = $state(false), fault = $state.raw<Wrong>(), tries = $state(0);
  let stage = $state<HTMLElement>(), wide = $state(0), high = $state(0);
  let zoom = $state(1), sharp = $state(1), now = $state(1), pull = $state(0);

  $effect(() => {
    void tries;
    if (!file) return;
    const f = file, off = new AbortController();
    kind = kindOf(f);
    pages = [];
    text = fault = undefined;
    cut = false;
    zoom = sharp = now = 1;
    pull = 0;
    stage?.scrollTo(0, 0);
    load(f, kind, off.signal).catch((e) => off.signal.aborted || (fault = asFault(e)));
    return () => off.abort();
  });
  async function load(f: Seen, k: Kind, signal: AbortSignal) {
    const at = fileURL(f.id);
    if (k === "pdf") {
      const got = (await (await get(at + "/pages", { signal })).json()) as { pages: Size[] };
      if (!signal.aborted) pages = got.pages;
    } else if (k === "text") {
      const res = await get(at, { signal, headers: { Range: `bytes=0-${MOST - 1}` } });
      const said = read(await res.arrayBuffer());
      if (!signal.aborted) (text = said), (cut = Number(res.headers.get("Content-Range")?.split("/")[1] ?? 0) > MOST);
    } else if (k === "picture") {
      const size = await measure(at, signal);
      if (signal.aborted) return;
      if (size) return void (pages = [size]);
      await get(at, { signal, headers: { Range: "bytes=0-0" } }); // is it the way there, or the picture?
      if (!signal.aborted) kind = "other";
    }
  }
  /** How large a picture is, as soon as its first bytes say so. */
  async function measure(at: string, signal: AbortSignal): Promise<Size | undefined> {
    const i = new Image();
    let over = false;
    i.onload = i.onerror = () => (over = true);
    i.src = at;
    while (!i.naturalWidth && !over && !signal.aborted) await new Promise((r) => setTimeout(r, 16));
    if (signal.aborted) i.src = "";
    if (i.naturalWidth) return { width: i.naturalWidth, height: i.naturalHeight };
    // A drawing without a size of its own fills the room.
    return over && i.complete && (await i.decode().then(() => true, () => false)) ? { width: 1200, height: 900 } : undefined;
  }

  // At 100 % a page is as wide as one reads it well, a picture is whole.
  const room = $derived(Math.max(0, wide - (wide > 720 ? (many ? 176 : 64) : 16)));
  const base = (s: Size) => (kind === "pdf" ? Math.min(s.width * 1.55, room) : Math.min(s.width, room, (Math.max(0, high - 100) * s.width) / s.height));
  const least = $derived(kind === "pdf" ? 0.4 : 1);
  const from = (f: Seen, i: number, s: Size) => {
    if (kind !== "pdf") return fileURL(f.id);
    const want = base(s) * sharp * devicePixelRatio;
    return `${fileURL(f.id)}/pages/${i + 1}?width=${WIDTHS.find((w) => w >= want * 0.92) ?? WIDTHS.at(-1)}`;
  };

  // Zoom keeps what is under the pointer where it is.
  const leaf = (y: number) => {
    let best: Element | undefined, far = Infinity;
    for (const x of stage?.querySelectorAll("[data-leaf]") ?? []) {
      const r = x.getBoundingClientRect(), d = y < r.top ? r.top - y : y > r.bottom ? y - r.bottom : 0;
      if (d < far) (best = x), (far = d);
      if (r.top > y) break;
    }
    return best;
  };
  const middle = () => {
    const r = stage!.getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  };
  /** Takes hold of a place on a page; the answer brings it back there. */
  function hold(x: number, y: number) {
    const at = leaf(y), a = at?.getBoundingClientRect();
    if (!at || !a) return () => {};
    const fx = (x - a.left) / a.width, fy = (y - a.top) / a.height;
    return () => {
      const b = at.getBoundingClientRect();
      stage!.scrollLeft += b.left + fx * b.width - x;
      stage!.scrollTop += b.top + fy * b.height - y;
    };
  }
  const bound = (z: number) => Math.min(6, Math.max(least, z));
  function scale(z: number, x: number, y: number, back = hold(x, y)) {
    zoom = bound(z);
    flushSync();
    back();
  }
  let glide = 0;
  function to(z: number, x = middle().x, y = middle().y) {
    cancelAnimationFrame(glide);
    if (!moves()) return scale(z, x, y);
    const a = zoom, b = bound(z), start = performance.now(), back = hold(x, y);
    const step = (at: number) => {
      const k = Math.min(1, Math.max(0, at - start) / 180);
      scale(a * (b / a) ** (1 - (1 - k) ** 3), x, y, back);
      if (k < 1) glide = requestAnimationFrame(step);
    };
    glide = requestAnimationFrame(step);
  }
  const twice = (x: number, y: number) => kind !== "text" && to(zoom > 1.05 ? 1 : 2.2, x, y);
  $effect(() => {
    const z = zoom, i = setTimeout(() => (sharp = z), 200);
    return () => clearTimeout(i);
  });

  // Which page one is on, and where on it: it stays there when the window or the phone turns.
  let spot = { n: 0, part: 0 }, wait = 0;
  const look = () => {
    cancelAnimationFrame(wait);
    wait = requestAnimationFrame(() => {
      if (!stage) return;
      const m = middle().y, at = leaf(m);
      if (!at) return;
      const r = at.getBoundingClientRect(), n = [...stage.querySelectorAll("[data-leaf]")].indexOf(at);
      spot = { n, part: (m - r.top) / r.height };
      now = n + 1;
    });
  };
  $effect(() => {
    void wide;
    if (!stage || !spot.n) return;
    const r = stage.querySelectorAll("[data-leaf]")[spot.n]?.getBoundingClientRect();
    if (r) stage.scrollTop += r.top + spot.part * r.height - middle().y;
  });
  function page(d: number) {
    const all = stage!.querySelectorAll("[data-leaf]"), r = all[Math.min(all.length - 1, Math.max(0, now - 1 + d))]?.getBoundingClientRect();
    if (r) stage!.scrollBy({ top: r.top - stage!.getBoundingClientRect().top - 8, behavior: moves() ? "smooth" : "auto" });
  }

  function step(d: number) {
    if (!viewer.files[viewer.at + d]) return;
    viewer.at += d;
    // At the end the button one pressed is gone.
    if (!viewer.files[viewer.at + d]) stage?.focus({ preventScroll: true });
  }
  const spread = () => !!stage && stage.scrollWidth > stage.clientWidth + 1;

  function keys(e: KeyboardEvent) {
    if (!file || !stage) return;
    const k = e.key, inside = stage === document.activeElement;
    const way = { ArrowUp: -80, ArrowDown: 80, PageUp: -high * 0.9, PageDown: high * 0.9, Home: -1e9, End: 1e9 }[k];
    if ((k === "k" && (e.ctrlKey || e.metaKey)) || k === "/") void 0; // the line is behind it
    else if (e.ctrlKey || e.metaKey || e.altKey) return;
    else if (k === "Escape") close();
    else if (k === "+" || k === "=") to(zoom * 1.25);
    else if (k === "-") to(zoom / 1.25);
    else if (k === "0") to(1);
    else if (k === "ArrowLeft" || k === "ArrowRight") {
      const d = k === "ArrowLeft" ? -1 : 1;
      if (spread()) stage.scrollBy({ left: d * 80 });
      else if (many) step(d);
      else page(d);
    } else if (way && !inside) (stage.focus({ preventScroll: true }), stage.scrollBy({ top: way }));
    else return;
    e.preventDefault();
    e.stopPropagation();
  }

  /** Wheel, fingers and the mouse on the stage. */
  function hands(node: HTMLElement) {
    const off = new AbortController(), on = { signal: off.signal, passive: false };
    type Two = { d: number; x: number; y: number };
    let two: (Two & { z: number }) | undefined, one: { x: number; y: number; at: number; far: boolean; side: boolean } | undefined, tap: { x: number; y: number; at: number } | undefined;
    const both = ({ touches: [a, b] }: TouchEvent): Two => ({ d: Math.hypot(a!.clientX - b!.clientX, a!.clientY - b!.clientY), x: (a!.clientX + b!.clientX) / 2, y: (a!.clientY + b!.clientY) / 2 });
    const wheel = (e: WheelEvent) => {
      // The fingers on a trackpad arrive as a wheel with ctrl.
      if (e.ctrlKey || e.metaKey) (e.preventDefault(), scale(zoom * Math.exp(-Math.max(-60, Math.min(60, e.deltaY * (e.deltaMode ? 16 : 1))) / 160), e.clientX, e.clientY));
    };
    const start = (e: TouchEvent) => {
      const a = e.touches[0]!;
      cancelAnimationFrame(glide);
      pull = 0;
      two = e.touches.length === 2 ? { ...both(e), z: zoom } : undefined;
      one = e.touches.length === 1 ? { x: a.clientX, y: a.clientY, at: e.timeStamp, far: false, side: false } : undefined;
    };
    const move = (e: TouchEvent) => {
      if (two && e.touches.length === 2) {
        e.preventDefault();
        const m = both(e);
        node.scrollBy(two.x - m.x, two.y - m.y);
        scale((two.z * m.d) / two.d, m.x, m.y);
        (two.x = m.x), (two.y = m.y);
      } else if (one) {
        const dx = e.touches[0]!.clientX - one.x, dy = e.touches[0]!.clientY - one.y;
        if (!one.far && Math.hypot(dx, dy) > 10) (one.far = true), (one.side = many && !spread() && Math.abs(dx) > 1.5 * Math.abs(dy));
        // At either end there is nothing more: it gives way a little and comes back.
        if (one.side) pull = viewer.files[viewer.at + (dx < 0 ? 1 : -1)] ? dx : dx / 4;
      }
    };
    const end = (e: TouchEvent) => {
      const was = one, by = pull;
      if (e.touches.length) return;
      two = one = undefined;
      pull = 0;
      if (!was) return;
      if (was.side) return void (Math.abs(by) > (e.timeStamp - was.at < 300 ? 30 : 90) && step(by < 0 ? 1 : -1));
      if (was.far || e.type === "touchcancel") return;
      if (tap && e.timeStamp - tap.at < 320 && Math.hypot(was.x - tap.x, was.y - tap.y) < 30 && kind !== "text") (e.preventDefault(), (tap = undefined), twice(was.x, was.y));
      else tap = { x: was.x, y: was.y, at: e.timeStamp };
    };
    // A page larger than the window is moved with the mouse, too.
    let held: { x: number; y: number } | undefined, moved = false;
    const down = (e: PointerEvent) => {
      moved = false;
      if (e.pointerType === "mouse" && !e.button && kind !== "text" && (e.target as Element).closest("[data-leaf]") && !(e.target as Element).closest("button")) held = { x: e.clientX, y: e.clientY };
    };
    const drag = (e: PointerEvent) => {
      if (!held) return;
      if (!e.buttons) return void (held = undefined);
      if (Math.hypot(e.clientX - held.x, e.clientY - held.y) < 4 && !moved) return;
      moved = true;
      node.scrollBy(held.x - e.clientX, held.y - e.clientY);
      held = { x: e.clientX, y: e.clientY };
    };
    // Beside the page is out.
    const click = (e: MouseEvent) => !moved && !(e.target as Element).closest("[data-in]") && close();
    // Safari tells of the fingers on a trackpad in its own way.
    let z = 1;
    const own = (e: Event) => {
      if (two) return;
      const g = e as MouseEvent & { scale: number };
      e.preventDefault();
      if (e.type === "gesturestart") z = zoom;
      else scale(z * g.scale, g.clientX, g.clientY);
    };
    node.addEventListener("wheel", wheel, on);
    node.addEventListener("touchstart", start, on);
    node.addEventListener("touchmove", move, on);
    node.addEventListener("touchend", end, on);
    node.addEventListener("touchcancel", end, on);
    node.addEventListener("pointerdown", down, on);
    node.addEventListener("click", click, on);
    node.addEventListener("dblclick", (e) => (e.target as Element).closest("[data-leaf]") && twice(e.clientX, e.clientY), on);
    addEventListener("pointermove", drag, on);
    addEventListener("pointerup", () => (held = undefined), on);
    node.addEventListener("gesturestart", own, on);
    node.addEventListener("gesturechange", own, on);
    return { destroy: () => off.abort() };
  }
  const size = (n: number) => (n < 1e6 ? `${num(Math.max(1, Math.round(n / 1000)))} KB` : `${num(Math.round(n / 1e5) / 10)} MB`);
</script>

<svelte:window onkeydowncapture={keys} />

{#snippet download(main: boolean)}<a class={["b", main && "p"]} href={fileURL(file!.id)} download={file!.name}>{t("Herunterladen", "Download")}</a>{/snippet}

{#if file}
  <div class="v" role="dialog" tabindex="-1" aria-label={file.name} use:dialog>
    <div class="head">
      <div class="t" aria-live="polite"><b class="cut" title={file.name}>{file.name}</b>{#if many}<small>{t(`Datei ${viewer.at + 1} von ${viewer.files.length}`, `File ${viewer.at + 1} of ${viewer.files.length}`)}</small>{/if}</div>
      <a class="i" href={fileURL(file.id)} download={file.name} aria-label={t("Herunterladen", "Download")} title={t("Herunterladen", "Download")}>
        <svg viewBox="0 0 256 256" width="18" height="18" fill="currentColor" aria-hidden="true"><path d="M224,144v64a8,8,0,0,1-8,8H40a8,8,0,0,1-8-8V144a8,8,0,0,1,16,0v56H208V144a8,8,0,0,1,16,0Zm-101.66,5.66a8,8,0,0,0,11.32,0l40-40a8,8,0,0,0-11.32-11.32L136,124.69V32a8,8,0,0,0-16,0v92.69L93.66,98.34a8,8,0,0,0-11.32,11.32Z" /></svg>
      </a>
      <button class="i" aria-label={t("Schließen", "Close")} title={t("Schließen", "Close")} onclick={close}><Icon name="x" size={16} /></button>
    </div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="stage" data-stage data-first tabindex="0" role="group" aria-label={t("Inhalt", "Content")} bind:this={stage} bind:clientWidth={wide} bind:clientHeight={high} onscroll={look} use:hands>
      <div class="all" class:still={!pull} style:--z={zoom} style:--pull="{pull}px">
        {#if fault}
          <div class="say" data-in>
            <Fault {fault} again={["pdf-locked", "pdf-broken"].includes(fault.code) ? undefined : () => tries++}>{@render download(["pdf-locked", "pdf-broken"].includes(fault.code))}</Fault>
          </div>
        {:else if kind === "other"}
          <div class="say" data-in>
            <Empty title={sort(file)} text={t("Zeigen kann ich das hier nicht. Lade es herunter, dann öffnet es sich in deinem Programm dafür.", "I cannot show it here. Download it, and it opens in your own program for it.")}>{@render download(true)}</Empty>
            {#if file.size}<p class="mute small">{size(file.size)}</p>{/if}
          </div>
        {:else if text !== undefined}
          <div class="paper" data-in data-leaf><pre>{text}</pre>{#if cut}<p class="mute">{t("Hier geht der Text weiter. Ganz steht er in der Datei zum Herunterladen.", "The text goes on from here. All of it is in the file to download.")}</p>{/if}</div>
        {:else if pages.length && wide}
          {#each pages as s, i (file.id + "/" + i)}
            <div data-in><Leaf src={from(file, i, s)} alt={kind === "pdf" ? t(`Seite ${i + 1} von ${pages.length}`, `Page ${i + 1} of ${pages.length}`) : file.name} width={s.width} height={s.height} base={base(s)} /></div>
          {/each}
        {:else}<p class="soon">{t("Ich hole die Datei …", "Getting the file …")}</p>{/if}
      </div>
    </div>
    {#if many}
      <button class="i to l" aria-label={t("Vorige Datei", "Previous file")} title={t("Vorige Datei", "Previous file")} disabled={!viewer.at} onclick={() => step(-1)}><Icon name="back" size={18} /></button>
      <button class="i to r" aria-label={t("Nächste Datei", "Next file")} title={t("Nächste Datei", "Next file")} disabled={viewer.at === viewer.files.length - 1} onclick={() => step(1)}><Icon name="arrow" size={18} /></button>
    {/if}
    {#if !fault && kind !== "other" && (pages.length || text !== undefined)}
      <div class="tools">
        {#if kind === "pdf"}<span class="n">{t(`Seite ${now} von ${pages.length}`, `Page ${now} of ${pages.length}`)}</span>{/if}
        <button class="i" aria-label={t("Kleiner", "Smaller")} title={t("Kleiner", "Smaller")} disabled={zoom <= least} onclick={() => to(zoom / 1.25)}><svg viewBox="0 0 256 256" width="16" height="16" fill="currentColor" aria-hidden="true"><path d="M224,128a8,8,0,0,1-8,8H40a8,8,0,0,1,0-16H216A8,8,0,0,1,224,128Z" /></svg></button>
        <button class="z" aria-label={t(`${Math.round(zoom * 100)} %, zurück auf 100 %`, `${Math.round(zoom * 100)} %, back to 100 %`)} onclick={() => to(1)}>{Math.round(zoom * 100)} %</button>
        <button class="i" aria-label={t("Größer", "Larger")} title={t("Größer", "Larger")} disabled={zoom >= 6} onclick={() => to(zoom * 1.25)}><Icon name="plus" size={16} /></button>
      </div>
    {/if}
  </div>
{/if}

<style>
  :global(html:has(.v[role="dialog"])) {
    overflow: hidden;
  }
  .v {
    position: fixed;
    inset: 0;
    z-index: 80;
    display: grid;
    grid-template-rows: auto minmax(0, 1fr);
    grid-template-columns: minmax(0, 1fr);
    background: oklch(0.2 0.004 265);
    color: var(--white);
    outline: 0;
    animation: fadein 0.2s var(--ease) both;
    --focus: var(--white);
  }
  .head {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: max(10px, env(safe-area-inset-top)) 12px 10px 24px;
  }
  .t {
    display: grid;
    flex: 1;
    min-width: 0;
    line-height: 1.3;
  }
  .t b {
    font-size: var(--t-body);
  }
  .t small {
    color: rgb(255 255 255 / 0.66);
    font-size: var(--t-cap);
  }
  .i {
    display: grid;
    place-items: center;
    flex: none;
    width: 40px;
    height: 40px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--white);
    transition: background var(--d1) var(--ease), opacity var(--d1) var(--ease);
  }
  .i:not(:disabled):hover {
    background: rgb(255 255 255 / 0.14);
  }
  .i:disabled {
    opacity: 0.3;
  }
  .stage {
    overflow: auto;
    overscroll-behavior: contain;
    touch-action: pan-x pan-y;
    scrollbar-color: rgb(255 255 255 / 0.3) transparent;
  }
  .stage:focus-visible {
    outline: 1px solid rgb(255 255 255 / 0.5);
    outline-offset: -3px;
  }
  .all {
    display: grid;
    align-content: center;
    justify-items: center;
    gap: 14px;
    width: max-content;
    min-width: 100%;
    min-height: 100%;
    padding: 6px 8px 84px;
    translate: var(--pull) 0;
  }
  .still {
    transition: translate var(--d2) var(--ease);
  }
  .say {
    width: min(480px, calc(100vw - 32px));
    padding: var(--s6);
    border-radius: var(--r-lg);
    background: var(--raised);
    color: var(--ink);
    text-align: center;
    --focus: var(--accent);
    animation: popin 0.3s var(--ease) both;
  }
  .say :global(.f) {
    text-align: left;
  }
  .paper {
    width: min(860px, calc(100vw - 16px));
    padding: clamp(16px, 4vw, 48px);
    border-radius: 6px;
    background: var(--raised);
    color: var(--ink);
    box-shadow: 0 12px 40px rgb(0 0 0 / 0.35);
    animation: fadein 0.3s var(--ease) both;
  }
  pre {
    margin: 0;
    font: calc(0.8125rem * var(--z)) / 1.6 var(--font-mono);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    tab-size: 4;
  }
  .paper p {
    margin-top: var(--s5);
  }
  .soon {
    color: rgb(255 255 255 / 0.66);
    animation: fadein 0.4s 0.6s both;
  }
  .to {
    position: absolute;
    top: 50%;
    width: 48px;
    height: 48px;
    background: rgb(0 0 0 / 0.4);
  }
  .to:disabled {
    visibility: hidden;
  }
  .l {
    left: 20px;
  }
  .r {
    right: 20px;
  }
  .tools {
    position: absolute;
    bottom: max(16px, env(safe-area-inset-bottom));
    left: 50%;
    display: flex;
    align-items: center;
    translate: -50% 0;
    padding: 4px;
    border-radius: var(--r-pill);
    background: oklch(0.12 0.004 265 / 0.94);
    box-shadow: 0 8px 28px rgb(0 0 0 / 0.4), inset 0 0 0 1px rgb(255 255 255 / 0.1);
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .n {
    padding: 0 12px 0 16px;
    font-weight: 500;
  }
  .z {
    min-width: 54px;
    height: 40px;
    padding: 0;
    border: 0;
    background: none;
    color: rgb(255 255 255 / 0.78);
    font-weight: 500;
  }
  .z:hover {
    color: var(--white);
  }
  @media (max-width: 720px) {
    .head {
      padding-left: 16px;
    }
    .to {
      top: auto;
      bottom: max(16px, env(safe-area-inset-bottom));
      background: oklch(0.12 0.004 265 / 0.94);
    }
    .l {
      left: 10px;
    }
    .r {
      right: 10px;
    }
  }
</style>
