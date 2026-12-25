<script lang="ts">
  // A yes on the phone to a quote that leaves something to choose: what do they take?
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact, type Sheet as Written } from "../lib.ts";
  let { id, doc, onclose }: { id: number; doc: Written; onclose: () => void } = $props();
  const extras = $derived(doc.lines.map((l, i) => ({ ...l, no: i + 1 })).filter((l) => l.optional));
  let chosen = $state<number[]>([]);
  const doing = new Doing();
  const say = () =>
    doing.do(async () => {
      await api.answerQuote({ id, yes: true, chosen });
      onclose();
      tell(t("Glückwunsch! Der Auftrag gehört euch.", "Congratulations! The job is yours."), { undo: true });
    }, true);
</script>

<Sheet title={t("Was nimmt der Kunde dazu?", "What else do they take?")} {onclose}>
  <form id="yes" class="stack" onsubmit={(e) => (e.preventDefault(), void say())}>
    <p class="t2">{t("Das stand auf dem Angebot zur Wahl. Was du ankreuzt, zählt zum Auftrag und kommt später auf die Rechnung.", "The quote left this open. What you tick is part of the order and goes on the invoice later.")}</p>
    <div class="list">
      {#each extras as l (l.no)}
        <label class="opt"><input type="checkbox" value={l.no} bind:group={chosen} /><span>{l.title}</span><b>{exact(Math.round((l.qty ?? 1) * (l.price ?? 0) * (100 - (l.discount ?? 0))) / 100)}</b></label>
      {/each}
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form="yes" disabled={doing.now}>{chosen.length ? t("Auftrag festhalten", "Note the order") : t("Ohne Extras festhalten", "Note it without extras")}</button><span class="mute small">{t("Preise ohne Steuer", "Prices without tax")}</span>{/snippet}
</Sheet>

<style>
  .list {
    display: grid;
  }
  .opt {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    min-height: 44px;
    border-bottom: 1px solid var(--hl);
    cursor: pointer;
  }
  .opt:last-child {
    border: 0;
  }
  .opt b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  input {
    width: 18px;
    height: 18px;
    accent-color: var(--ink);
  }
</style>
