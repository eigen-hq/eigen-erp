<script lang="ts">
  // What a project is about: for whom, how it is billed and how much was planned.
  import { Doing, go, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type In, type Out } from "../lib.ts";
  import Num from "./Num.svelte";
  import Switch from "./Switch.svelte";
  import Who from "./Who.svelte";
  let { project: p, who = "", rate, onclose }: { project?: Out<"getProject">["project"]; who?: string; /** What an hour costs when nothing else is said. */ rate?: number; onclose: () => void } = $props();
  type Change = In<"saveProject">["change"];
  // svelte-ignore state_referenced_locally
  let c = $state<Change>(p ? { name: p.name, about: p.about, billing: p.billing, rate: p.rate, price: p.price, minutes: p.minutes, activities: p.activities, due: p.due, sheet: p.sheet ?? "", passOn: p.passOn, markup: p.markup } : { name: "", billing: "hours" });
  // svelte-ignore state_referenced_locally
  let shown = $state(who);
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const d = await api.saveProject({ id: p?.id, change: $state.snapshot(c) });
      onclose();
      if (!p) await go("/projects/" + d.project.id);
    }, true);
</script>

<Sheet title={p ? t("Projekt ändern", "Change the project") : t("Neues Projekt", "New project")} {onclose}>
  <form id="project" class="stack" onsubmit={(e) => (e.preventDefault(), void save())}>
    <label class="field"><span>{t("Name", "Name")}</span><input bind:value={c.name} placeholder={t("Küche Familie Kaya", "Kitchen for the Kayas")} required /></label>
    <div class="field"><span>{t("Für wen", "For whom")}</span><Who class="in" value={shown} picked={c.partner ?? p?.partner} placeholder={t("Leer lassen, wenn es für euch selbst ist", "Leave empty when it is for yourselves")} pick={async (x) => ((c.partner = x.partner || undefined), (c.customer = x.partner ? undefined : x.customer), (shown = x.customer?.name ?? (await api.getPartner({ id: x.partner })).partner.name))} /></div>
    <label class="field"><span>{t("Worum geht es?", "What is it about?")}</span><textarea rows="2" bind:value={c.about}></textarea></label>
    <div class="field"><span>{t("Abgerechnet wird", "It is billed")}</span>
      <div class="seg" role="radiogroup" aria-label={t("Abgerechnet wird", "It is billed")}>
        {#each [["hours", t("nach Stunden", "by the hour")], ["fixed", t("zum Festpreis", "at a fixed price")], ["none", t("gar nicht", "not at all")]] as x (x[0])}<button type="button" role="radio" aria-checked={c.billing === x[0]} onclick={() => (c.billing = x[0])}>{x[1]}</button>{/each}
      </div>
    </div>
    <div class="three">
      {#if c.billing === "hours"}<div class="field"><span>{t("Eine Stunde kostet", "An hour costs")}</span><Num money label={t("Eine Stunde kostet", "An hour costs")} value={c.rate || undefined} placeholder={rate ? String(rate) : ""} change={(n) => (c.rate = n ?? 0)} /></div>
      {:else if c.billing === "fixed"}<div class="field"><span>{t("Festpreis ohne Steuer", "Fixed price without tax")}</span><Num money label={t("Festpreis ohne Steuer", "Fixed price without tax")} value={c.price || undefined} change={(n) => (c.price = n ?? 0)} /></div>{/if}
      <div class="field"><span>{t("Geplante Stunden", "Planned hours")}</span><Num label={t("Geplante Stunden", "Planned hours")} value={c.minutes ? c.minutes / 60 : undefined} change={(n) => (c.minutes = Math.round((n ?? 0) * 60))} /></div>
      <label class="field"><span>{t("Fertig bis", "Done by")}</span><input type="date" value={c.due ?? ""} onchange={(e) => (c.due = e.currentTarget.value)} /></label>
    </div>
    <label class="field"><span>{t("Arbeiten, mit Komma getrennt", "Kinds of work, separated by commas")}</span><input value={(c.activities ?? []).join(", ")} placeholder={t("Planung, Werkstatt, Montage", "Planning, workshop, fitting")} onchange={(e) => (c.activities = e.currentTarget.value.split(",").map((x) => x.trim()).filter(Boolean))} /></label>
    {#if c.billing === "hours" && (shown || c.partner || p?.partner)}
      <div class="field"><span>{t("Mit der Rechnung geht ein Stundennachweis", "A timesheet goes with the invoice")}</span><div class="seg" role="radiogroup" aria-label={t("Mit der Rechnung geht ein Stundennachweis", "A timesheet goes with the invoice")}>{#each [["", t("Nein", "No")], ["days", t("Ja", "Yes")], ["names", t("Mit Namen", "With names")]] as x (x[0])}<button type="button" role="radio" aria-checked={(c.sheet ?? "") === x[0]} onclick={() => (c.sheet = x[0])}>{x[1]}</button>{/each}</div></div>
      <Switch on={!!c.passOn} change={(on) => (c.passOn = on)} label={t("Einkäufe weiterberechnen", "Bill purchases on")} hint={t("Was für das Projekt gekauft wird, kommt mit auf die Rechnung.", "What is bought for the project goes on the invoice too.")} />
      {#if c.passOn}<div class="field"><span>{t("Aufschlag darauf in Prozent", "Markup on it in per cent")}</span><Num digits={1} label={t("Aufschlag darauf in Prozent", "Markup on it in per cent")} value={c.markup || undefined} placeholder="0" change={(n) => (c.markup = Math.max(0, n ?? 0))} /></div>{/if}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p" form="project" disabled={doing.now || !c.name?.trim()}>{p ? t("Speichern", "Save") : t("Anlegen", "Create")}</button><button class="b" onclick={onclose}>{t("Doch nicht", "Never mind")}</button>{/snippet}
</Sheet>

<style>
  .three {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
    gap: 12px;
  }
</style>
