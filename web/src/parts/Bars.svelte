<script lang="ts">
  // Kinds of cost as bars, the largest first.
  import { exact } from "../lib.ts";
  // shut: the kind with nothing behind it to open.
  let { costs, pick, shut = "wages" }: { costs: { category: string; name: string; sum: number }[]; pick?: (category: string) => void; shut?: string } = $props();
  const most = $derived(Math.max(1, ...costs.map((c) => c.sum)));
</script>

<ul class="play">
  {#each costs as c, i (c.category)}
    {@const on = pick && c.category !== shut}
    <li style:--w={c.sum / most} style:--i={i}>
      <svelte:element this={on ? "button" : "div"} class="c" role={on ? "button" : undefined} onclick={() => on && pick?.(c.category)}><span class="cut">{c.name}</span><i></i><b>{exact(c.sum)}</b></svelte:element>
    </li>
  {/each}
</ul>

<style>
  ul {
    display: grid;
    gap: 2px;
  }
  .c {
    display: grid;
    grid-template-columns: 170px minmax(0, 1fr) 92px;
    align-items: center;
    gap: 14px;
    width: 100%;
    min-height: 32px;
    padding: 0;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    text-align: left;
    font-size: var(--t-sm);
  }
  button.c:hover {
    background: var(--field);
    box-shadow: 0 0 0 6px var(--field);
  }
  i {
    width: max(3px, calc(var(--w) * 100%));
    height: 10px;
    border-radius: 2px 4px 4px 2px;
    background: var(--vizg);
    background-size: calc(100% / var(--w)) 100%;
    transform-origin: left;
  }
  :root[data-lv] i {
    animation: growx 0.6s var(--ease) backwards;
    animation-delay: calc(var(--i) * 40ms);
  }
  b {
    text-align: right;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  @container (max-width: 47.5rem) {
    .c {
      grid-template-columns: 120px minmax(0, 1fr) 84px;
      gap: 10px;
    }
  }
  /* A phone has no room for both side by side: the name in full, its bar below. */
  @container (max-width: 26.25rem) {
    .c {
      grid-template: "name sum" auto "bar bar" auto / minmax(0, 1fr) auto;
      row-gap: 6px;
      padding: 7px 0;
    }
    i {
      grid-area: bar;
      height: 6px;
    }
  }
</style>
