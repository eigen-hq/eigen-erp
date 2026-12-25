<script lang="ts">
  // What is behind one kind of cost in a year: to whom it went, and every paper.
  import { data, shortDay, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact, pageOf, plural } from "../lib.ts";
  import Bars from "./Bars.svelte";
  let { year, category, onclose }: { year: number; category: string; onclose: () => void } = $props();
  const read = data(() => api.listSpending({ year, category }), ["expense", "entry", "lost_paper"]);
  const s = $derived(read.value);
</script>

<Sheet title={s ? `${s.name} ${year}` : String(year)} {onclose}>
  {#if read.fault && !s}<Fault fault={read.fault} again={read.again} />
  {:else if !s}<div class="wait" style:height="240px"></div>
  {:else}
    <p class="t-num">{exact(s.sum)}</p>
    {#if s.by.length > 1}<p class="ct">{s.by.length > 8 ? t("An wen das meiste ging", "To whom most of it went") : t("An wen es ging", "To whom it went")}</p><Bars costs={s.by.filter((b) => b.sum > 0).slice(0, 8).map((b) => ({ category: b.name, name: b.name, sum: b.sum }))} />{/if}
    <p class="ct">{s.items.length >= 500 ? t("Die neuesten 500 Belege und Buchungen", "The newest 500 papers and movements") : plural(s.items.length, ["Beleg oder Buchung", "Belege und Buchungen"], ["paper or movement", "papers and movements"])}</p>
    <div class="rows">
      {#each s.items as i (i.ref)}<a class="row" href={pageOf(i.ref)} onclick={onclose}><span class="mute small d">{shortDay(i.day)}</span><span class="mid cut">{i.name}</span><b>{exact(i.sum)}</b></a>{/each}
    </div>
  {/if}
</Sheet>

<style>
  .ct {
    margin: 22px 0 8px;
  }
  .d {
    flex: none;
    width: 64px;
  }
  b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
</style>
