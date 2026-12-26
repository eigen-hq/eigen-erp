<script lang="ts">
  // What is billed again and again: for whom, what, how often, from when.
  import { Doing, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Mark from "@cell/app/Mark.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, plus, reads, today, units, type Contract, type In } from "../lib.ts";
  import Num from "./Num.svelte";
  import Switch from "./Switch.svelte";
  import Who from "./Who.svelte";
  let { c, onclose }: { c?: Contract; onclose: () => void } = $props();
  type Change = In<"saveContract">["change"];
  const first = plus(today().slice(0, 8) + "28", 4).slice(0, 8) + "01"; // the first of next month
  type Line = NonNullable<Change["lines"]>[number];
  const blank = { title: "", qty: 1, unit: "flat", price: 0 } as Line;
  // The first line is what a sentence speaks of; what else is billed with it stands below.
  // svelte-ignore state_referenced_locally
  const was = c?.lines[0] ?? blank;
  // svelte-ignore state_referenced_locally
  const f = $state({ who: c?.who ?? "", title: was.title ?? "", qty: was.qty ?? 1, unit: was.unit || "flat", price: was.price ?? 0, months: c?.months ?? 1, next: c?.next ?? first, until: c?.until ?? "", ahead: c?.ahead ?? true });
  // svelte-ignore state_referenced_locally
  let more = $state<Line[]>(c?.lines.slice(1) ?? []);
  // svelte-ignore state_referenced_locally
  const said = new Said(f, reads("contract", c ? `contract/${c.id}` : ""), { fresh: !c });
  let known = $state<{ name: string; id: number }>(); // whom they picked from the list
  const often: [number, string][] = [
    [1, t("jeden Monat", "every month")],
    [3, t("jedes Vierteljahr", "every quarter")],
    [6, t("jedes halbe Jahr", "every half year")],
    [12, t("jedes Jahr", "every year")],
  ];
  const lines = $derived<Line[]>([{ ...was, title: f.title, qty: f.qty, unit: f.unit, price: f.price } as Line, ...more]);
  const sum = $derived(lines.reduce((s, l) => s + (l.price ?? 0) * (l.qty ?? 1), 0));
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form))) return;
      const whom = f.who === c?.who ? {} : known?.name === f.who ? { partner: known.id } : { customer: { name: f.who } };
      const { months, next, until, ahead } = f;
      await api.saveContract({ id: c?.id, change: { name: c?.name || f.title, months, next, until, ahead, lines: $state.snapshot(lines), ...whom } as Change });
      onclose();
    }, true);
  const end = () => doing.do(async () => (await api.saveContract({ id: c!.id, change: { state: "ended" } }), onclose(), tell(t("Der Vertrag ist beendet.", "The contract has ended."), { undo: true })), true);
</script>

{#snippet line(l: { title?: string; qty?: number; unit?: string; price?: number }, drop?: () => void)}
  <div class="ln">
    <input aria-label={t("Leistung", "Service")} bind:value={l.title} placeholder={t("Wartung Türen und Möbel", "Maintenance of doors and furniture")} required />
    <Num label={t("Menge", "Quantity")} value={l.qty} change={(n) => (l.qty = n ?? 1)} />
    <select aria-label={t("Einheit", "Unit")} value={l.unit || "flat"} onchange={(e) => (l.unit = e.currentTarget.value)}>{#each units as u (u[0])}<option value={u[0]}>{t(u[1], u[2])}</option>{/each}</select>
    <Num money required label={t("Preis", "Price")} value={l.price || undefined} change={(n) => (l.price = n ?? 0)} />
    {#if drop}<button type="button" class="b q round sm" aria-label={t("Zeile entfernen", "Remove the line")} onclick={drop}><Icon name="x" size={12} /></button>{/if}
  </div>
{/snippet}

<Sheet title={c ? c.name : t("Neue regelmäßige Rechnung", "New regular invoice")} wide {onclose}>
  <form id="contract" class="stack" novalidate onsubmit={(e) => (e.preventDefault(), void save(e.currentTarget))}>
    <Say {said} label={c ? t("Was hat sich geändert?", "What has changed?") : undefined} hint={c ? t("Ab März 130 € im Vierteljahr", "From March €130 a quarter") : t("Wartung für Café Klee, 90 € im Monat ab Januar", "Maintenance for Café Klee, €90 a month from January")} />
    <div class="field"><span>{t("Für wen", "For whom")}</span><Who class="in" required value={f.who} picked={known?.id ?? c?.partner} pick={async (x) => { const name = x.customer?.name ?? (await api.getPartner({ id: x.partner })).partner.name; known = x.partner ? { name, id: x.partner } : undefined; f.who = name; }} /></div>
    <div class="field"><span>{t("Was", "What")}</span>
      <div class="lines">
        {@render line(f)}
        {#each more as l, i (i)}{@render line(l, () => more.splice(i, 1))}{/each}
        <button type="button" class="b sm" onclick={() => more.push({ ...blank })}><Icon name="plus" size={12} />{t("Noch etwas", "One more")}</button>
      </div>
    </div>
    <div class="field"><span>{t("Wie oft", "How often")}<Mark {said} of="months" /></span><div class="seg" role="radiogroup" aria-label={t("Wie oft", "How often")}>{#each often as o (o[0])}<button type="button" role="radio" aria-checked={f.months === o[0]} onclick={() => (f.months = o[0])}>{o[1]}</button>{/each}</div></div>
    <div class="fields">
      <label class="field"><span>{t("Nächste Rechnung am", "Next invoice on")}<Mark {said} of="next" /></span><input type="date" bind:value={f.next} required /></label>
      <label class="field"><span>{t("Läuft bis (leer: unbefristet)", "Runs until (empty: open-ended)")}</span><input type="date" bind:value={f.until} /></label>
    </div>
    <Switch on={f.ahead} change={(v) => (f.ahead = v)} label={t("Im Voraus", "In advance")} hint={t("Die Rechnung gilt für die kommende Zeit, sonst für die vergangene.", "The invoice is for the time ahead, otherwise for the time that has passed.")} />
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p" form="contract" disabled={doing.now}>{c ? t("Speichern", "Save") : t("Anlegen", "Create")}</button><span class="mute small">{exact(sum)} {t("ohne Steuer", "without tax")}</span>{#if c && c.state !== "ended"}<button class="b bad end" disabled={doing.now} onclick={end}>{t("Beenden", "End it")}</button>{/if}{/snippet}
</Sheet>

<style>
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
  @media (max-width: 35em) {
    .ln {
      grid-template-columns: minmax(3.5rem, 1fr) minmax(5.5rem, 2fr) minmax(5.5rem, 2fr);
    }
    .ln input:first-child {
      grid-column: 1 / -1;
    }
  }
</style>
