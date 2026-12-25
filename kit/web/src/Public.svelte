<script lang="ts">
  // The frame of a page for visitors: the company's logo and name, calm light, one column to read, and
  // small at the end what belongs there. In a frame on the company's website it takes less room.
  import type { Snippet } from "svelte";
  import Aurora from "./Aurora.svelte";
  import { ground } from "./ground.ts";
  import { framed, house } from "./visit.ts";
  import { lang, speak, t, type Lang } from "./words.ts";

  let { end, children }: { /** Right of the name, such as a way to close it. */ end?: Snippet; children: Snippet } = $props();
  let logo = $state.raw<{ full: boolean; plate: string }>(), none = $state(!house.logo);
  function come(e: Event) {
    try {
      logo = ground(e.currentTarget as HTMLImageElement);
    } catch {
      logo = { full: false, plate: "#fff" };
    }
  }
  const langs: [Lang, string][] = [["de", "Deutsch"], ["en", "English"]];
  // In a frame a link would open the other page inside of it.
  const to = framed ? "_blank" : undefined;
</script>

{#snippet name()}
  {#if !none}<img src="/visit/logo" alt="" width="36" height="36" class:there={logo} class:full={logo?.full} style:background-color={logo?.plate} onload={come} onerror={() => (none = true)} />{/if}
  <b>{house.company}</b>
{/snippet}

<div class="public" class:framed>
  <div class="light" aria-hidden="true"><Aurora /></div>
  <header>
    {#if house.website}<a class="name" href={house.website} target={to} rel="noreferrer">{@render name()}</a>{:else}<span class="name">{@render name()}</span>{/if}
    {#if end}<div class="end">{@render end()}</div>{/if}
  </header>
  <main>{@render children()}</main>
  <footer>
    {#if house.privacy || house.imprint}
      <nav aria-label={t("Rechtliches", "Legal")}>
        {#if house.imprint}<a href={house.imprint} target={to} rel="noreferrer">{t("Impressum", "Legal notice")}</a>{/if}
        {#if house.privacy}<a href={house.privacy} target={to} rel="noreferrer">{t("Datenschutz", "Privacy")}</a>{/if}
      </nav>
    {/if}
    <div class="langs" role="group" aria-label={t("Sprache", "Language")}>
      {#each langs as [l, name] (l)}<button lang={l} aria-pressed={lang === l} onclick={() => lang !== l && speak(l)}>{name}</button>{/each}
    </div>
  </footer>
</div>

<style>
  :global(html, body) {
    background: var(--bg-page);
  }
  .public {
    position: relative;
    isolation: isolate;
    display: grid;
    grid-template: auto 1fr auto / minmax(0, 1fr);
    max-width: 728px;
    min-height: 100dvh;
    margin: 0 auto;
    padding: var(--s5) var(--s6);
  }
  .light {
    position: fixed;
    z-index: -1;
    inset: 0 -48px; /* its round corners lie outside */
    overflow: hidden;
    opacity: 0.8;
    pointer-events: none;
  }
  header {
    display: flex;
    align-items: center;
    gap: var(--s4);
    min-height: 40px;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    min-height: 40px;
    font-size: var(--t-lead);
    letter-spacing: var(--tr-t);
    line-height: 1.25;
  }
  .name b {
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  /* Without a logo the name is the mark. */
  .name > b:first-child {
    font-size: var(--t-title);
  }
  img {
    flex: none;
    padding: 5px;
    border-radius: 28%;
    object-fit: contain;
    opacity: 0;
    transition: opacity var(--d2) var(--ease);
  }
  .full {
    padding: 0;
    object-fit: cover;
  }
  .there {
    opacity: 1;
    /* A white one keeps its edge on a white page. */
    outline: 1px solid rgb(127 127 127 / 0.24);
    outline-offset: -1px;
  }
  .end {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    margin-left: auto;
  }
  main {
    container: sheet / inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--s5);
    padding: clamp(32px, 9vh, 96px) 0 var(--s8);
  }
  main :global(.headline) {
    font-size: clamp(1.875rem, 7cqi, 2.875rem);
  }
  /* The signed-in frame lets a card rise as it comes into sight; here it is there at once. */
  :global(:root[data-lv]) main :global(:is(.card, .play):not([data-seen])),
  :global(:root[data-lv]) main :global(:is(.card, .play):not([data-seen]) *) {
    animation-play-state: running !important;
  }
  footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 4px var(--s5);
    margin: 0 -8px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  footer > * {
    display: flex;
  }
  footer :is(a, button) {
    display: flex;
    align-items: center;
    min-height: 32px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    transition: color var(--d1) var(--ease);
  }
  footer :is(a, button):hover,
  [aria-pressed="true"] {
    color: var(--ink);
  }
  [aria-pressed="true"] {
    cursor: default;
    font-weight: 500;
  }
  .langs {
    margin-left: auto;
  }
  .framed {
    padding: 12px var(--s4);
  }
  .framed main {
    gap: var(--s4);
    padding: var(--s4) 0 var(--s5);
  }
  .framed main :global(.headline) {
    font-size: 1.625rem;
    line-height: 1.15;
  }
  @media (max-width: 720px) {
    .public {
      padding: var(--s4);
    }
    main {
      padding-top: var(--s8);
    }
  }
  @media (pointer: coarse) {
    footer :is(a, button) {
      min-height: 44px;
    }
  }
  @media print {
    .light,
    .langs {
      display: none;
    }
  }
</style>
