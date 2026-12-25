<script lang="ts">
  // Two accounts for one payment: the one on the bill and the one the contact
  // has. Both stand there in full, with where we have them from.
  import { shortDay, t } from "@cell/app";
  import { iban, type Payable } from "../lib.ts";
  let { accounts, value, pick }: { accounts: NonNullable<Payable["accounts"]>; value?: string; pick: (iban: string) => void } = $props();
  const id = $props.id();
  const since = $derived(accounts.since ? shortDay(accounts.since) : "");
  const both = $derived([
    {
      iban: accounts.contact,
      from: t("Beim Kontakt", "With the contact"),
      note: accounts.best ? (accounts.by ? t(`${accounts.by} hat es am ${since} bestätigt.`, `${accounts.by} confirmed it on ${since}.`) : t(`Am ${since} bestätigt.`, `Confirmed on ${since}.`)) : t("Das hat noch niemand von euch bestätigt.", "Nobody of you has confirmed it yet."),
    },
    { iban: accounts.bill, from: t("Auf der Rechnung", "On the bill"), note: "" },
  ]);
</script>

<fieldset>
  <legend>{t("Geld geht an", "Money goes to")}</legend>
  {#each both as x (x.from)}
    <label class:on={value === x.iban}>
      <input type="radio" name={id} checked={value === x.iban} onchange={() => pick(x.iban)} />
      <span><small>{x.from}</small><b>{iban(x.iban)}</b>{#if x.note}<small>{x.note}</small>{/if}</span>
    </label>
  {/each}
</fieldset>

<style>
  fieldset {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 270px), 1fr));
    gap: 8px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0 0 8px;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  label {
    display: flex;
    gap: 12px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    cursor: pointer;
  }
  .on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  span {
    display: grid;
    gap: 4px;
    align-content: start;
    min-width: 0;
  }
  b {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    overflow-wrap: anywhere;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  input {
    flex: none;
    width: 18px;
    height: 18px;
    margin: 1px 0 0;
    accent-color: var(--ink);
  }
</style>
