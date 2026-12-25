<script lang="ts" module>
  /** The name of the website an address leads to, a mail address too. */
  function domain(web?: string): string | undefined {
    try {
      const d = new URL(web!.includes("://") ? web! : "https://" + web!.trim()).hostname.replace(/^www\./, "");
      return /^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/.test(d) ? d : undefined;
    } catch {
      return undefined;
    }
  }
  /** What a logo stands on: its own ground to the edge, or a plate it shows up on. */
  function ground(i: HTMLImageElement): { full: boolean; plate: string } {
    const n = 24, c = new OffscreenCanvas(n, n).getContext("2d", { willReadFrequently: true });
    if (!c) return { full: false, plate: "#fff" };
    c.drawImage(i, 0, 0, n, n);
    const p = c.getImageData(0, 0, n, n).data, edge = [0, 0, 0, 0];
    let ink = 0, light = 0;
    for (let y = 0; y < n; y++)
      for (let x = 0; x < n; x++) {
        const [r, g, b, a] = p.subarray((y * n + x) * 4) as unknown as [number, number, number, number];
        if (a > 40) ink++, (light += (0.21 * r + 0.72 * g + 0.07 * b) / 255);
        if ((!x || !y || x === n - 1 || y === n - 1) && a > 220) edge[0]! += r, edge[1]! += g, edge[2]! += b, edge[3]!++;
      }
    const [r, g, b, of] = edge as [number, number, number, number];
    if (of > 2.4 * n) return { full: true, plate: `rgb(${r / of} ${g / of} ${b / of})` }; // rounded corners take its colour
    return { full: false, plate: ink && light / ink > 0.86 ? "#1d1e21" : "#fff" };
  }
</script>

<script lang="ts">
  // Someone or some company, by their letters: a person is round, a company
  // has corners. The shade comes from the name, so it is the same everywhere.
  // A company's own logo comes over the letters when its website has a good one.
  import { onChange } from "./data.svelte.ts";
  import { initials } from "./words.ts";
  let { name, size = 32, company = false, web }: { name: string; size?: number; company?: boolean; /** The company's website or domain. */ web?: string } = $props();
  const tone = $derived([...name].reduce((a, c) => (a * 31 + c.charCodeAt(0)) % 5, 7) * 4 + 10);
  const at = $derived(domain(web));
  let on = $state.raw<{ of: string; full: boolean; plate: string }>(), tries = $state(0);
  const there = $derived(on && on.of === at ? on : undefined);
  function come(e: Event) {
    try {
      on = { of: at!, ...ground(e.currentTarget as HTMLImageElement) };
    } catch {
      on = { of: at!, full: false, plate: "#fff" };
    }
  }
  // The first time the server looks for it, and says when it is there.
  $effect(() => {
    if (at && !there) onChange(["x_logo"], (ref) => (!ref || ref === "logo/" + at) && tries++);
  });
</script>

<span class="a" class:company style:--sz="{size}px" style:--tone="{tone}%" data-i={company ? initials(name)[0] : initials(name)} aria-hidden="true"
  >{#if at}{#key at + tries}<img src="/api/logo/{at}" alt="" loading="lazy" draggable="false" class:there={!!there} class:full={there?.full} style:background-color={there?.plate} onload={come} />{/key}{/if}</span
>

<style>
  .a {
    position: relative;
    flex: none;
    display: grid;
    place-items: center;
    width: var(--sz);
    height: var(--sz);
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) var(--tone), var(--surface));
    color: var(--ink);
    font-size: calc(var(--sz) * 0.36);
    font-weight: 600;
    letter-spacing: 0;
    line-height: 1;
  }
  .company {
    border-radius: 28%;
    font-size: calc(var(--sz) * 0.44);
  }
  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    padding: 14%;
    border-radius: inherit;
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
</style>
