<script lang="ts">
  // Money that did not come through the account, or a word that it is there.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, today } from "../lib.ts";
  import Num from "./Num.svelte";
  let { ref, open, out = false, onclose }: { /** document/12 or expense/7. */ ref: string; /** What is still open; 0 when only the one who paid knows. */ open: number; /** Money we paid. */ out?: boolean; onclose: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let sum = $state<number | undefined>(open || undefined), day = $state(today()), how = $state("word");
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
    <p class="t2">{how === "word" ? t("Mit dem nächsten Kontoauszug ordne ich die echte Bewegung selbst zu.", "With the next bank statement I match the real movement myself.") : t("Das geht in die Kasse und nicht über das Konto.", "This goes into the cash box and not through the account.")}</p>
    <div class="two">
      <div class="field"><span>{t("Betrag", "Amount")}</span><Num money value={sum} change={(v) => (sum = v)} label={t("Betrag", "Amount")} /></div>
      <label class="field"><span>{t("Am", "On")}</span><input type="date" bind:value={day} max={today()} /></label>
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="paid" disabled={doing.now || !sum}>{out ? t("Ist bezahlt", "It is paid") : t("Ja, ist da", "Yes, it is here")}</button>
    <button class="b l" onclick={onclose}>{t("Zurück", "Back")}</button>
  {/snippet}
</Sheet>

<style>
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
