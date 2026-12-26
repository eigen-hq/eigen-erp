<script lang="ts">
  // What a project is about: for whom, how it is billed and how much was planned.
  import { Doing, go, Said, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads, type In, type Out } from "../lib.ts";
  import Num from "./Num.svelte";
  import Switch from "./Switch.svelte";
  import Who from "./Who.svelte";
  let { project: p, who = "", rate, onclose }: { project?: Out<"getProject">["project"]; who?: string; /** What an hour costs when nothing else is said. */ rate?: number; onclose: () => void } = $props();
  type Change = In<"saveProject">["change"];
  // svelte-ignore state_referenced_locally
  const f = $state({ name: p?.name ?? "", who, about: p?.about ?? "", billing: p?.billing ?? "hours", rate: p?.rate, price: p?.price, minutes: p?.minutes, activities: p?.activities ?? [], due: p?.due ?? "", sheet: p?.sheet ?? "", passOn: p?.passOn, markup: p?.markup });
  // svelte-ignore state_referenced_locally
  const said = new Said(f, reads("project", p ? `project/${p.id}` : ""), { fresh: !p });
  let known = $state<{ name: string; id: number }>(); // whom they picked from the list
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form))) return;
      const { who: name, ...c } = $state.snapshot(f);
      const whom = name === who ? {} : known?.name === name ? { partner: known.id } : name ? { customer: { name } } : {};
      const d = await api.saveProject({ id: p?.id, change: { ...c, ...whom } as Change });
      onclose();
      if (!p) await go("/projects/" + d.project.id);
    }, true);
</script>

<Sheet title={p ? t("Projekt ändern", "Change the project") : t("Neues Projekt", "New project")} {onclose}>
  <form id="project" class="stack" novalidate onsubmit={(e) => (e.preventDefault(), void save(e.currentTarget))}>
    <Say {said} label={p ? t("Was hat sich geändert?", "What has changed?") : undefined} hint={p ? t("Jetzt 75 € die Stunde, fertig bis Ende April", "Now €75 an hour, done by the end of April") : t("Küche für Familie Kaya, Festpreis 8.000 €, fertig bis Ende März", "Kitchen for the Kaya family, fixed price €8,000, done by the end of March")} />
    <div class="fields">
      <label class="field"><span>{t("Name", "Name")}</span><input bind:value={f.name} required /></label>
      <div class="field"><span>{t("Für wen", "For whom")}</span><Who class="in" value={f.who} picked={known?.id ?? p?.partner} placeholder={t("Leer: für euch selbst", "Empty: for yourselves")} pick={async (x) => { const name = x.customer?.name ?? (await api.getPartner({ id: x.partner })).partner.name; known = x.partner ? { name, id: x.partner } : undefined; f.who = name; }} /></div>
      <label class="field all"><span>{t("Worum geht es?", "What is it about?")}</span><textarea rows="2" bind:value={f.about}></textarea></label>
      <div class="field all"><span>{t("Abgerechnet wird", "It is billed")}</span>
        <div class="seg" role="radiogroup" aria-label={t("Abgerechnet wird", "It is billed")}>
          {#each [["hours", t("nach Stunden", "by the hour")], ["fixed", t("zum Festpreis", "at a fixed price")], ["none", t("gar nicht", "not at all")]] as x (x[0])}<button type="button" role="radio" aria-checked={f.billing === x[0]} onclick={() => (f.billing = x[0]!)}>{x[1]}</button>{/each}
        </div>
      </div>
      {#if f.billing === "hours"}<div class="field"><span>{t("Eine Stunde kostet", "An hour costs")}</span><Num money label={t("Eine Stunde kostet", "An hour costs")} value={f.rate || undefined} placeholder={rate ? String(rate) : ""} change={(n) => (f.rate = n ?? 0)} /></div>
      {:else if f.billing === "fixed"}<div class="field"><span>{t("Festpreis ohne Steuer", "Fixed price without tax")}</span><Num money label={t("Festpreis ohne Steuer", "Fixed price without tax")} value={f.price || undefined} change={(n) => (f.price = n ?? 0)} /></div>{/if}
      <div class="field"><span>{t("Geplante Stunden", "Planned hours")}</span><Num label={t("Geplante Stunden", "Planned hours")} value={f.minutes ? f.minutes / 60 : undefined} change={(n) => (f.minutes = Math.round((n ?? 0) * 60))} /></div>
      <label class="field"><span>{t("Fertig bis", "Done by")}</span><input type="date" bind:value={f.due} /></label>
      <label class="field"><span>{t("Arbeiten, mit Komma getrennt", "Kinds of work, separated by commas")}</span><input value={f.activities.join(", ")} placeholder={t("Planung, Werkstatt, Montage", "Planning, workshop, fitting")} onchange={(e) => (f.activities = e.currentTarget.value.split(",").map((x) => x.trim()).filter(Boolean))} /></label>
    </div>
    {#if f.billing === "hours" && f.who}
      <div class="field"><span>{t("Mit der Rechnung geht ein Stundennachweis", "A timesheet goes with the invoice")}</span><div class="seg" role="radiogroup" aria-label={t("Mit der Rechnung geht ein Stundennachweis", "A timesheet goes with the invoice")}>{#each [["", t("Nein", "No")], ["days", t("Ja", "Yes")], ["names", t("Mit Namen", "With names")]] as x (x[0])}<button type="button" role="radio" aria-checked={f.sheet === x[0]} onclick={() => (f.sheet = x[0]!)}>{x[1]}</button>{/each}</div></div>
      <Switch on={!!f.passOn} change={(on) => (f.passOn = on)} label={t("Einkäufe weiterberechnen", "Bill purchases on")} hint={t("Was für das Projekt gekauft wird, kommt mit auf die Rechnung.", "What is bought for the project goes on the invoice too.")} />
      {#if f.passOn}<div class="field"><span>{t("Aufschlag darauf in Prozent", "Markup on it in per cent")}</span><Num digits={1} label={t("Aufschlag darauf in Prozent", "Markup on it in per cent")} value={f.markup || undefined} placeholder="0" change={(n) => (f.markup = Math.max(0, n ?? 0))} /></div>{/if}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p" form="project" disabled={doing.now}>{p ? t("Speichern", "Save") : t("Anlegen", "Create")}</button><button class="b" onclick={onclose}>{t("Doch nicht", "Never mind")}</button>{/snippet}
</Sheet>
