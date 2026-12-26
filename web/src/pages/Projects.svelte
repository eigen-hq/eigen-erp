<script lang="ts">
  // The work that is under way: a glass for each project, filling with hours.
  import { data, daysTo, day, shortDay, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { holds } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, days, hours, may, type Project } from "../lib.ts";
  import Dot from "../parts/Dot.svelte";
  import Glass from "../parts/Glass.svelte";
  import ProjectSheet from "../parts/ProjectSheet.svelte";
  const read = data(() => api.listProjects({}), ["project", "worked", "document"]);
  const all = $derived(read.value?.projects ?? []);
  const open = $derived(all.filter((p) => p.state === "open")), done = $derived(all.filter((p) => p.state !== "open"));
  // Of a fixed price the rest is due when it is done, not with every hour.
  const sum = $derived(open.filter((p) => p.billing === "hours" || (p.minutes && p.worked >= p.minutes)).reduce((s, p) => s + p.openSum, 0));
  let make = $state(false);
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
    {#if may.change}<div class="acts top"><button class="b p l" onclick={() => (make = true)}><Icon name="plus" size={14} />{t("Projekt", "Project")}</button></div>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="240px"></div>
  {:else if !all.length}<section class="card"><Empty mood="hello" title={t("Noch kein Projekt.", "No project yet.")} text={t("Ein Projekt sammelt Stunden, Belege und Rechnungen zu einem Auftrag. Aus den Stunden schreibe ich die Rechnung.", "A project collects hours, bills and invoices of one job. I write the invoice from the hours.")} /></section>
  {:else}
    <div class="glasses">
      {#each open as p (p.id)}
        {@const s = stands(p)}
        <a class="card one" href="/projects/{p.id}">
          <Glass {p} />
          <div class="mid">
            <h2 class="t-title">{p.name}</h2>
            <p class="t2 small">{p.who ?? t("Für uns selbst", "For ourselves")}</p>
            <p class="hrs"><b>{hours(p.worked)}</b>{#if p.minutes}{" "}{t("von", "of")} {hours(p.minutes)}{/if}</p>
            {#if p.openSum > 0}<p class="money">{p.billing === "fixed" ? t(`${about(p.openSum)} vom Festpreis noch offen`, `${about(p.openSum)} of the fixed price left`) : t(`${about(p.openSum)} noch nicht abgerechnet`, `${about(p.openSum)} not billed yet`)}</p>{/if}
            <Dot tone={s.tone} text={s.text} />
          </div>
        </a>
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
    display: flex;
    gap: 22px;
    align-items: center;
    transition: translate var(--d2) var(--ease);
  }
  .one:hover {
    translate: 0 -2px;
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
