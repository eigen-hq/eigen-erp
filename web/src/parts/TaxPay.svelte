<script lang="ts">
  // The money for the tax office once the return is out: how it gets there, and
  // whether it did. Who has it taken from the account has nothing to do.
  import { day, Doing, go, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, fullDay, iban, onDay, OnDay, type Out } from "../lib.ts";
  type V = Out<"getVat">;
  let { v, pay }: { v: V; pay: NonNullable<V["pay"]> } = $props();
  const doing = new Doing();
  const by = $derived(v.until ? day(v.until).replace(/,? \d{4}$/, "") : "");
  let account = $state(""), name = $state("");
  let box = $state<HTMLElement>();
  const prepare = () => doing.do(async () => (await api.preparePayments({ refs: [pay.ref!] }), await go("/expenses?pay")), true);
  const save = () =>
    doing.do(async () => {
      await api.updateCompany({ change: { tax: { office: { iban: account.trim(), name: name.trim(), debit: false } } } });
      box?.focus();
    }, true);
  const byHand = () => doing.do(async () => (await api.updateCompany({ change: { tax: { office: { debit: false } } } }), tell(t("Gut, dann überweist ihr selbst.", "Good, then you transfer it yourselves."), { undo: true }), box?.focus()), true);
  const debit = () => doing.do(async () => (await api.updateCompany({ change: { tax: { office: { debit: true } } } }), tell(t("Gut, dann ist hier nichts zu überweisen.", "Good, then there is nothing to transfer."), { undo: true })), true);
  const settled = () => doing.do(async () => (await api.settleVat({ period: v.period }), tell(t("Notiert, das ist bezahlt.", "Noted, this is paid."), { undo: true })), true);
</script>

<div class="pay" class:done={!pay.sum} tabindex="-1" bind:this={box}>
  {#if !pay.sum}<p><Icon name="check" size={14} />{t(`${OnDay(pay.paid!)} bezahlt.`, `Paid ${onDay(pay.paid!)}.`)}</p>
  {:else if !pay.iban && !pay.debit}
    <div>
      <b>{t("Welches Konto hat euer Finanzamt?", "What is your tax office's account?")}</b>
      <p>{t("Es steht auf jedem Brief vom Finanzamt. Ich brauche es nur einmal.", "It is on every letter from the tax office. I need it only once.")}</p>
    </div>
    <form onsubmit={(e) => (e.preventDefault(), save())}>
      <label class="field"><span>IBAN</span><input bind:value={account} required autocomplete="off" spellcheck="false" placeholder="DE" /></label>
      <label class="field"><span>{t("Name des Finanzamts", "Name of the tax office")}</span><input bind:value={name} autocomplete="off" placeholder={t("Finanzamt", "Tax office")} /></label>
      <div class="acts"><button class="b p" disabled={doing.now}>{t("Merken", "Keep it")}</button><button type="button" class="b" disabled={doing.now} onclick={debit}>{t("Das Finanzamt bucht selbst ab", "The tax office takes it itself")}</button></div>
    </form>
  {:else if pay.debit}
    <p><Icon name="check" size={14} />{t(`Das Finanzamt bucht ${exact(pay.sum)} um den ${by} selbst von eurem Konto ab.`, `The tax office takes ${exact(pay.sum)} from your account itself, around ${by}.`)}</p>
    <button class="lk small" disabled={doing.now} onclick={byHand}>{t("Doch selbst überweisen", "Transfer it yourselves after all")}</button>
  {:else if pay.ref}
    <div>
      <b>{t(`${exact(pay.sum)} an ${pay.name}`, `${exact(pay.sum)} to ${pay.name}`)}</b>
      <p>{#if pay.sent}{t("Ist bei der Bank. Mit dem nächsten Kontoauszug hake ich es ab.", "The bank has it. With the next statement I tick it off.")}{:else if pay.ready}{t("Die Überweisung liegt bereit. Abschicken musst du sie bei deiner Bank.", "The transfer is ready. You send it at your bank.")}{:else if pay.missed}{t(`Am ${fullDay(pay.missed)} war schon eine Überweisung dafür fertig, auf dem Kontoauszug steht sie aber nicht. Schau bei deiner Bank nach, bevor du noch einmal überweist.`, `A transfer for it was ready on ${fullDay(pay.missed)} already, but the statement does not show it. Look at your bank before you transfer it again.`)}{:else}{iban(pay.iban!)}{/if}{#if pay.sum < v.due && !v.ahead} {t(`${exact(v.due - pay.sum)} sind schon bezahlt.`, `${exact(v.due - pay.sum)} is paid already.`)}{/if}</p>
    </div>
    {#if !pay.sent}<div class="acts">{#if pay.ready}<a class="b p" href="/expenses?pay">{t("Zur Überweisung", "To the transfer")}</a>{:else}<button class="b p" disabled={doing.now} onclick={prepare}><Icon name="out" size={14} />{t("Überweisen", "Pay it")}</button>{/if}<button class="b q" disabled={doing.now} onclick={settled}>{t("Ist schon bezahlt", "It is paid already")}</button></div>{/if}
  {/if}
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
</div>

<style>
  .pay {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 20px;
    padding: 16px 20px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .pay {
    outline: none;
  }
  .pay > div:not(.acts) {
    flex: 1 1 300px;
    min-width: 0;
  }
  .done {
    padding: 0;
    background: none;
  }
  p {
    display: flex;
    align-items: baseline;
    gap: 9px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  b {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  form {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    align-items: end;
    gap: 12px;
    width: 100%;
  }
  form .acts {
    grid-column: 1 / -1;
  }
  .pay :global(input) {
    background: var(--card);
  }
  @container (max-width: 35rem) {
    form {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
