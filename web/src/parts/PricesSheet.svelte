<script lang="ts">
  // All prices up or down at once. What comes out is shown before it counts.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact, plural, type Out } from "../lib.ts";
  import Num from "./Num.svelte";
  let { onclose }: { onclose: () => void } = $props();
  let percent = $state<number | undefined>(3), to = $state(0), once = $state(false), rest = $state(0), out = $state.raw<Out<"raisePrices">["prices"]>([]);
  const doing = new Doing();
  let n = 0;
  $effect(() => {
    const mine = ++n, ask = { percent: percent ?? 0, to: to || undefined, once, look: true };
    if (!ask.percent) return void ((out = []), (rest = 0));
    api.raisePrices(ask).then((r) => mine === n && ((out = r.prices), (rest = r.once ?? 0)), () => mine === n && (out = [])); // a number half typed is no fault
  });
  const save = () =>
    doing.do(async () => {
      const r = await api.raisePrices({ percent: percent ?? 0, to: to || undefined, once });
      onclose();
      tell(t(`${plural(r.prices.length, ["Preis ist", "Preise sind"], ["", ""])} geändert.`, `${plural(r.prices.length, ["", ""], ["price", "prices"])} changed.`), { undo: true });
    }, true);
</script>

<Sheet title={t("Alle Preise anpassen", "Adjust all prices")} {onclose}>
  <div class="stack">
    <div class="field"><span>{t("Um wie viel Prozent?", "By how many per cent?")}</span><Num digits={1} value={percent} change={(v) => (percent = v)} label={t("Um wie viel Prozent?", "By how many per cent?")} /><small class="mute">{t("Mit Minus davor werden sie niedriger.", "With a minus in front they go down.")}</small></div>
    <div class="field"><span>{t("Runden", "Round")}</span><div class="seg" role="radiogroup" aria-label={t("Runden", "Round")}>{#each [[0, t("Gar nicht", "Not at all")], [0.5, t("auf 50 Cent", "to 50 cents")], [1, t("auf 1 €", "to €1")], [5, t("auf 5 €", "to €5")]] as [number, string][] as x (x[0])}<button type="button" role="radio" aria-checked={to === x[0]} onclick={() => (to = x[0])}>{x[1]}</button>{/each}</div></div>
    {#if rest || once}<label class="check"><input type="checkbox" bind:checked={once} /><span>{t("Auch Preise, die erst auf einem Papier standen", "Also prices that stood on one paper only")}{#if rest}<small class="mute">{t(`${plural(rest, ["Preis bleibt", "Preise bleiben"], ["", ""])} sonst, wie ${rest === 1 ? "er ist" : "sie sind"}.`, `Otherwise ${plural(rest, ["", ""], ["price stays", "prices stay"])} as ${rest === 1 ? "it is" : "they are"}.`)}</small>{/if}</span></label>{/if}
    {#if out.length}
      <ul>{#each out as p (p.title + p.unit)}<li><span class="cut">{p.title}</span><s>{exact(p.was)}</s><b>{exact(p.price)}</b></li>{/each}</ul>
    {:else if percent}<p class="mute">{t("Dabei ändert sich kein Preis.", "No price changes with this.")}</p>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}<button class="b p" disabled={doing.now || !out.length} onclick={save}>{t(`${plural(out.length, ["Preis", "Preise"], ["", ""])} ändern`, `Change ${plural(out.length, ["", ""], ["price", "prices"])}`)}</button><button class="b" onclick={onclose}>{t("Doch nicht", "Never mind")}</button>{/snippet}
</Sheet>

<style>
  .check {
    display: flex;
    align-items: start;
    gap: 10px;
    cursor: pointer;
  }
  .check input {
    flex: none;
    width: 18px;
    height: 18px;
    margin-top: 2px;
    accent-color: var(--ink);
  }
  .check small {
    display: block;
  }
  ul {
    display: grid;
    max-height: 40vh;
    padding: 6px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    overflow-y: auto;
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto 7em;
    gap: 16px;
    padding: 8px 0;
    font-size: var(--t-sm);
  }
  s {
    color: var(--mute);
  }
  b {
    font-weight: 500;
    text-align: right;
  }
</style>
