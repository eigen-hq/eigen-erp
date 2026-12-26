<script lang="ts">
  // One project: how full the glass is, who worked when, what is billed and
  // what is not. From here the invoice is one step.
  import { data, day, Doing, first, t, talk, tell, titled } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Log from "@cell/app/Log.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, exact, hours, may, plural, type Out } from "../lib.ts";
  import Bills from "../parts/Bills.svelte";
  import BillSheet from "../parts/BillSheet.svelte";
  import Drop from "../parts/Drop.svelte";
  import Facts from "../parts/Facts.svelte";
  import Glass from "../parts/Glass.svelte";
  import Papers from "../parts/Papers.svelte";
  import ProjectSheet from "../parts/ProjectSheet.svelte";
  import TimeSheet from "../parts/TimeSheet.svelte";
  import Weeks from "../parts/Weeks.svelte";

  let { id }: { id: number } = $props();
  const read = data(() => api.getProject({ id }), ["project", "worked", "document", "expense"]);
  const d = $derived(read.value?.project.id === id ? read.value : undefined);
  const kinds = data(() => api.listCategories());
  const names = $derived(Object.fromEntries((kinds.value?.categories ?? []).map((c) => [c.key, c.name])));
  $effect(() => {
    talk.ref = `project/${id}`;
    return () => (talk.ref = "");
  });
  const p = $derived(d?.project), s = $derived(d?.sum);
  titled(() => p?.name);
  const over = $derived(p?.minutes && s ? s.worked - p.minutes : 0);
  const each = $derived(p?.billing === "fixed" && s && p.price && s.worked ? p.price / (Math.max(s.worked, p.minutes ?? 0) / 60) : 0);
  let sheet = $state<"" | "bill" | "time" | "edit">(""), w = $state<Out<"getProject">["worked"][number]>();
  const byDay = $derived([...Map.groupBy(d?.worked ?? [], (x) => x.day)]);
  let all = $state(false);
  // Bought for the customer and not billed on yet, unless they said it never is.
  const costs = $derived(p?.passOn === false ? [] : (d?.costs ?? []));
  // An invoice that is written and not out yet: it goes first, before another one starts.
  const waits = $derived(d?.papers.find((x) => x.kind === "invoice" && x.state === "draft"));
  const doing = new Doing();
  const close = (state: string) => doing.do(async () => (await api.saveProject({ id, change: { state } }), tell(state === "done" ? t("Das Projekt ist abgeschlossen.", "The project is finished.") : t("Das Projekt läuft wieder.", "The project is running again."), { undo: true })));
</script>

<div class="page">
  <a class="lk back" href="/projects"><Icon name="back" size={14} />{t("Projekte", "Projects")}</a>
  {#if read.fault && !d}<Fault fault={read.fault} again={read.again} />
  {:else if !d || !p || !s}<div class="wait" style:height="320px"></div>
  {:else}
    <section class="card hero">
      <Glass p={s} h={264} />
      <div class="stack">
        <div>
          <p class="eyebrow">{p.number}{#if s.partner}, <a href="/people/{s.partner}">{s.who}</a>{/if}</p>
          <h1>{p.name}</h1>
          {#if p.about}<p class="t2">{p.about}</p>{/if}
        </div>
        <p class="big"><b class="t-num">{hours(s.worked)}</b>{#if p.minutes}<span>{over > 0 ? t(`${hours(over)} mehr als geplant`, `${hours(over)} more than planned`) : t(`von ${hours(p.minutes)} geplanten`, `of ${hours(p.minutes)} planned`)}</span>{/if}</p>
        <Facts
          rows={[
            p.billing === "fixed" && [t("Festpreis", "Fixed price"), exact(p.price ?? 0)],
            p.billing === "hours" && s.rate && [t("Eine Stunde", "One hour"), exact(s.rate)],
            p.billing !== "none" && [t("Abgerechnet, ohne Umsatzsteuer", "Billed, without VAT"), exact(s.billed)],
            p.billing !== "none" && [t("Noch nicht abgerechnet", "Not billed yet"), exact(s.openSum)],
            each && [t("Ergibt je Stunde", "Makes per hour"), exact(each)],
            s.spent && [t("Kosten", "Costs"), exact(s.spent)],
            p.due && [t("Fertig bis", "Done by"), day(p.due)],
          ]}
        />
        {#if may.change}<div class="acts">
          {#if waits}<a class="b p l" href="/income/{waits.id}"><Icon name="files" size={14} />{t("Entwurf ansehen", "See the draft")}</a>{/if}
          {#if (s.openSum > 0 || costs.length) && waits?.step !== "final"}<button class={["b l", !waits && "p"]} onclick={() => (sheet = "bill")}><Icon name="files" size={14} />{t("Abrechnen", "Bill it")}</button>{/if}
          {#if !d.elsewhere && p.state === "open"}<button class={["b l", s.openSum <= 0 && !costs.length && !waits && "p"]} onclick={() => ((w = undefined), (sheet = "time"))}><Icon name="clock" size={14} />{t("Zeit eintragen", "Book time")}</button>{/if}
          <button class="b l" onclick={() => (sheet = "edit")}>{t("Ändern", "Change")}</button>
          <Menu label={t("Mehr", "More")} class="b l round" items={[...(p.billing === "hours" && s.openSum <= 0 && s.partner && p.state === "open" ? [{ label: t("Abschlag verlangen", "Ask for a part in advance"), hint: t("Geld für Arbeit, die noch kommt.", "Money for work still to come."), press: () => void (sheet = "bill") }] : []), p.state === "open" ? { label: t("Abschließen", "Finish it"), hint: t("Danach kann niemand mehr Zeit darauf buchen.", "After that nobody can book time on it."), press: () => close("done") } : { label: t("Wieder aufnehmen", "Take it up again"), press: () => close("open") }]}><Icon name="dots" size={16} /></Menu>
        </div>{/if}
      </div>
    </section>

    {#if d.worked.length}
      <section class="card">
        <p class="ct">{t("Wer wann daran gearbeitet hat", "Who worked on it when")}</p>
        <Weeks worked={d.worked} />
        {#if d.elsewhere}<p class="mute small from">{t("Die Stunden kommen aus eurer Zeiterfassung und werden dort geändert.", "The hours come from your time tracking and are changed there.")}</p>{/if}
        <div class="days">
          {#each byDay.slice(0, all ? undefined : 5) as [on, ws] (on)}
            <div class="day"><span class="mute">{day(on)}</span>
              <div>{#each ws as x (x.id)}{@const fixed = !!x.document || !!x.source || !may.change}<svelte:element this={fixed ? "div" : "button"} class="w" role={fixed ? undefined : "button"} onclick={() => !fixed && ((w = x), (sheet = "time"))}><span><b>{first(x.person)}</b> {[x.activity, x.note].filter(Boolean).join(": ")}</span><small>{x.document ? t("abgerechnet", "billed") : !x.approved ? t("noch nicht freigegeben", "not approved yet") : !x.billable && p.billing !== "none" ? t("wird nicht berechnet", "not billed") : ""}</small><b>{hours(x.minutes)}</b></svelte:element>{/each}</div>
            </div>
          {/each}
          {#if !all && byDay.length > 5}<button class="b sm" onclick={() => (all = true)}>{t(`Alle ${byDay.length} Tage zeigen`, `Show all ${byDay.length} days`)}</button>{/if}
        </div>
      </section>
    {:else if d.elsewhere && p.state === "open"}
      <section class="card">
        <p class="ct">{t("Wer wann daran gearbeitet hat", "Who worked on it when")}</p>
        <p class="t2">{t("Noch niemand. Wer in eurer Zeiterfassung Stunden auf dieses Projekt bucht, steht gleich danach hier.", "Nobody yet. Whoever books hours on this project in your time tracking is here a moment later.")}</p>
      </section>
    {/if}
    {#if d.papers.length}<section class="card"><p class="ct">{t("Rechnungen und Angebote", "Invoices and quotes")}</p><Papers papers={d.papers} who={false} open={9} /></section>{/if}
    {#if may.change || d.bills.length}<section class="card">
      <p class="ct">{t("Was es gekostet hat", "What it cost")}{#if d.bills.length}<span class="end">{plural(d.bills.length, ["Beleg", "Belege"], ["bill", "bills"])}, {about(s.spent)}</span>{/if}</p>
      {#if costs.length && !waits && may.change}<p class="t2 small on">{t(`${plural(costs.length, ["Beleg ist", "Belege sind"], ["", ""])} noch nicht an ${s.who || "den Kunden"} weiterberechnet. Beim Abrechnen kommt das mit auf die Rechnung.`, `${plural(costs.length, ["", ""], ["bill is", "bills are"])} not billed on to ${s.who || "the customer"} yet. It goes on the next invoice you write.`)}</p>{/if}
      {#if d.bills.length}<Bills bills={d.bills} {names} open={9} />{/if}
      {#if may.change}<Drop slim project={id} title={t("Belege für dieses Projekt hierher ziehen", "Drop bills for this project here")} />{/if}
    </section>{/if}
    <details class="card"><summary>{t("Was hier passiert ist", "What happened here")}</summary><Log ref="project/{id}" tables={["project", "worked", "document"]} limit={20} /></details>
    {#if sheet === "bill"}<BillSheet {d} onclose={() => (sheet = "")} />
    {:else if sheet === "time"}<TimeSheet project={id} activities={p.activities} people={[...new Set(d.worked.map((x) => x.person))]} {w} onclose={() => (sheet = "")} />
    {:else if sheet === "edit"}<ProjectSheet project={p} who={s.who} rate={s.rate} onclose={() => (sheet = "")} />{/if}
  {/if}
</div>

<style>
  @media (max-width: 30em) {
    .acts > :global(.b.l:not(.round)) {
      padding-inline: 13px;
    }
  }
  .back {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    justify-self: start;
    margin-bottom: 4px;
  }
  .hero {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 40px;
    align-items: center;
    padding: 32px 36px;
  }
  h1 {
    font-size: var(--t-h1, 2rem);
    font-weight: 600;
    letter-spacing: -0.02em;
    line-height: 1.15;
  }
  .big {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 12px;
    color: var(--t2);
  }
  .big b {
    color: var(--ink);
  }
  .from {
    margin-top: 14px;
  }
  .days {
    display: grid;
    gap: 2px;
    justify-items: start;
    margin-top: 22px;
  }
  .days > * {
    width: 100%;
  }
  .days > .b {
    width: auto;
    margin-top: 8px;
  }
  .day {
    display: grid;
    grid-template-columns: 130px minmax(0, 1fr);
    border-top: 1px solid var(--hl);
    padding: 6px 0;
  }
  .day > span {
    padding: 7px 0;
  }
  .w {
    display: flex;
    align-items: baseline;
    gap: 14px;
    width: 100%;
    padding: 7px 10px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    text-align: left;
  }
  button.w:hover {
    background: var(--field);
  }
  .w span {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .w b {
    font-weight: 500;
  }
  .w small {
    color: var(--mute);
  }
  summary {
    cursor: pointer;
    color: var(--t2);
    font-weight: 500;
  }
  @container (max-width: 38.75rem) {
    .hero {
      position: relative;
      display: block;
      padding: 22px;
    }
    .hero :global(.glass) {
      --h: 118px !important;
      position: absolute;
      top: 22px;
      right: 22px;
    }
    .acts > :global(.b.l:not(.round) svg) {
      display: none;
    }
    .hero .stack > :is(div:first-child, .big) {
      padding-right: 92px;
    }
    h1 {
      font-size: 1.5rem;
    }
    .day {
      grid-template-columns: minmax(0, 1fr);
    }
    .w {
      padding: 7px 0;
    }
  }
</style>
