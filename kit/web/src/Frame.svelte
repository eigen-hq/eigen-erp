<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  export type Area = { href: string; label: string; /** What a phone says instead where the label is long. */ short?: string; icon: IconName; /** Something waits there: how many. That of the first area also stands on the app's icon and in the title. */ count?: number };
  export type Mood = "ok" | "warn" | "bad";
</script>

<script lang="ts">
  // The frame of every page, the console's: the black sidebar, the sheet the
  // page lies on with its light, the tabs of the open area, and the one line.
  import Icon from "@cell/ui/Icon.svelte";
  import Mark from "@cell/ui/Mark.svelte";
  import { untrack, type Snippet } from "svelte";
  import { alive } from "./alive.ts";
  import { turned } from "./dialog.ts";
  import Aurora from "./Aurora.svelte";
  import Fault from "./Fault.svelte";
  import Line, { type Hit } from "./Line.svelte";
  import type { Uploaded } from "./api.ts";
  import type { Me } from "./me.svelte.ts";
  import { strip } from "./more.ts";
  import One from "./One.svelte";
  import { at, links } from "./router.svelte.ts";
  import { named } from "./title.svelte.ts";
  import Toasts from "./Toasts.svelte";
  import View from "./View.svelte";
  import { initials, t } from "./words.ts";

  let {
    title,
    areas,
    tabs = [],
    me,
    mood = "ok",
    ideas,
    find,
    offer,
    on = (a) => (a.href === "/" ? at.path === "/" : at.path === a.href || at.path.startsWith(a.href + "/")),
    children,
  }: {
    /** The app's name beside the mark: CRM. */
    title: string;
    areas: Area[];
    /** The open area's own pages, when it has more than one. */
    tabs?: { href: string; label: string }[];
    me: Me;
    mood?: Mood;
    ideas: string[];
    find?: (q: string) => Promise<Hit[]>;
    /** What the app does by itself with a file given to the line. */
    offer?: (file: Uploaded, all: Uploaded[]) => Hit | undefined;
    on?: (a: Area) => boolean;
    children: Snippet;
  } = $props();
  let menu = $state(false), types = $state(false);
  // On a phone the areas lie under the thumb, two on each side of the face one asks. Only more than four need the menu as well.
  const foot = $derived(areas.length > 1 ? areas.slice(0, 4) : []), half = $derived(Math.ceil(foot.length / 2));
  const one = $derived(Number(/^\/proposals\/(\d+)$/.exec(at.path)?.[1] ?? 0));
  $effect(() => {
    void at.path;
    menu = false;
  });
  // The browser's tab says where one is, and so does a screen reader once the page turned.
  const page = $derived(named() ?? tabs.find((x) => x.href === at.path)?.label ?? (at.path.startsWith("/settings") ? t("Einstellungen", "Settings") : areas.find(on)?.label));
  let before = "";
  $effect(() => {
    const path = at.path;
    if (before && before !== path) turned(untrack(() => page));
    before = path;
  });
  const waits = $derived(areas[0]?.count ?? 0);
  $effect(() => void (waits ? navigator.setAppBadge?.(waits) : navigator.clearAppBadge?.())?.catch(() => {})); // the icon on a home screen
</script>

<svelte:head><title>{waits ? `(${waits}) ` : ""}{page ? `${page} | ` : ""}{title}</title></svelte:head>

<svelte:window onkeydown={(e) => e.key === "Escape" && (menu = false)} />

{#snippet place(a: Area)}
  <a href={a.href} class:on={on(a)} aria-current={on(a) ? "page" : undefined}><span><Icon name={a.icon} size={20} />{#if a.count}<b>{a.count > 99 ? "99+" : a.count}</b>{/if}</span><small class="cut">{a.short ?? a.label}</small></a>
{/snippet}

<div class="shell" class:menu class:few={foot.length === areas.length && foot.length > 0} use:links>
  <a class="skip" href="#main" onclick={(e) => (e.preventDefault(), document.querySelector<HTMLElement>("main")?.focus())}>{t("Zum Inhalt", "To the content")}</a>
  <nav class="side" aria-label={t("Bereiche", "Areas")}>
    <div class="glow" aria-hidden="true"><i class="g1"></i><i class="g2"></i></div>
    <a class="brand" href="/" aria-label="Eigen {title}"><Mark size={24} />Eigen <span class="sep">{title}</span></a>
    {#each areas as a (a.href)}
      <a href={a.href} class:on={on(a)} aria-current={on(a) ? "page" : undefined}><Icon name={a.icon} size={18} />{a.label}{#if a.count}<b class="n">{a.count > 99 ? "99+" : a.count}</b>{/if}</a>
    {/each}
    <span class="grow"></span>
    {#if me.demo}<span class="demo">{t("Beispieldaten", "Example data")}</span>{/if}
    <a href="/settings" class:on={at.path.startsWith("/settings")} aria-current={at.path.startsWith("/settings") ? "page" : undefined}><Icon name="set" size={18} />{t("Einstellungen", "Settings")}</a>
  </nav>
  <div class="sheet">
    <Aurora {mood} />
    <header class="top">
      <button class="burger" aria-label={t("Menü", "Menu")} aria-expanded={menu} onclick={() => (menu = !menu)}><i></i></button>
      <a class="who" href="/"><Mark size={22} />{title}{#if me.demo}<small>{t("Beispieldaten", "Example data")}</small>{/if}</a>
      {#if tabs.length > 1}
        <nav class="tabs" aria-label={t("Seiten", "Pages")} use:strip={at.path}>
          {#each tabs as x (x.href)}<a href={x.href} class:on={at.path === x.href} aria-current={at.path === x.href ? "page" : undefined}>{x.label}</a>{/each}
        </nav>
      {/if}
      <span class="sp"></span>
      <a class="av" href="/settings" aria-label={t(`Einstellungen, ${me.person.name}`, `Settings, ${me.person.name}`)} title={me.person.name} data-i={initials(me.person.name)}></a>
    </header>
    <main id="main" tabindex="-1" use:alive>
      {#if me.still && at.path === "/"}
        <div class="still"><section class="card need"><Fault fault={{ message: me.still.error, detail: "", next: "", raw: "", ...me.still }} /></section></div>
      {/if}
      {#if one}{#key one}<One id={one} home={areas[0]?.label ?? title} />{/key}{:else}{@render children()}{/if}
    </main>
  </div>
  {#if foot.length}
    <nav class="foot" class:off={types} aria-label={t("Bereiche", "Areas")}>
      <!-- Between them lies the face, Line.svelte. -->
      <div>{#each foot.slice(0, half) as a (a.href)}{@render place(a)}{/each}</div>
      <div>{#each foot.slice(half) as a (a.href)}{@render place(a)}{/each}</div>
    </nav>
  {/if}
  <Line {ideas} {find} {offer} speech={me.speech} model={me.model} rests={foot.length > 0} bind:types />
</div>
<View />
<Toasts />

<style>
  .shell {
    display: grid;
    grid-template-columns: var(--nav-w) minmax(0, 1fr);
    min-height: 100vh;
    background: var(--chrome);
  }
  .still {
    max-width: 1240px;
    padding: var(--s8) var(--pad) 0;
  }
  .skip {
    position: fixed;
    top: -60px;
    left: 12px;
    z-index: 99;
    padding: 10px 16px;
    border-radius: var(--r-pill);
    background: var(--white);
    color: #000;
  }
  .skip:focus {
    top: 12px;
  }
  .side {
    position: sticky;
    top: 0;
    height: 100vh;
    overflow-y: auto;
    isolation: isolate;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: var(--s5) var(--s3) var(--s4);
    color: var(--white);
    z-index: 3;
  }
  .side :focus-visible {
    outline-color: var(--white);
    outline-offset: -2px;
  }
  .side .brand {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
    min-height: 40px;
    padding: 0 12px;
    margin-bottom: var(--s5);
    color: var(--white);
    background: none;
    font-size: var(--t-lead);
    font-weight: 700;
    letter-spacing: var(--tr-t);
    flex: none;
  }
  .sep {
    font-weight: 400;
    color: rgba(255, 255, 255, 0.6);
    padding-left: 12px;
    border-left: 1px solid rgba(255, 255, 255, 0.3);
    line-height: 1;
  }
  .side a:not(.brand) {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 40px;
    padding: 4px 12px;
    flex: none;
    border-radius: var(--r-pill);
    color: rgba(255, 255, 255, 0.6);
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.25;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .side a:not(.brand):hover {
    color: var(--white);
    background: rgba(255, 255, 255, 0.06);
  }
  .side a:not(.brand).on {
    background: rgba(255, 255, 255, 0.12);
    color: var(--white);
  }
  .n {
    margin-left: auto;
    min-width: 22px;
    height: 22px;
    padding: 0 6px;
    display: grid;
    place-items: center;
    border-radius: var(--r-pill);
    background: var(--white);
    color: #000;
    font-size: var(--t-cap);
    font-variant-numeric: tabular-nums;
  }
  .grow {
    flex: 1;
  }
  .demo {
    padding: 0 12px 10px;
    color: rgba(255, 255, 255, 0.5);
    font-size: var(--t-cap);
  }
  .glow {
    display: none;
    position: absolute;
    z-index: -1;
    inset: 0 0 auto;
    height: 380px;
    overflow: hidden;
    pointer-events: none;
    mask-image: linear-gradient(#000, transparent);
  }
  :global(:root[data-lv]) .glow {
    display: block;
  }
  .glow .g1 {
    --c: var(--g1);
    --x: -70%;
    --t: 29s;
  }
  .glow .g2 {
    --c: var(--g2);
    --x: 10%;
    --t: 37s;
    --o: 0.9;
  }
  .glow i {
    position: absolute;
    left: var(--x);
    top: -210px;
    width: 150%;
    height: 420px;
    border-radius: 50%;
    opacity: var(--o, 1);
    background: radial-gradient(closest-side, color-mix(in oklch, var(--c) var(--aurn), transparent), color-mix(in oklch, var(--c) calc(var(--aurn) * 0.5), transparent) 48%, transparent);
    animation: drift var(--t) ease-in-out infinite alternate;
    animation-play-state: var(--gplay, running);
  }
  .sheet {
    position: relative;
    isolation: isolate;
    min-width: 0;
    min-height: 100vh;
    background: var(--bg-page);
    border-radius: var(--r-screen) 0 0 var(--r-screen);
  }
  main {
    container: sheet / inline-size;
    min-width: 0;
    outline: 0;
  }
  .top {
    display: flex;
    align-items: center;
    gap: var(--s2);
    min-height: 60px;
    padding: var(--s5) var(--pad) 0;
  }
  .sp {
    flex: 1;
  }
  .burger,
  .who,
  .foot {
    display: none;
  }
  .tabs {
    display: flex;
    padding: 4px;
    border-radius: var(--r-pill);
    background: var(--surface);
    overflow-x: auto;
    scrollbar-width: none;
  }
  :global(:root[data-lv]) .tabs {
    background: var(--shade);
  }
  .tabs a {
    height: 32px;
    padding: 0 16px;
    display: flex;
    align-items: center;
    border-radius: var(--r-pill);
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
    white-space: nowrap;
  }
  .tabs a:hover {
    color: var(--ink);
  }
  .tabs a.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .av {
    width: 40px;
    height: 40px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
    flex: none;
  }
  @media (max-width: 45em) {
    /* Holds the sheet's margin in: it would move the whole page down once the sheet is there. */
    .shell {
      display: flow-root;
    }
    .sheet::before {
      content: "";
      position: fixed;
      inset: 0 0 auto;
      height: 56px;
      background: var(--chrome);
      z-index: 44;
    }
    .side {
      position: fixed;
      inset: 56px 0 0;
      height: auto;
      background: var(--chrome);
      transform: translateX(-105%);
      opacity: 0;
      visibility: hidden;
      transition: transform var(--d2) var(--ease), opacity var(--d2) var(--ease), visibility var(--d2);
      z-index: 50;
      padding-top: var(--s4);
    }
    .side a:not(.brand) {
      min-height: 48px;
      font-size: var(--t-lead);
    }
    .menu .side {
      transform: none;
      opacity: 1;
      visibility: visible;
    }
    .side .brand {
      display: none;
    }
    .sheet {
      margin-top: 56px;
      border-radius: var(--r-screen) var(--r-screen) 0 0;
      min-height: calc(100vh - 56px);
    }
    .top {
      min-height: 0;
      padding: 0 var(--s4);
    }
    .top:has(.tabs) {
      padding-top: var(--s4);
    }
    .burger {
      display: grid;
      place-items: center;
      position: fixed;
      left: 8px;
      top: 8px;
      z-index: 60;
      width: 40px;
      height: 40px;
      border: 0;
      background: transparent;
    }
    .burger i {
      width: 16px;
      height: 2px;
      border-radius: var(--r-2);
      background: var(--white);
      box-shadow: 0 -5px 0 var(--white), 0 5px 0 var(--white);
    }
    .who {
      display: flex;
      align-items: center;
      gap: 12px;
      position: fixed;
      left: 52px;
      top: 0;
      height: 56px;
      color: var(--white);
      font-weight: 700;
      font-size: var(--t-lead);
      letter-spacing: var(--tr-t);
      z-index: 45;
    }
    .av {
      position: fixed;
      top: 8px;
      right: 8px;
      z-index: 45;
      background: var(--white);
      color: #000;
    }
    .who small {
      color: rgba(255, 255, 255, 0.6);
      font-size: var(--t-cap);
      font-weight: 400;
      letter-spacing: 0;
    }
    .few .burger {
      display: none;
    }
    .few .who {
      left: 16px;
    }
    .sp {
      display: none;
    }
    :global(:root:has(.foot)) {
      --foot: calc(60px + env(safe-area-inset-bottom));
    }
    .foot {
      position: fixed;
      z-index: 46;
      inset: auto 0 0;
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
      column-gap: 72px;
      height: var(--foot);
      padding-bottom: env(safe-area-inset-bottom);
      background: var(--bg-page);
      box-shadow: 0 -1px 0 var(--edge);
      color: var(--t2);
    }
    .foot.off {
      visibility: hidden;
    }
    .foot div {
      display: flex;
      min-width: 0;
    }
    .foot a {
      flex: 1 1 auto;
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      align-content: end;
      justify-items: center;
      gap: 4px;
      min-width: 0;
      padding: 0 4px 8px;
    }
    .foot small {
      max-width: 100%;
      font-size: min(var(--t-cap), 13px); /* as phones do it: the bar stays a bar, however large the letters are */
      line-height: 14px;
    }
    .foot a.on {
      color: var(--ink);
      font-weight: 600;
    }
    .foot span {
      position: relative;
      display: grid;
    }
    .foot b {
      position: absolute;
      left: 14px;
      top: -6px;
      display: grid;
      place-items: center;
      min-width: 18px;
      height: 18px;
      padding: 0 5px;
      border-radius: var(--r-pill);
      background: var(--ink);
      color: var(--bg-page);
      font-size: 11px;
      font-weight: 600;
      line-height: 1;
      font-variant-numeric: tabular-nums;
    }
  }
</style>
