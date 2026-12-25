<script lang="ts">
  // A sum with its currency: euros nearly always, another one is one pick away.
  import { t } from "@cell/app";
  import { coins } from "../lib.ts";
  import Num from "./Num.svelte";
  let { value, currency = "EUR", change, coin, label }: { value: number | undefined; currency?: string; change: (n: number | undefined) => void; coin: (c: string) => void; label: string } = $props();
</script>

<div class="sum">
  <Num money {value} {change} {label} />
  <select aria-label={t("Währung", "Currency")} value={currency} onchange={(x) => coin(x.currentTarget.value)}>{#each coins.includes(currency) ? coins : [currency, ...coins] as c (c)}<option value={c}>{c}</option>{/each}</select>
</div>

<style>
  .sum {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 6px;
  }
  .sum select {
    width: auto;
    padding-inline: 10px 6px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
</style>
