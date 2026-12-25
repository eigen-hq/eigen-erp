<script lang="ts" module>
  export type Block = { id: number | string; href: string; name: string; what?: string; sum: number; tone?: "" | "warn" | "maybe"; hint?: string };
  export type Lane = { key: string; label: string; sub?: string; blocks: Block[]; tone?: "" | "warn" };
</script>

<script lang="ts">
  // Papers laid out by the week their money moves: the wider a paper, the more
  // money. One sees at a glance what is late and what comes when.
  import { eur } from "../lib.ts";
  let { lanes, label }: { lanes: Lane[]; label: string } = $props();
  const total = (l: Lane) => l.blocks.reduce((s, b) => s + b.sum, 0);
  const most = $derived(Math.max(1, ...lanes.map(total)));
</script>

<div class="lanes" role="group" aria-label={label}>
  {#each lanes as l, i (l.key)}
    <section class={l.tone} aria-label={l.label} style:--i={i}>
      <header><b>{l.label}</b><span>{l.blocks.length ? eur(total(l)) : (l.sub ?? "")}</span></header>
      <div class="line">
        {#each l.blocks as b (b.id)}
          <a class="paper {b.tone ?? ''}" href={b.href} style:--w={b.sum / most} title={[b.name, b.what, b.hint].filter(Boolean).join(", ")}>
            <span class="name">{b.name}</span>
            <b>{eur(b.sum)}</b>
            {#if b.what}<small>{b.hint ?? b.what}</small>{/if}
          </a>
        {/each}
      </div>
    </section>
  {/each}
</div>

<style>
  .lanes {
    display: grid;
  }
  section {
    display: grid;
    grid-template-columns: 148px minmax(0, 1fr);
    gap: 16px;
    align-items: center;
    min-height: 44px;
    padding: 8px 0;
    border-top: 1px solid var(--hl);
  }
  section:first-child {
    border-top: 0;
  }
  header {
    display: grid;
    font-size: var(--t-sm);
  }
  header b {
    font-weight: 500;
  }
  header span {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .warn header b {
    color: var(--warn-ink);
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .paper {
    position: relative;
    display: grid;
    align-content: center;
    flex: 0 1 max(min(100%, 7.75rem), calc(var(--w) * 100% - 6px));
    min-width: 0;
    min-height: 72px;
    padding: 8px 14px;
    border-radius: 6px;
    background: light-dark(#fff, #f1f0ee);
    color: #17181c;
    box-shadow:
      0 0 0 1px #17181c14,
      0 1px 2px #0000001a,
      0 8px 18px -12px #00000059;
    transition:
      transform var(--d2) var(--ease),
      box-shadow var(--d2) var(--ease);
    overflow: hidden;
  }
  .paper:hover {
    transform: translateY(-3px) rotate(-0.4deg);
    box-shadow:
      0 0 0 1px #17181c1f,
      0 14px 26px -12px #00000073;
  }
  .paper.warn::before {
    content: "";
    position: absolute;
    inset: 0 auto 0 0;
    width: 4px;
    background: var(--warn);
  }
  .paper.maybe {
    background: none;
    color: var(--ink);
    box-shadow: none;
    border: 1.5px dashed var(--hl3);
  }
  .name,
  small {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name {
    font-size: var(--t-cap);
  }
  .paper b {
    font-variant-numeric: tabular-nums;
    letter-spacing: var(--tr-s);
  }
  small {
    color: #64676e;
    font-size: var(--t-micro);
  }
  .maybe small {
    color: var(--mute);
  }
  :root[data-lv] .paper {
    animation: growx 0.5s var(--ease) backwards;
    transform-origin: left;
    animation-delay: calc(var(--i) * 60ms);
  }
  @container (max-width: 38.75rem) {
    section {
      grid-template-columns: minmax(0, 1fr);
      gap: 8px;
      padding: 12px 0;
    }
    header {
      display: flex;
      justify-content: space-between;
    }
  }
</style>
