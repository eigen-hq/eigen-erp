<script lang="ts">
  // One bill for more than one thing, or with more than one tax: its parts. The first one always has what is
  // left of the sum, so they never add up to something else.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
  import { inCoin, type Expense, type Out } from "../lib.ts";
  import Num from "./Num.svelte";
  type Split = Expense["doc"]["splits"][number];
  let { splits, currency = "EUR", kinds, taxes, start = false, change, single }: { splits: Split[]; currency?: string; kinds: Out<"listCategories">["categories"]; taxes: [string, string][]; /** With an empty second part to fill in. */ start?: boolean; change: (s: Split[]) => void; /** It is one thing after all. */ single: () => void } = $props();
  const sum = (s: Split) => (s.net ?? 0) + (s.vat ?? 0);
  const whole = $derived(splits.reduce((a, s) => a + sum(s), 0));
  /** A part that has no sum yet is only here. */
  const another = (): Split => ({ tax: "7", category: splits[0]?.category });
  // svelte-ignore state_referenced_locally
  let fresh = $state<Split | undefined>(start ? another() : undefined);
  const rows = $derived(fresh ? [...splits, fresh] : splits);
  /** Only what a person said goes out; net and tax are worked out where the books are. */
  const send = (l: Split[]) => change(l.map(({ net, vat, ...s }, i) => (i ? { ...s, gross: s.gross ?? sum({ net, vat, ...s }) } : s)));
  function set(i: number, x: Partial<Split>) {
    if (i === splits.length) {
      const now = { ...fresh!, ...x };
      if (!now.gross) return void (fresh = now);
      fresh = undefined;
      return send([...splits, now]);
    }
    send(splits.map((s, n) => (n === i ? { ...s, ...x } : s)));
  }
  function drop(i: number) {
    if (rows.length < 3) single();
    if (i === splits.length) fresh = undefined;
    else send(splits.filter((_, n) => n !== i));
  }
  /** What part i can have at most, without leaving the first one with nothing. */
  const room = (i: number) => whole - splits.reduce((a, s, k) => (k && k !== i ? a + sum(s) : a), 0);
  let over = $state(-1);
  function amount(i: number, v: number | undefined) {
    if (!v || v < 0) return;
    over = v < room(i) - 0.004 ? -1 : i;
    if (over < 0) set(i, { gross: v });
  }
  const first = (x: HTMLElement) => x.querySelector("select")?.focus();
</script>

<fieldset>
  <legend>{t("Aufgeteilt", "In parts")}</legend>
  {#each rows as s, i (i)}
    <div class="part" {@attach i === splits.length && first}>
      <select class="in" aria-label={t(`Art von Teil ${i + 1}`, `Kind of part ${i + 1}`)} value={s.category || "other"} onchange={(x) => set(i, { category: x.currentTarget.value })}>{#each kinds as c (c.key)}<option value={c.key}>{c.name}</option>{/each}</select>
      <select class="in" aria-label={t(`Steuer in Teil ${i + 1}`, `Tax in part ${i + 1}`)} value={s.tax || "none"} onchange={(x) => set(i, { tax: x.currentTarget.value as Split["tax"] })}>{#each taxes as x (x[0])}<option value={x[0]}>{x[1]}</option>{/each}</select>
      {#if i}<Num class="in" money late value={s.gross ?? (sum(s) || undefined)} label={t(`Betrag von Teil ${i + 1}`, `Amount of part ${i + 1}`)} change={(v) => amount(i, v)} />
        <button type="button" class="b q sm round" aria-label={t(`Teil ${i + 1} entfernen`, `Remove part ${i + 1}`)} onclick={() => drop(i)}><Icon name="x" size={14} /></button>
        {#if over === i}<p role="alert">{t(`So viel ist nicht übrig. Unter ${inCoin(room(i), currency)} passt es.`, `There is not that much left. Anything below ${inCoin(room(i), currency)} fits.`)}</p>{/if}
      {:else}<span class="rest">{inCoin(whole - splits.slice(1).reduce((a, x) => a + sum(x), 0), currency)}</span>{/if}
    </div>
  {/each}
  {#if !fresh}<button type="button" class="b q sm more" onclick={() => (fresh = another())}><Icon name="plus" size={14} />{t("Noch ein Teil", "One more part")}</button>{/if}
</fieldset>

<style>
  fieldset {
    container-type: inline-size;
    display: grid;
    gap: 8px;
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    margin-bottom: 6px;
    padding: 0;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .part {
    display: grid;
    grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) 6.5em 32px;
    gap: 8px;
    align-items: center;
  }
  .part :global(.num),
  .rest {
    text-align: right;
  }
  .rest {
    padding-right: 13px;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  p {
    grid-column: 1 / -1;
    margin: 0;
    font-size: var(--t-sm);
  }
  .more {
    justify-self: start;
  }
  @container (max-width: 30rem) {
    .part {
      grid-template-columns: minmax(0, 1fr) 6.5em 32px;
    }
    .part > select:first-child {
      grid-column: 1 / -1;
    }
    .part + .part {
      padding-top: 8px;
      border-top: 1px solid var(--hl);
    }
  }
</style>
