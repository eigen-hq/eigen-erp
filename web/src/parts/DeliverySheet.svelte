<script lang="ts">
  // A delivery note: what is handed over, and how much of it.
  import { Doing, fileURL, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, one, today, units, type Sheet as Written } from "../lib.ts";
  import Num from "./Num.svelte";
  let { id, doc, agreed = [], onclose }: { id: number; doc: Written; /** The optional lines the customer took. */ agreed?: number[]; onclose: () => void } = $props();
  const staying = ["hour", "day", "month", "year", "km", "person"]; // work is not carried in through the door
  // svelte-ignore state_referenced_locally
  const all = doc.lines.map((l, i) => ({ no: i + 1, title: l.title, unit: l.unit ?? "piece", qty: l.qty ?? 1, optional: !!l.optional })).filter((l) => !l.optional || agreed.includes(l.no));
  const goods = all.filter((l) => !staying.includes(l.unit));
  let picked = $state((goods.length ? goods : all).map((l) => l.no)), day = $state(today());
  let qty = $state<Record<number, number>>(Object.fromEntries(all.map((l) => [l.no, l.qty])));
  let file = $state<number>();
  const unit = (k: string, n: number) => (n === 1 ? one(k) : t(units.find((u) => u[0] === k)?.[1] ?? "", units.find((u) => u[0] === k)?.[2] ?? ""));
  const doing = new Doing();
  const write = () =>
    doing.do(async () => {
      const v = await api.writeDelivery({ id, day, lines: all.filter((l) => picked.includes(l.no)).map((l) => ({ no: l.no, qty: qty[l.no] })) });
      file = v.letters.at(-1)!.file;
    }, true);
</script>

<Sheet title={file ? t("Der Lieferschein ist fertig", "The delivery note is ready") : t("Lieferschein schreiben", "Write a delivery note")} {onclose}>
  {#if file}
    <p class="t2">{t("Zum Ausdrucken und Unterschreiben, ohne Preise. Er liegt auch hier beim Papier.", "To print and have signed, without prices. It is kept here with the paper too.")}</p>
  {:else}
    <form id="note" class="stack" onsubmit={(e) => (e.preventDefault(), void write())}>
      <p class="t2">{t("Was kommt mit? Preise stehen nicht darauf.", "What comes along? There are no prices on it.")}</p>
      <div class="list">
        {#each all as l (l.no)}
          <div class="line">
            <label><input type="checkbox" value={l.no} bind:group={picked} /><span>{l.title}</span></label>
            {#if l.unit !== "flat"}<span class="qty"><Num class="in" label={t(`Menge: ${l.title}`, `Quantity: ${l.title}`)} value={qty[l.no]} change={(n) => (qty[l.no] = n ?? l.qty)} /><small>{unit(l.unit, qty[l.no]!)}</small></span>{/if}
          </div>
        {/each}
      </div>
      <label class="field day"><span>{t("Tag der Lieferung", "Day of delivery")}</span><input type="date" bind:value={day} required /></label>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </form>
  {/if}
  {#snippet foot()}
    {#if file}<a class="b p l" href={fileURL(file)} target="_blank" rel="noopener"><Icon name="files" size={14} />{t("PDF öffnen", "Open the PDF")}</a><button class="b l" onclick={onclose}>{t("Fertig", "Done")}</button>
    {:else}<button class="b p l" form="note" disabled={doing.now || !picked.length}>{t("Schreiben", "Write it")}</button>{/if}
  {/snippet}
</Sheet>

<style>
  .list {
    display: grid;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    border-bottom: 1px solid var(--hl);
  }
  label:not(.field) {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 12px;
    min-width: 0;
    min-height: 44px;
    cursor: pointer;
  }
  input[type="checkbox"] {
    flex: none;
    width: 18px;
    height: 18px;
    accent-color: var(--ink);
  }
  .qty {
    display: grid;
    grid-template-columns: 84px 56px;
    align-items: center;
    gap: 8px;
  }
  small {
    color: var(--mute);
  }
  .day {
    max-width: 220px;
  }
</style>
