<script lang="ts" module>
  export type Item = { label: string; press: () => void; bad?: boolean; hint?: string } | "-";
</script>

<script lang="ts">
  // A few more ways, behind one button.
  import type { Snippet } from "svelte";
  let { items, label, class: cls = "b round", up = false, children }: { items: Item[]; label: string; class?: string; up?: boolean; children: Snippet } = $props();
  let open = $state(false);
  let box = $state<HTMLElement>();
  // Near the lower edge it opens upwards, so the line does not cover it.
  const fit = (list: HTMLElement) => {
    const r = list.getBoundingClientRect();
    if (r.bottom > innerHeight - (box!.closest('[role="dialog"]') ? 12 : 104) && box!.getBoundingClientRect().top > r.height + 60) list.classList.add("up");
    if (r.left < Math.max(8, box!.closest('[role="dialog"], main')?.getBoundingClientRect().left ?? 0)) list.classList.add("start");
  };
  const move = (e: KeyboardEvent) => {
    const all = [...box!.querySelectorAll<HTMLElement>("[role=menuitem]")], i = all.indexOf(document.activeElement as HTMLElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") (e.preventDefault(), all.at((i + (e.key === "ArrowDown" ? 1 : -1) + all.length) % all.length)?.focus());
    else if (e.key === "Escape") (e.preventDefault(), e.stopPropagation(), (open = false), box!.querySelector<HTMLElement>("button")?.focus());
  };
</script>

<svelte:window onpointerdown={(e) => open && !box?.contains(e.target as Node) && (open = false)} />
<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="m" bind:this={box} onkeydown={(e) => open && move(e)}>
  <button type="button" class={cls} aria-haspopup="menu" aria-expanded={open} aria-label={label} title={label} onclick={() => (open = !open)}>{@render children()}</button>
  {#if open}
    <div class={["list", up && "up"]} role="menu" use:fit>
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
    padding: 6px;
    border-radius: 18px;
    background: var(--surface);
    box-shadow: var(--shadow-lg), inset 0 0 0 1px var(--hl);
    animation: popin 0.18s var(--ease) both;
  }
  .list:global(.start) {
    right: auto;
    left: 0;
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
    white-space: nowrap;
  }
  .list button:is(:hover, :focus-visible) {
    background: var(--tint-ink);
    outline: 0;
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
