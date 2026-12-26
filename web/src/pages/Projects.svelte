<script lang="ts">
  // The work that is under way: a glass for each project, filling with hours.
  import { data, daysTo, day, Doing, shortDay, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { holds } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, days, hours, may, type Out, type Project } from "../lib.ts";
  import BillSheet from "../parts/BillSheet.svelte";
  import Dot from "../parts/Dot.svelte";
  import Glass from "../parts/Glass.svelte";
  import ProjectSheet from "../parts/ProjectSheet.svelte";
  import TimeSheet from "../parts/TimeSheet.svelte";
  const read = data(() => api.listProjects({}), ["project", "worked", "document"]);
  const all = $derived(read.value?.projects ?? []);
  const open = $derived(all.filter((p) => p.state === "open")), done = $derived(all.filter((p) => p.state !== "open"));
  // Of a fixed price the rest is due when it is done, not with every hour.
  const sum = $derived(open.filter((p) => p.billing === "hours" || (p.minutes && p.worked >= p.minutes)).reduce((s, p) => s + p.openSum, 0));
  let make = $state(false);
  // What one comes here for stands on the project itself: its hours on an invoice, or some more of them.
  let one = $state.raw<{ d: Out<"getProject">; what: "bill" | "time" }>();
  const doing = new Doing();
  const begin = (id: number, what: "bill" | "time") => doing.do(async () => void (one = { d: await api.getProject({ id }), what }));
  const shut = () => (one = undefined);
  const stands = (p: Project) => {
    const plan = p.minutes ?? 0;
    if (plan && p.worked > plan) return { text: t(`${hours(p.worked - plan)} mehr als geplant`, `${hours(p.worked - plan)} more than planned`), tone: "warn" as const };
    if (p.due && daysTo(p.due) < 0) return { text: t(`Sollte seit ${days(-daysTo(p.due)).replace("Tage", "Tagen")} fertig sein`, `Should have been done ${days(-daysTo(p.due))} ago`), tone: "warn" as const };
    if (p.due) return { text: t(`Fertig bis ${shortDay(p.due)}`, `Done by ${shortDay(p.due)}`), tone: "" as const };
    return { text: p.last ? t(`Zuletzt ${day(p.last)}`, `Last worked ${day(p.last)}`) : t("Noch nicht angefangen", "Not started yet"), tone: "mute" as const };
  };
</script>

<div class="page">
  <header class="head">
    <h1 class="headline" {@attach holds("projects/title", !!read.value)}>
      {#if !read.value}&nbsp;{:else if sum > 0}{t(`Für ${about(sum)} fehlt noch die Rechnung.`, `${about(sum)} of work is not billed yet.`)}{:else if open.length}{t("Alle Arbeit ist abgerechnet.", "All work is billed.")}{:else}{t("Hier wird aus Arbeit Geld.", "This is where work becomes money.")}{/if}
    </h1>
    {#if open.some((p) => p.openSum > 0)}<p class="lead">{t("Alle Beträge hier sind ohne Umsatzsteuer.", "All sums here are without VAT.")}</p>{/if}
    {#if may.change}<div class="acts top"><button class="b p l" onclick={() => (make = true)}><Icon name="plus" size={14} />{t("Projekt", "Project")}</button></div>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="240px"></div>
  {:else if !all.length}<section class="card"><Empty mood="hello" title={t("Noch kein Projekt.", "No project yet.")} text={t("Ein Projekt sammelt Stunden, Belege und Rechnungen zu einem Auftrag. Aus den Stunden schreibe ich die Rechnung.", "A project collects hours, bills and invoices of one job. I write the invoice from the hours.")} /></section>
  {:else}
    <div class="glasses">
      {#each open as p (p.id)}
        {@const s = stands(p)}
        <article class="card one">
          <Glass {p} />
          <div class="mid">
            <h2 class="t-title"><a href="/projects/{p.id}">{p.name}</a></h2>
            <p class="t2 small">{p.who ?? t("Für uns selbst", "For ourselves")}</p>
            <p class="hrs"><b>{hours(p.worked)}</b>{#if p.minutes}{" "}{t("von", "of")} {hours(p.minutes)}{/if}</p>
            {#if p.openSum > 0}<p class="money">{p.billing === "fixed" ? t(`${about(p.openSum)} vom Festpreis noch offen`, `${about(p.openSum)} of the fixed price left`) : t(`${about(p.openSum)} noch nicht abgerechnet`, `${about(p.openSum)} not billed yet`)}</p>{/if}
            <Dot tone={s.tone} text={s.text} />
            {#if may.change}<div class="acts">
              {#if p.openSum > 0}<button class="b sm" disabled={doing.now} aria-label="{t('Abrechnen', 'Bill it')}: {p.name}" onclick={() => begin(p.id, "bill")}>{t("Abrechnen", "Bill it")}</button>{/if}
              {#if !read.value.elsewhere}<button class="b sm" disabled={doing.now} aria-label="{t('Zeit eintragen', 'Book time')}: {p.name}" onclick={() => begin(p.id, "time")}>{t("Zeit eintragen", "Book time")}</button>{/if}
            </div>{/if}
          </div>
        </article>
      {/each}
    </div>
    <p class="key small mute"><span><i class="a"></i>{t("noch nicht abgerechnet", "not billed yet")}</span> <span><i class="bl"></i>{t("abgerechnet", "billed")}</span> <span><i class="c"></i>{t("geplant", "planned")}</span></p>
    {#if done.length}
      <details class="card"><summary>{t("Fertige Projekte", "Finished projects")} <span class="mute">{done.length}</span></summary>
        <div class="rows">{#each done as p (p.id)}<a class="row" href="/projects/{p.id}"><Icon name="todo" size={16} /><span class="mid">{p.name}<small>{p.who ?? ""}</small></span><span class="mute">{hours(p.worked)}</span><b>{about(p.billed)}</b></a>{/each}</div>
      </details>
    {/if}
  {/if}
</div>
{#if make}<ProjectSheet onclose={() => (make = false)} />{/if}
{#if one?.what === "bill"}<BillSheet d={one.d} onclose={shut} />
{:else if one}<TimeSheet project={one.d.project.id} activities={one.d.project.activities} people={[...new Set(one.d.worked.map((x) => x.person))]} onclose={shut} />{/if}

<style>
  .top {
    margin-top: 12px;
  }
  .key {
    --billed: light-dark(color-mix(in oklch, var(--vz3) 34%, #fff), color-mix(in oklch, var(--vz3) 38%, #1b2127));
  }
  .glasses {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 340px), 1fr));
    gap: 12px;
  }
  .one {
    position: relative;
    display: flex;
    gap: 22px;
    align-items: center;
    transition: translate var(--d2) var(--ease);
  }
  .one:hover {
    translate: 0 -2px;
  }
  /* All of the card opens the project, but for the buttons on it. */
  h2 a::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: inherit;
  }
  .one .acts {
    position: relative;
    z-index: 1;
    margin-top: 10px;
  }
  .one .mid {
    display: grid;
    gap: 2px;
    justify-items: start;
  }
  .hrs {
    margin-top: 10px;
    color: var(--t2);
  }
  .hrs b {
    color: var(--ink);
    font-weight: 600;
  }
  .money {
    font-size: var(--t-sm);
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 22px;
    padding: 2px 6px;
  }
  .key span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    white-space: nowrap;
  }
  .key i {
    width: 12px;
    height: 12px;
    border-radius: 3px;
  }
  .a {
    background: linear-gradient(var(--vz1), var(--vz3));
  }
  .key .bl {
    background: var(--billed);
  }
  .key .c {
    height: 0;
    border-top: 2px dashed var(--mute);
    border-radius: 0;
  }
  summary {
    cursor: pointer;
    font-weight: 500;
  }
  small {
    display: block;
    color: var(--mute);
  }
</style>
