<script lang="ts">
  // Money that did not come through the account, or a word that it is there.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact, today } from "../lib.ts";
  import Num from "./Num.svelte";
  let { ref, open, what, out = false, onclose }: { /** document/12 or expense/7. */ ref: string; /** What it is about, by its name. */ what: string; /** What is still open; 0 when only the one who paid knows. */ open: number; /** Money we paid. */ out?: boolean; onclose: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let sum = $state<number | undefined>(open || undefined), day = $state(today()), how = $state("word");
  const left = $derived(open ? Math.round((open - (sum ?? 0)) * 100) / 100 : 0);
  const after = $derived(how === "word" ? t("Mit dem nächsten Kontoauszug ordne ich die echte Bewegung selbst zu.", "With the next bank statement I match the real movement myself.") : out ? t("Das Geld kommt aus der Kasse und nicht vom Konto.", "The money comes out of the cash box and not from the account.") : t("Das Geld kommt in die Kasse und nicht aufs Konto.", "The money goes into the cash box and not into the account."));
  const doing = new Doing();
  const go = () =>
    doing.do(async () => {
      await api.recordPayment({ ref, sum, day, how });
      tell(t("Eingetragen.", "Entered."), { undo: true });
      onclose();
    }, true);
</script>

<Sheet title={out ? t("Schon bezahlt?", "Already paid?") : t("Ist das Geld da?", "Has the money come?")} {onclose}>
  <form id="paid" onsubmit={(e) => (e.preventDefault(), void go())}>
    <div class="seg" role="radiogroup" aria-label={t("Wie", "How")}>
      <button type="button" role="radio" aria-checked={how === "word"} onclick={() => (how = "word")}>{t("Über das Konto", "Through the account")}</button>
      <button type="button" role="radio" aria-checked={how === "cash"} onclick={() => (how = "cash")}>{t("Bar", "In cash")}</button>
    </div>
    <div class="two">
      <div class="field"><span>{t("Betrag", "Amount")}</span><Num money value={sum} change={(v) => (sum = v)} label={t("Betrag", "Amount")} /></div>
      <label class="field"><span>{t("Am", "On")}</span><input type="date" bind:value={day} max={today()} /></label>
    </div>
    <!-- Below the fields, and both in one place: what is typed changes the words and moves nothing. -->
    <div class="says t2">
      <p class:off={left > 0}>{out ? t(`${what} gilt dann als bezahlt und steht nicht mehr bei dem, was zu zahlen ist.`, `${what} counts as paid then and is no longer among what is to be paid.`) : t(`${what} gilt dann als bezahlt, und ich erinnere nicht mehr daran.`, `${what} counts as paid then, and I send no more reminders.`)} {after}</p>
      <p class:off={left <= 0}>{t(`${what}: Danach sind noch ${exact(Math.max(0, left))} offen.`, `${what}: after that ${exact(Math.max(0, left))} is still open.`)} {after}</p>
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="paid" disabled={doing.now || !sum}>{out ? t("Ist bezahlt", "It is paid") : t("Ja, ist da", "Yes, it is here")}</button>
    <button class="b l" onclick={onclose}>{t("Zurück", "Back")}</button>
  {/snippet}
</Sheet>

<style>
  .says {
    display: grid;
  }
  .says p {
    grid-area: 1 / 1;
  }
  .off {
    visibility: hidden;
  }
  form {
    display: grid;
    gap: 16px;
    justify-items: start;
  }
  .two {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    width: 100%;
  }
</style>
