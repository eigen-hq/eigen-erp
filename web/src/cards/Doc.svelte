<script lang="ts">
  // A paper that is ready to go: a look at it, and where it goes.
  import { data, t, type CardProps } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact } from "../lib.ts";
  import Assumed from "../parts/Assumed.svelte";
  import Contacts from "../parts/Contacts.svelte";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { p, input, change, done }: CardProps = $props();
  const d = data(() => api.getDocument({ id: input.id, page: true }), ["document", "partner", "setting"]);
  const mail = $derived(p.op === "sendDocument" || p.op === "sendReminder" || !p.op);
  // On a phone what was assumed stands before the paper: nobody sends what they have not seen.
  let first = $state(false);
  $effect(() => void (d.value?.guessed?.length && (first = true)));
</script>

{#if d.value}
  <Side href="/income/{input.id}" label={t("Ganz ansehen und ändern", "See it all and change it")} after={first}>
    {#snippet picture()}<Paper page={d.value!.page!} mini fold />{/snippet}
    {#if !done && p.op !== "cancelInvoice"}<Assumed d={d.value!} />{/if}
    {#if mail && p.op !== "cancelInvoice"}
      <label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? d.value.mail.to} disabled={done} onchange={(e) => change({ to: e.currentTarget.value })} /></label>
      {#if d.value.partner && !d.value.mail.to && !done}<Contacts partner={d.value.partner} picked={input.to ?? ""} pick={(to) => change({ to })} />{/if}
      <details open={!!(input.text || input.subject)}><summary>{t("Die Mail dazu", "The mail with it")}</summary>{#if input.subject}<p><b>{input.subject}</b></p>{/if}<p>{input.text || d.value.mail.text}</p></details>
      {#if d.value.takes && !done}<p class="t2"><Icon name="turn" size={14} /> {t(`Ersetzt die Rechnung ${d.value.takes.number}, die damit storniert ist.`, `Takes the place of invoice ${d.value.takes.number}, which this cancels.`)} {d.value.takes.along ? t("Der Kunde bekommt beides in einer Mail.", "The customer gets both in one mail.") : ""}</p>{/if}
    {:else if p.op === "cancelInvoice"}
      <p class="t2"><Icon name="turn" size={14} /> {t("Eine Stornorechnung hebt sie ganz auf. Beide bleiben in den Büchern.", "A cancellation takes it back in full. Both stay in the books.")}</p>
      {#if d.value.sentTo}<label class="tick"><input type="checkbox" checked={!input.quiet} disabled={done} onchange={(e) => change({ quiet: !e.currentTarget.checked })} />{t(`An ${d.value.sentTo} schicken`, `Send it to ${d.value.sentTo}`)}</label>{/if}
      <label class="tick"><input type="checkbox" checked={!!input.again} disabled={done} onchange={(e) => change({ again: e.currentTarget.checked })} />{t("Gleich neu schreiben, um etwas zu berichtigen", "Write it again at once, to correct something")}</label>
      {#if input.taxed && input.again}<p class="t2">{t("Auf der neuen steht dann die Umsatzsteuer. Prüf dort die Preise: Sie kommt obendrauf.", "The new one then carries VAT. Check the prices there: it goes on top.")}</p>{/if}
      {#if d.value.paid > 0}<p class="t2">{input.again ? t(`Die ${exact(d.value.paid)}, die schon da sind, zählen dann für die neue.`, `The ${exact(d.value.paid)} that came in count for the new one.`) : t(`Die ${exact(d.value.paid)}, die schon da sind, gehen zurück.`, `The ${exact(d.value.paid)} that came in go back.`)}</p>{/if}
    {/if}
    {#each d.value.gaps as g (g.name)}<p class="t2">{g.says}</p>{/each}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}

<style>
  .tick {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 32px;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .tick input {
    width: 18px;
    height: 18px;
    accent-color: var(--ink);
  }
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  details p {
    margin-top: 8px;
    white-space: pre-line;
    line-height: 1.55;
  }
</style>
