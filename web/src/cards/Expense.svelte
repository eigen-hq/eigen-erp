<script lang="ts">
  // A bill that needs a look: the paper, and what about it is off.
  import { data, day, t, type CardProps } from "@cell/app";
  import { api, exact, iban } from "../lib.ts";
  import Facts from "../parts/Facts.svelte";
  import Slip from "../parts/Slip.svelte";
  import Told from "../parts/Told.svelte";
  import Side from "./Side.svelte";
  let { p, input }: CardProps = $props();
  const d = data(() => api.getExpense({ id: input.id }), ["expense"]);
  const e = $derived(d.value);
</script>

{#if e}
  <Side href="/expenses/{e.id}" label={t("Ganz ansehen und ändern", "See it all and change it")}>
    {#snippet picture()}{#if !e.pages.length && e.doc.gross}<Told {e} />{:else}<Slip pages={e.pages} small name={e.name} />{/if}{/snippet}
    <p class="t-num">{exact(e.gross)}</p>
    <Facts rows={[!!e.name && [t("Von", "From"), e.name], !!e.doc.text && [t("Für", "For"), e.doc.text], !!e.day && [t("Vom", "Dated"), day(e.day)], !!e.due && [t("Fällig", "Due"), day(e.due)], !!e.number && [t("Nummer", "Number"), e.number], !!e.doc.iban && [t("Konto", "Account"), iban(e.doc.iban)]]} />
    <!-- Whoever laid the card down: what was noticed stands on it, in our words. -->
    {#each e.findings.filter((f) => f.stop && !f.fine && f.says !== p.why) as f (f.code)}<p>{f.says}</p>{/each}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}
