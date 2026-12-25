<script lang="ts">
  // Quotes and invoices as rows, by month: the latest open, older ones a
  // line with their sum.
  import { month, shortDay, t } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { called, eur, exact, plural, stands, unbroken, type Row } from "../lib.ts";
  import Dot from "./Dot.svelte";
  let { papers, who = true, open = 2 }: { papers: Row[]; /** Show the customer's name. */ who?: boolean; /** How many months stand open. */ open?: number } = $props();
  const groups = $derived([...Map.groupBy(papers, (p) => (p.state === "draft" ? "draft" : p.day.slice(0, 7)))]);
  const sum = (ps: Row[]) => ps.filter((p) => p.kind !== "quote" && p.state !== "draft").reduce((s, p) => s + p.gross, 0);
</script>

{#each groups as [m, ps], i (m)}
  <details open={i < open + (groups[0]?.[0] === "draft" ? 1 : 0)}>
    <summary><Icon name="caret" size={12} /><b>{m === "draft" ? t("Entwürfe", "Drafts") : month(m + "-15")}</b><span>{m === "draft" ? "" : [plural(ps.length, ["Papier", "Papiere"], ["paper", "papers"]), sum(ps) ? eur(sum(ps)) : ""].filter(Boolean).join(", ")}</span></summary>
    <div class="rows">
      {#each ps as p (p.id)}
        {@const s = stands(p)}
        <a class="row" href="/income/{p.id}">
          <span class="leaf {p.kind}" aria-hidden="true"></span>
          <span class="mid"><span class="cut">{who ? p.name || t("Noch ohne Kunde", "No customer yet") : p.title || called(p)}</span><small class="cut">{[who ? p.title : "", p.number || p.step ? unbroken(called(p)) : "", p.state === "draft" ? "" : shortDay(p.day)].filter(Boolean).join(", ")}</small></span>
          <span class="st"><Dot tone={s.tone} text={s.text} /></span>
          <b class="sum">{exact(p.agreed || p.gross)}</b>
        </a>
      {/each}
    </div>
  </details>
{/each}

<style>
  summary {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    cursor: pointer;
    list-style: none;
    color: var(--t2);
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary :global(svg) {
    rotate: -90deg;
    transition: rotate var(--d2) var(--ease);
  }
  details[open] > summary :global(svg) {
    rotate: 0deg;
  }
  summary span {
    margin-left: auto;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .leaf {
    flex: none;
    width: 22px;
    height: 28px;
    border-radius: 3px;
    background: light-dark(#fff, #f1f0ee) linear-gradient(#17181c55, #17181c55) 5px 7px / 8px 1.5px no-repeat;
    box-shadow:
      0 0 0 1px #17181c1f,
      0 2px 5px -2px #0000004d;
  }
  .leaf.quote {
    background: none;
    border: 1.5px dashed var(--hl3);
    box-shadow: none;
  }
  .mid {
    display: grid;
  }
  small {
    color: var(--mute);
  }
  .sum {
    min-width: 104px;
    text-align: right;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  @container (max-width: 38.75rem) {
    .row {
      flex-wrap: wrap;
      row-gap: 2px;
    }
    .mid {
      flex-basis: 50%;
    }
    small.cut {
      white-space: normal;
    }
    .st {
      order: 3;
      flex-basis: 100%;
      padding-left: 34px;
    }
  }
</style>
