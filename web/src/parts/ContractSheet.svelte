<script lang="ts">
  // What is billed again and again: for whom, what, how often, from when.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, plus, today, units, type Contract, type In } from "../lib.ts";
  import Num from "./Num.svelte";
  import Switch from "./Switch.svelte";
  import Who from "./Who.svelte";
  let { c, onclose }: { c?: Contract; onclose: () => void } = $props();
  type Change = In<"saveContract">["change"];
  const first = plus(today().slice(0, 8) + "28", 4).slice(0, 8) + "01"; // the first of next month
  // svelte-ignore state_referenced_locally
  let x = $state<Change>(c ? { name: c.name, months: c.months, next: c.next, until: c.until ?? "", ahead: c.ahead, lines: c.lines } : { name: "", months: 1, next: first, ahead: true, lines: [{ title: "", qty: 1, unit: "flat", price: 0 } as never] });
  // svelte-ignore state_referenced_locally
  let shown = $state(c?.who ?? "");
  const often: [number, string][] = [
    [1, t("jeden Monat", "every month")],
    [3, t("jedes Vierteljahr", "every quarter")],
    [6, t("jedes halbe Jahr", "every half year")],
    [12, t("jedes Jahr", "every year")],
  ];
  const lines = $derived(x.lines ?? []);
  const sum = $derived(lines.reduce((s, l) => s + (l.price ?? 0) * (l.qty ?? 1), 0));
  const doing = new Doing();
  const save = () => doing.do(async () => (await api.saveContract({ id: c?.id, change: { ...$state.snapshot(x), name: x.name || lines[0]?.title } as Change }), onclose()), true);
  const end = () => doing.do(async () => (await api.saveContract({ id: c!.id, change: { state: "ended" } }), onclose(), tell(t("Der Vertrag ist beendet.", "The contract has ended."), { undo: true })), true);
</script>

<Sheet title={c ? c.name : t("Neue regelmäßige Rechnung", "New regular invoice")} wide {onclose}>
  <form id="contract" class="stack" onsubmit={(e) => (e.preventDefault(), void save())}>
    <div class="field"><span>{t("Für wen", "For whom")}</span><Who class="in" value={shown} picked={x.partner ?? c?.partner} pick={async (p) => ((x.partner = p.partner || undefined), (x.customer = p.partner ? undefined : p.customer), (shown = p.customer?.name ?? (await api.getPartner({ id: p.partner })).partner.name))} /></div>
    <div class="field"><span>{t("Was", "What")}</span>
      <div class="lines">
        {#each lines as l, i (i)}
          <div class="ln">
            <input aria-label={t("Leistung", "Service")} bind:value={l.title} placeholder={t("Wartung Türen und Möbel", "Maintenance of doors and furniture")} required />
            <Num label={t("Menge", "Quantity")} value={l.qty} change={(n) => (l.qty = n ?? 1)} />
            <select aria-label={t("Einheit", "Unit")} value={l.unit || "flat"} onchange={(e) => (l.unit = e.currentTarget.value as never)}>{#each units as u (u[0])}<option value={u[0]}>{t(u[1], u[2])}</option>{/each}</select>
            <Num money label={t("Preis", "Price")} value={l.price || undefined} change={(n) => (l.price = n ?? 0)} />
            {#if lines.length > 1}<button type="button" class="b q round sm" aria-label={t("Zeile entfernen", "Remove the line")} onclick={() => x.lines!.splice(i, 1)}><Icon name="x" size={12} /></button>{/if}
          </div>
        {/each}
        <button type="button" class="b sm" onclick={() => x.lines!.push({ title: "", qty: 1, unit: "flat", price: 0 } as never)}><Icon name="plus" size={12} />{t("Noch etwas", "One more")}</button>
      </div>
    </div>
    <div class="field"><span>{t("Wie oft", "How often")}</span><div class="seg" role="radiogroup" aria-label={t("Wie oft", "How often")}>{#each often as o (o[0])}<button type="button" role="radio" aria-checked={x.months === o[0]} onclick={() => (x.months = o[0])}>{o[1]}</button>{/each}</div></div>
    <div class="two">
      <label class="field"><span>{t("Nächste Rechnung am", "Next invoice on")}</span><input type="date" bind:value={x.next} required /></label>
      <label class="field"><span>{t("Läuft bis (leer: unbefristet)", "Runs until (empty: open-ended)")}</span><input type="date" bind:value={x.until} /></label>
    </div>
    <Switch on={!!x.ahead} change={(v) => (x.ahead = v)} label={t("Im Voraus", "In advance")} hint={t("Die Rechnung gilt für die kommende Zeit, sonst für die vergangene.", "The invoice is for the time ahead, otherwise for the time that has passed.")} />
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p" form="contract" disabled={doing.now || !shown || !sum}>{c ? t("Speichern", "Save") : t("Anlegen", "Create")}</button><span class="mute small">{exact(sum)} {t("ohne Steuer", "without tax")}</span>{#if c && c.state !== "ended"}<button class="b bad end" disabled={doing.now} onclick={end}>{t("Beenden", "End it")}</button>{/if}{/snippet}
</Sheet>

<style>
  .two {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }
  .lines {
    display: grid;
    gap: 8px;
    justify-items: start;
  }
  .ln {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 70px 120px 110px 32px;
    gap: 6px;
    align-items: center;
    width: 100%;
  }
  .end {
    margin-left: auto;
  }
  @media (max-width: 560px) {
    .ln {
      grid-template-columns: minmax(3.5rem, 1fr) minmax(5.5rem, 2fr) minmax(5.5rem, 2fr);
    }
    .ln input:first-child {
      grid-column: 1 / -1;
    }
  }
</style>
