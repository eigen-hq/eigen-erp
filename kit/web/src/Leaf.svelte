<script lang="ts">
  // One page of a paper, or a picture, in its true proportions from the start.
  // It is loaded once it comes near, and let go when it is far away again.
  import { untrack } from "svelte";
  import { t } from "./words.ts";
  let { src, alt, width, height, base }: { src: string; alt: string; width: number; height: number; /** How wide it is at 100 %. */ base: number } = $props();
  let box = $state<HTMLElement>(), near = $state(false), shown = $state(""), ready = $state(false), failed = $state(false), tries = $state(0);

  $effect(() => {
    const seen = new IntersectionObserver((e) => (near = e.at(-1)!.isIntersecting), { root: box!.closest("[data-stage]"), rootMargin: "120% 50%" });
    seen.observe(box!);
    return () => seen.disconnect();
  });
  $effect(() => {
    void tries;
    failed = false;
    if (!near) return void ((shown = ""), (ready = false));
    if (!untrack(() => shown)) return void (shown = src);
    // A sharper one takes the place once it is all there.
    const next = new Image(), want = src;
    let on = true;
    next.src = want;
    next.decode().then(() => on && (shown = want), () => {});
    return () => ((on = false), (next.src = ""));
  });
</script>

<div class="leaf" class:ready data-leaf bind:this={box} style:--w={base} style:aspect-ratio="{width} / {height}">
  {#if failed}
    <div class="no"><p>{t("Diese Seite kam nicht an.", "This page did not arrive.")}</p><button class="b" onclick={() => ((shown = ""), tries++)}>{t("Noch einmal", "Try again")}</button></div>
  {:else if shown}<img src={shown} {alt} draggable="false" onload={() => (ready = true)} onerror={() => (failed = true)} />{/if}
</div>

<style>
  .leaf {
    position: relative;
    width: calc(var(--w) * var(--z) * 1px);
    overflow: hidden;
    border-radius: 3px;
    background: linear-gradient(100deg, oklch(0.86 0 0) 30%, oklch(0.91 0 0) 50%, oklch(0.86 0 0) 70%);
    background-size: 200% 100%;
    animation: shim 2.6s linear infinite;
    box-shadow: 0 12px 40px rgb(0 0 0 / 0.35);
  }
  .ready {
    animation: none;
  }
  img {
    display: block;
    width: 100%;
    height: 100%;
    opacity: 0;
    transition: opacity var(--d2) var(--ease);
  }
  .ready img {
    opacity: 1;
  }
  .no {
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 12px;
    height: 100%;
    padding: 16px;
    background: var(--raised);
    color: var(--ink);
    text-align: center;
  }
</style>
