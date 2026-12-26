<script lang="ts">
  // What comes in: open invoices and quotes laid out by the week their money
  // is due, then every paper.
  import { data, daysTo, Doing, go, shortDay, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import { holds } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { finds } from "../find.ts";
  import { about, api, days, may, plural, type Row } from "../lib.ts";
  import Excel from "../parts/Excel.svelte";
  import Lanes, { type Lane } from "../parts/Lanes.svelte";
  import Papers from "../parts/Papers.svelte";

  const read = data(() => api.listDocuments({}), ["document", "payment", "reminder", "partner"]);
  const all = $derived(read.value?.papers ?? []);
  const rest = (p: Row) => Math.round((p.gross - p.paid) * 100) / 100;
  const open = $derived(all.filter((p) => p.kind === "invoice" && p.state === "open"));
  const late = $derived(open.filter((p) => p.late));
  const quotes = $derived(all.filter((p) => p.kind === "quote" && p.state === "sent"));
  const sum = (ps: Row[]) => ps.reduce((s, p) => s + rest(p), 0);

  const lanes = $derived.by((): Lane[] => {
    const at = (p: Row) => {
      const n = p.due ? daysTo(p.due) : 0;
      return n < 7 ? 0 : n < 14 ? 1 : n < 31 ? 2 : 3;
    };
    const label = [t("In den nächsten 7 Tagen", "In the next 7 days"), t("In der Woche danach", "The week after"), t("In diesem Monat noch", "Later this month"), t("Später", "Later")];
    label[2] = t("In 2 bis 4 Wochen", "In 2 to 4 weeks");
    const block = (p: Row) => ({ id: p.id, href: "/income/" + p.id, name: p.name, what: p.title || p.number, sum: rest(p) });
    const out: Lane[] = [];
    if (late.length) out.push({ key: "late", label: t("Überfällig", "Overdue"), tone: "warn", blocks: [...late].sort((a, b) => b.late! - a.late!).map((p) => ({ ...block(p), tone: "warn" as const, hint: t(`seit ${days(p.late!).replace("Tage", "Tagen")}`, `for ${days(p.late!)}`) })) });
    const soon = open.filter((p) => !p.late);
    for (let i = 0; i < 4; i++) {
      const here = soon.filter((p) => at(p) === i).sort((a, b) => a.due!.localeCompare(b.due!));
      if (here.length || (i < 2 && open.length)) out.push({ key: "w" + i, label: label[i]!, sub: t("nichts", "nothing"), blocks: here.map((p) => ({ ...block(p), hint: t(`bis ${shortDay(p.due!)}`, `by ${shortDay(p.due!)}`) })) });
    }
    if (quotes.length) out.push({ key: "quotes", label: t("Vielleicht", "Maybe"), blocks: quotes.map((p) => ({ ...block(p), tone: "maybe" as const, hint: t("Angebot, wartet auf Antwort", "Quote, waiting for an answer") })) });
    return out;
  });

  const filters: [string, string, (p: Row) => boolean][] = [
    ["all", t("Alle", "All"), () => true],
    ["open", t("Offen", "Open"), (p) => p.state === "open"],
    ["quotes", t("Angebote", "Quotes"), (p) => p.kind === "quote"],
    ["drafts", t("Entwürfe", "Drafts"), (p) => p.state === "draft"],
    ["paid", t("Bezahlt", "Paid"), (p) => p.state === "paid"],
  ];
  let pick = $state("all"), q = $state("");
  // A long list has the newest; a search looks at all of them.
  const older = data(async () => (read.value?.more && q.trim() ? api.listDocuments({ text: q.trim() }) : undefined));
  const shown = $derived.by(() => {
    const f = filters.find((x) => x[0] === pick)![2];
    return (older.value?.papers ?? all).filter((p) => f(p) && finds(q, p.gross, p.name, p.title, p.number));
  });
  const doing = new Doing();
  const write = (kind: "invoice" | "quote") => doing.do(async () => go("/income/" + (await api.createDocument({ kind, lines: [] })).id));
</script>

<div class="page">
  <header class="head">
    <div class="says" {@attach holds("income/says", !!read.value)}><h1 class="headline">
      {#if !read.value}&nbsp;
      {:else if open.length}{t(`Kunden schulden euch ${about(sum(open))}.`, `Customers owe you ${about(sum(open))}.`)}
      {:else if all.some((p) => p.kind === "invoice" && p.state !== "draft")}{t("Alle Rechnungen sind bezahlt.", "Every invoice is paid.")}
      {:else}{t("Hier kommt das Geld herein.", "This is where money comes in.")}{/if}
    </h1>
    {#if late.length}<p class="lead">{t(`Davon sind ${about(sum(late))} überfällig.`, `${about(sum(late))} of it is overdue.`)}{#if may.change}{" "}{t("Ich erinnere daran, sobald du Ja sagst.", "I will send reminders as soon as you say yes.")}{/if}</p>
    {:else if open.length}<p class="lead">{t("Alle sind noch in der Zeit.", "All of them are still on time.")}</p>{/if}</div>
    {#if may.change}<div class="acts">
      <button class="b p l" disabled={doing.now} onclick={() => write("invoice")}><Icon name="plus" size={14} />{t("Rechnung", "Invoice")}</button>
      <button class="b l" disabled={doing.now} onclick={() => write("quote")}><Icon name="plus" size={14} />{t("Angebot", "Quote")}</button>
      {#if all.length}<Menu label={t("Mehr", "More")} class="b l round" items={[{ label: t("Offene Rechnungen mitbringen", "Bring open invoices along"), hint: t("Eine Liste aus dem Programm von vorher.", "A list from the program before."), press: () => void go("/bring") }]}><Icon name="dots" size={16} /></Menu>{/if}
    </div>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="320px"></div>
  {:else if !all.length && !may.change}<section class="card"><Empty mood="think" title={t("Noch keine Rechnung.", "No invoice yet.")} text={t("Sobald eine geschrieben ist, steht sie hier.", "Once one is written, it is here.")} /></section>
  {:else if !all.length}
    <section class="card"><Empty mood="hello" title={t("Schreib deine erste Rechnung.", "Write your first invoice.")} text={t("Sag mir einfach, was du für wen gemacht hast. Oder fang mit einem leeren Blatt an.", "Just tell me what you did for whom. Or start with an empty sheet.")}><a class="b" href="/bring">{t("Offene Rechnungen mitbringen", "Bring open invoices along")}</a></Empty></section>
  {:else}
    {#if lanes.length}<section class="card"><p class="ct">{t("Wann das Geld kommt", "When the money comes")}</p><Lanes {lanes} label={t("Offene Rechnungen nach Fälligkeit", "Open invoices by the day they are due")} /></section>{/if}
    <section class="card">
      <div class="bar">
        <div class="seg" role="radiogroup" aria-label={t("Zeigen", "Show")}>{#each filters as f (f[0])}<button role="radio" aria-checked={pick === f[0]} onclick={() => (pick = f[0])}>{f[1]}</button>{/each}</div>
        <input class="in" type="search" bind:value={q} placeholder={t("Name, Titel oder Betrag", "Name, title or sum")} aria-label={t("Suchen", "Search")} />
      </div>
      {#if shown.length}<Papers papers={shown} />{:else}<p class="mute none">{t("Dazu gibt es nichts.", "There is nothing like that.")}</p>{/if}
      <Excel count={plural(shown.length, ["Papier", "Papiere"], ["paper", "papers"])} none={!shown.length} more={read.value.more && !q.trim()} ask={{ list: "sales", text: q.trim(), ...(pick === "quotes" ? { kind: "quote" } : pick === "all" ? {} : { state: pick === "drafts" ? "draft" : pick }) }} />
    </section>
  {/if}
</div>

<style>
  .says {
    display: grid;
    align-content: start;
    gap: inherit;
  }
  .head .acts {
    margin-top: 12px;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    justify-content: space-between;
    margin-bottom: 8px;
  }
  .bar .in {
    max-width: 280px;
    border-radius: var(--r-pill);
    min-height: 36px;
    padding: 6px 16px;
  }
  .none {
    padding: 24px 0;
  }
  @container (max-width: 34rem) {
    .bar .in {
      max-width: none;
    }
  }
</style>
