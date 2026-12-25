<script lang="ts">
  // Bills that name another account than the contact has: which one counts for them?
  import { data, shortDay, t, type CardProps } from "@cell/app";
  import { api, exact, iban } from "../lib.ts";
  import Facts from "../parts/Facts.svelte";
  import Which from "../parts/Which.svelte";
  let { input, change, done }: CardProps = $props();
  const d = data(() => api.listPayables(), ["expense", "payment", "transfer", "partner"]);
  const refs = $derived<string[]>((input.bills ?? []).map((id: number) => `expense/${id}`));
  const rows = $derived((d.value?.payables ?? []).filter((x) => refs.includes(x.ref)));
  const accounts = $derived(rows.find((x) => x.accounts)?.accounts);
</script>

{#if done || (d.value && !accounts)}
  {#if input.iban}<Facts rows={[[t("Konto", "Account"), iban(input.iban)]]} />{/if}
{:else if accounts}
  <Which {accounts} value={input.iban} pick={(iban) => change({ iban })} />
  <ul>
    {#each rows as r (r.ref)}<li><a class="lk" href="/{r.ref.replace('expense', 'expenses')}">{r.text}</a><span class="when">{r.due ? t(`fällig ${shortDay(r.due)}`, `due ${shortDay(r.due)}`) : ""}</span><b>{exact(r.sum)}</b></li>{/each}
  </ul>
  {#if input.prepare !== false}<p>{t("Mit deinem Ja liegt die Überweisung bereit. Abschicken tust du sie bei deiner Bank.", "With your yes the transfer is ready. You send it at your bank.")}</p>{/if}
  <p class="t2">{t("Ein neues Konto ist ein beliebter Trick von Betrügern. Ruf im Zweifel kurz an, unter einer Nummer, die du schon kennst.", "A new account is a favourite trick of fraudsters. If in doubt give them a short call, at a number you already know.")}</p>
{:else if !d.fault}<div class="wait" style:height="140px"></div>{/if}

<style>
  li {
    display: flex;
    align-items: baseline;
    gap: 14px;
    padding: 9px 0;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  .when {
    flex: 1;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  li b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
</style>
