<script lang="ts">
  // Asking for a part of a job before it is done: a share of it, or a sum.
  import { Doing, go, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact } from "../lib.ts";
  import Num from "./Num.svelte";
  let { quote, whole, left, usual = 0, onclose }: { quote: number; /** With tax. */ whole: number; left: number; /** The share that was agreed on. */ usual?: number; onclose: () => void } = $props();
  const shares = $derived([...new Set([usual, 30, 40, 50])].filter((s) => s > 0 && (whole * s) / 100 <= left + 0.01).sort((a, b) => a - b));
  // svelte-ignore state_referenced_locally
  let share = $state(shares.includes(usual) ? usual : (shares.findLast((s) => s <= 40) ?? 0)), sum = $state<number>();
  const doing = new Doing();
  const make = () =>
    doing.do(async () => {
      const d = await api.billQuote({ id: quote, ...(share ? { share } : { sum }) });
      onclose();
      await go("/income/" + d.id);
    }, true);
</script>

<Sheet title={t("Einen Abschlag verlangen", "Ask for a part")} {onclose}>
  <form id="part" class="stack" onsubmit={(e) => (e.preventDefault(), void make())}>
    <p class="t2">{t("Der Kunde zahlt schon jetzt einen Teil. Am Ende schreibst du die Schlussrechnung, und ich ziehe ab, was da ist.", "The customer pays a part now. At the end you write the final invoice, and I take off what has come in.")}</p>
    <div class="field"><span>{t("Wie viel vom Ganzen?", "How much of the whole?")}</span>
      <div class="seg" role="radiogroup" aria-label={t("Wie viel vom Ganzen?", "How much of the whole?")}>
        {#each shares as s (s)}<button type="button" role="radio" aria-checked={share === s} onclick={() => (share = s)}>{s} %</button>{/each}
        <button type="button" role="radio" aria-checked={!share} onclick={() => (share = 0)}>{t("Ein Betrag", "A sum")}</button>
      </div>
    </div>
    {#if share}<p class="t-num">{exact((whole * share) / 100)}<small> {t(`mit Steuer, von ${exact(whole)}`, `with tax, of ${exact(whole)}`)}</small></p>
    {:else}<div class="field"><span>{t("Betrag ohne Steuer", "Sum without tax")}</span><Num money value={sum} change={(v) => (sum = v)} label={t("Betrag ohne Steuer", "Sum without tax")} /></div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form="part" disabled={doing.now || !(share || sum)}>{t("Abschlagsrechnung schreiben", "Write the progress invoice")}</button><span class="mute small">{t("Du siehst sie, bevor sie rausgeht.", "You see it before it goes out.")}</span>{/snippet}
</Sheet>

<style>
  .t-num {
    font-size: 1.875rem;
  }
  small {
    margin-left: 8px;
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 400;
    letter-spacing: 0;
  }
</style>
