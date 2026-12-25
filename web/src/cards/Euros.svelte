<script lang="ts">
  // Someone paid in another currency, and nobody but them knows what it cost:
  // the paper, what it is about, and the sum in euros to put right.
  import { data, day, t, type CardProps } from "@cell/app";
  import { api, inCoin } from "../lib.ts";
  import Facts from "../parts/Facts.svelte";
  import Num from "../parts/Num.svelte";
  import Slip from "../parts/Slip.svelte";
  import Told from "../parts/Told.svelte";
  import Side from "./Side.svelte";
  let { input, change, done }: CardProps = $props();
  const d = data(() => api.getExpense({ id: input.id }), ["expense"]);
  const e = $derived(d.value);
</script>

{#if e}
  <Side href="/expenses/{e.id}" label={t("Ganz ansehen", "See it all")}>
    {#snippet picture()}{#if !e.pages.length && e.doc.gross}<Told {e} />{:else}<Slip pages={e.pages} small name={e.name} />{/if}{/snippet}
    <p class="t-num">{inCoin(e.doc.foreign?.gross ?? e.gross, e.doc.currency)}</p>
    <Facts rows={[!!e.name && [t("Von", "From"), e.name], !!e.doc.text && [t("Für", "For"), e.doc.text], !!e.day && [t("Vom", "Dated"), day(e.day)], !!e.payer && [t("Bezahlt von", "Paid by"), e.payer]]} />
    {#if !done}<div class="field"><span>{t("In Euro", "In euros")}</span><Num money value={input.change?.euros || undefined} change={(v) => change({ change: { ...input.change, euros: v ?? 0 } })} label={t("In Euro", "In euros")} /></div>{/if}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}
