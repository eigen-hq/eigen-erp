<script lang="ts" module>
  export type Item = { label: string; press: () => void; bad?: boolean; hint?: string } | "-";
</script>

<script lang="ts">
  // A few more ways, behind one button.
  import type { Snippet } from "svelte";
  import { menu } from "./dialog.ts";
  let { items, label, class: cls = "b round", up = false, children }: { items: Item[]; label: string; class?: string; up?: boolean; children: Snippet } = $props();
  let open = $state(false);
  let box = $state<HTMLElement>();
  // Near the lower edge it opens upwards, so the line does not cover it, and
  // at the sides it moves in as far as it takes to be seen whole.
  const fit = (list: HTMLElement) => {
    const inSheet = !!box!.closest('[role="dialog"]');
    const look = () => {
      list.style.right = "0px";
      const r = list.getBoundingClientRect(), left = Math.max(8, box!.closest('[role="dialog"], main')?.getBoundingClientRect().left ?? 0);
      if (r.bottom > innerHeight - (inSheet ? 12 : 104) && box!.getBoundingClientRect().top > r.height + 60) list.classList.add("up");
      list.style.right = `${Math.min(r.left - left, 0) + Math.max(r.right - innerWidth + 8, 0)}px`;
    };
    look();
    addEventListener("resize", look);
    return { destroy: () => removeEventListener("resize", look) };
  };
</script>

<svelte:window onpointerdown={(e) => open && !box?.contains(e.target as Node) && (open = false)} />
<span class="m" bind:this={box}>
  <button type="button" class={cls} aria-haspopup="menu" aria-expanded={open} aria-label={label} title={label} onclick={() => (open = !open)}>{@render children()}</button>
  {#if open}
    <div class={["list", up && "up"]} role="menu" tabindex="-1" aria-label={label} use:fit use:menu={() => (open = false)}>
      {#each items as it, i (i)}
        {#if it === "-"}<hr />{:else}<button type="button" role="menuitem" class:bad={it.bad} onclick={() => ((open = false), it.press())}>{it.label}{#if it.hint}<small>{it.hint}</small>{/if}</button>{/if}
      {/each}
    </div>
  {/if}
</span>

<style>
  .m {
    position: relative;
    display: inline-flex;
  }
  .list {
    position: absolute;
    z-index: 40;
    top: calc(100% + 6px);
    right: 0;
    min-width: 200px;
    width: max-content;
    max-width: min(420px, calc(100vw - 24px));
    padding: 6px;
    outline: 0;
    border-radius: 18px;
    background: var(--surface);
    box-shadow: var(--shadow-lg), inset 0 0 0 1px var(--hl);
    animation: popin 0.18s var(--ease) both;
  }
  .list:global(.up) {
    top: auto;
    bottom: calc(100% + 6px);
  }
  .list button {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    width: 100%;
    min-height: 36px;
    align-items: center;
    padding: 6px 12px;
    border: 0;
    border-radius: 12px;
    background: none;
    font-size: var(--t-sm);
    font-weight: 500;
    text-align: left;
  }
  .list button:is(:hover, :focus-visible) {
    background: var(--tint-ink);
  }
  .list button:focus-visible {
    outline-offset: -2px;
  }
  .bad {
    color: var(--bad-ink);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 400;
  }
  hr {
    margin: 6px 12px;
    border: 0;
    border-top: 1px solid var(--hl);
  }
</style>
