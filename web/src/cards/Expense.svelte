<script lang="ts">
  // A bill that needs a look: the paper, and what about it is off.
  import { data, day, t, type CardProps } from "@cell/app";
  import { api, exact, iban } from "../lib.ts";
  import Change from "../parts/Change.svelte";
  import Facts from "../parts/Facts.svelte";
  import Slip from "../parts/Slip.svelte";
  import Told from "../parts/Told.svelte";
  import Side from "./Side.svelte";
  let { p, input, done }: CardProps = $props();
  const d = data(() => api.getExpense({ id: input.id }), ["expense"]);
  const e = $derived(d.value);
  const twin = $derived(e?.findings.find((f) => f.code === "twin" && !f.fine)?.seen);
  const moved = $derived(e?.findings.find((f) => f.code === "new-iban" && !f.fine));
</script>

{#if e}
  <Side href="/expenses/{e.id}" label={t("Ganz ansehen und ändern", "See it all and change it")}>
    {#snippet picture()}{#if !e.pages.length && e.doc.gross}<Told {e} />{:else}<Slip pages={e.pages} small name={e.name} />{/if}{/snippet}
    {#if moved}
      <Change label={t("Geld geht an", "Money goes to")} from={iban(moved.expected ?? "")} to={iban(moved.seen ?? "")} />
      {#if !done}<p class="t2">{#if e.call}{t("Ruf dort an, unter der Nummer, die ich schon vorher kannte: ", "Call them at the number I knew before: ")}<a class="lk" href="tel:{e.call.replace(/[^+\d]/g, "")}">{e.call}</a>{:else}{t("Ruf dort an, unter einer Nummer, die du schon kennst. Beim Kontakt steht noch keine.", "Call them, at a number you already know. There is none with the contact yet.")}{/if}</p>{/if}
    {/if}
    <p class="t-num">{exact(e.gross)}</p>
    <Facts rows={[!!e.name && !e.trip && [t("Von", "From"), e.name], !!e.doc.text && [t("Für", "For"), e.doc.text], !!e.day && [t("Vom", "Dated"), day(e.day)], !!e.from && [t("Abgegeben von", "Handed in by"), e.from], !!e.due && [t("Fällig", "Due"), day(e.due)], !!e.number && [t("Nummer", "Number"), e.number], !moved && !!e.doc.iban && [t("Konto", "Account"), iban(e.doc.iban)]]} />
    <!-- Whoever laid the card down: what was noticed stands on it, in our words. -->
    {#each e.findings.filter((f) => f.stop && !f.fine && !p.why?.startsWith(f.says)) as f (f.code)}<p>{f.says}</p>{/each}
    {#if twin}<p><a class="lk" href="/{twin.replace("expense/", "expenses/")}">{t("Den anderen ansehen", "See the other one")}</a></p>{/if}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}
