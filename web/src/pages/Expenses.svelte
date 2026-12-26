<script lang="ts">
  // What goes out: hand papers in, see what is to be paid when, and where
  // the money goes.
  import { at, data, daysTo, Doing, shortDay, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { holds, roomOf } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { finds } from "../find.ts";
  import { about, api, exact, may, pageOf, plural, type In, type Payable } from "../lib.ts";
  import Bank from "../parts/Bank.svelte";
  import Bills from "../parts/Bills.svelte";
  import Costs from "../parts/Costs.svelte";
  import Drop from "../parts/Drop.svelte";
  import Excel from "../parts/Excel.svelte";
  import Inbox from "../parts/Inbox.svelte";
  import Lanes, { type Lane } from "../parts/Lanes.svelte";
  import TripSheet from "../parts/TripSheet.svelte";

  const read = data(() => api.listExpenses({}), ["expense", "payment", "partner"]);
  const pay = data(() => api.listPayables(), ["expense", "payment", "transfer", "document", "vat_return", "entry", "setting"]);
  const bank = data(() => api.getPayments(), ["transfer", "payment"]);
  const months = data(() => api.listMonths(), ["expense", "entry", "payment"]);
  const kinds = data(() => api.listCategories());
  const names = $derived(Object.fromEntries((kinds.value?.categories ?? []).map((c) => [c.key, c.name])));
  const all = $derived(read.value?.expenses ?? []);
  const due = $derived((pay.value?.payables ?? []).filter((p) => !p.ready));
  const told = $derived((pay.value?.payables ?? []).filter((p) => p.ready && !p.sent)), gone = $derived((pay.value?.payables ?? []).filter((p) => p.sent));
  // Bills that wait for a look are not among what is to be paid: nobody has said yet that they are right.
  const look = $derived(all.filter((e) => e.state === "look" && e.paid !== e.gross && e.how !== "cash"));
  const sum = (l: Payable[]) => l.reduce((s, p) => s + p.sum, 0);

  const lanes = $derived.by((): Lane[] => {
    const at = (p: Payable) => (!p.due ? 1 : daysTo(p.due) < 0 ? 0 : daysTo(p.due) < 7 ? 1 : daysTo(p.due) < 14 ? 2 : 3);
    const label = [t("Überfällig", "Overdue"), t("In den nächsten 7 Tagen", "In the next 7 days"), t("In der Woche danach", "The week after"), t("Später", "Later")];
    return [0, 1, 2, 3]
      .map((i) => ({
        key: "p" + i,
        label: label[i]!,
        tone: i ? ("" as const) : ("warn" as const),
        blocks: due.filter((p) => at(p) === i).map((p) => ({ id: p.ref, href: pageOf(p.ref)!, name: p.name, what: p.what, sum: p.sum, tone: i ? ("" as const) : ("warn" as const), hint: p.accounts ? t("zwei Konten, welches gilt?", "two accounts, which one?") : p.missed ? t("steht nicht auf dem Auszug", "not on the statement") : p.stale ? t("neues Konto, neu überweisen", "new account, transfer anew") : !p.iban && p.ref.startsWith("vat") ? t("Konto fehlt noch", "account missing") : p.printed ? t(`${p.printed}, ins Ausland`, `${p.printed}, abroad`) : p.saves ? t(`spart ${exact(p.saves)} bis ${shortDay(p.early!)}`, `saves ${exact(p.saves)} by ${shortDay(p.early!)}`) : p.due ? t(`bis ${shortDay(p.due)}`, `by ${shortDay(p.due)}`) : undefined })),
      }))
      .filter((l) => l.blocks.length);
  });
  const doing = new Doing();
  const clear = $derived(due.filter((p) => p.iban && !p.printed));
  const prepare = () =>
    doing.do(async () => {
      await api.preparePayments({ refs: clear.map((p) => p.ref) });
      requestAnimationFrame(() => document.getElementById("pay")?.scrollIntoView({ block: "center", behavior: "smooth" }));
    });

  let trip = $state(false);
  let pick = $state("all"), q = $state(""), kind = $state(""), month = $state("");
  const filters: [string, string][] = [
    ["all", t("Alle", "All")],
    ["unpaid", t("Unbezahlt", "Unpaid")],
    ["look", t("Anzusehen", "To look at")],
  ];
  const within = () => (month ? { from: `${month}-01`, to: `${month}-31` } : {});
  // A long list has the newest; a search or a kind of cost looks at all of them.
  const older = data(async () => (read.value?.more && (q.trim() || kind || month) ? api.listExpenses({ text: q.trim(), category: kind as In<"listExpenses">["category"], ...within() }) : undefined));
  const shown = $derived.by(() => {
    return (older.value?.expenses ?? all).filter(
      (b) =>
        (pick === "all" || (pick === "look" ? b.state === "look" || b.state === "reading" : b.state === "ok" && b.paid !== b.gross && b.how !== "cash")) &&
        (!kind || b.category === kind || (b.kinds as string[] | undefined)?.includes(kind)) &&
        (!month || (b.day ?? "").startsWith(month)) &&
        finds(q, b.gross, b.name, b.text, b.number),
    );
  });
  let list = $state<HTMLElement>();
  const only = (c: string, m: string) => ((kind = c), (month = m), (pick = "all"), list?.scrollIntoView({ block: "start", behavior: "smooth" }));
  $effect(() => {
    if (at.query.has("pay")) setTimeout(() => document.getElementById("pay")?.scrollIntoView({ block: "center" }), 300);
  });
</script>

<div class="page">
  <header class="head" {@attach holds("expenses/head", !!pay.value)}>
    <h1 class="headline" {@attach holds("expenses/title", !!pay.value)}>
      {#if !pay.value}&nbsp;{:else if due.length}{t(`${about(sum(due))} sind zu zahlen.`, `${about(sum(due))} to pay.`)}{:else if told.length}{t("Es fehlt nur noch das Abschicken bei der Bank.", "All that is left is to send it at the bank.")}{:else if gone.length}{t("Alles ist auf dem Weg.", "Everything is on its way.")}{:else if all.length}{t("Alles ist bezahlt.", "Everything is paid.")}{:else}{t("Hier landet jeder Beleg.", "Every bill lands here.")}{/if}
    </h1>
    {#if !may.change}{:else if due.length && told.length}<p class="lead">{t(`Weitere ${about(sum(told))} sind vorbereitet, du musst sie nur noch bei der Bank abschicken.`, `Another ${about(sum(told))} is prepared; you only have to send it at the bank.`)}</p>
    {:else if !due.length && gone.length}<p class="lead">{t(`${about(sum(gone))} hast du bei der Bank abgeschickt. Mit dem nächsten Kontoauszug hake ich sie ab.`, `You sent ${about(sum(gone))} at the bank. With the next statement I tick them off.`)}</p>
    {:else if due.length && look.length}<p class="lead">{t(`Dazu kommen ${about(look.reduce((s, e) => s + e.gross, 0))}, sobald du ${look.length === 1 ? "einen Beleg" : `${look.length} Belege`} angesehen hast.`, `Another ${about(look.reduce((s, e) => s + e.gross, 0))} joins once you have looked at ${look.length === 1 ? "one bill" : `${look.length} bills`}.`)}</p>{/if}
    {#if may.change}<div class="acts"><button class="b l" onclick={() => (trip = true)}><Icon name="plus" size={14} />{t("Fahrt oder Reise", "A drive or a trip")}</button></div>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />{:else}
    {#if may.change}
      <Drop file={Number(at.query.get("file")) || undefined} title={t("Belege hierher ziehen oder fotografieren", "Drop bills here or take a photo")} text={t("Rechnungen, Quittungen, ganze Stapel. Ich lese sie, prüfe sie und lege sie zum richtigen Monat.", "Invoices, receipts, whole piles. I read them, check them and file them under the right month.")} />
      <Inbox />
      {#if bank.value?.batches.length || (!bank.value && !bank.fault && roomOf("expenses/pay", 0))}<div class="stack" id="pay" {@attach holds("expenses/pay", !!bank.value)}>{#each bank.value?.batches ?? [] as x (x.batch)}<Bank batch={x} />{/each}</div>{/if}
    {/if}
    {#if lanes.length}
      <section class="card">
        <div class="ct"><span>{t("Was wann zu zahlen ist", "What is due when")}</span>{#if clear.length && may.change}<button class="b end" disabled={doing.now} onclick={prepare}><Icon name="out" size={14} />{clear.length === 1 ? t("Überweisung vorbereiten", "Prepare the transfer") : clear.length === due.length ? t("Alle Überweisungen vorbereiten", "Prepare all transfers") : t(`${clear.length} von ${due.length} Überweisungen vorbereiten`, `Prepare ${clear.length} of ${due.length} transfers`)}</button>{/if}</div>
        {#if clear.length && may.change}<p class="mute small">{t("Vorbereiten bewegt noch kein Geld. Das schickst du danach selbst bei deiner Bank ab.", "Preparing moves no money yet. You send it at your bank yourself afterwards.")}</p>{/if}
        {#if doing.fault}<Fault fault={doing.fault} small />{/if}
        <Lanes {lanes} label={t("Offene Zahlungen nach Fälligkeit", "What is to be paid, by the day it is due")} />
      </section>
    {/if}
    {#if months.value?.months.some((m) => m.out)}<section class="card"><p class="ct">{t("Wohin das Geld geht", "Where the money goes")}</p><Costs months={months.value.months} pick={only} /></section>{/if}
    <section class="card" bind:this={list}>
      {#if read.value && !all.length}
        <Empty mood="hello" title={t("Noch keine Belege.", "No bills yet.")} text={may.change ? t("Der erste Beleg reicht, um zu sehen, wie es geht.", "One bill is enough to see how it works.") : t("Sobald einer abgegeben ist, steht er hier.", "Once one is handed in, it is here.")} />
      {:else}
        <div class="bar">
          <div class="seg" role="radiogroup" aria-label={t("Zeigen", "Show")}>{#each filters as f (f[0])}<button role="radio" aria-checked={pick === f[0]} onclick={() => (pick = f[0])}>{f[1]}</button>{/each}</div>
          {#if kind}<button class="tag" onclick={() => ((kind = ""), (month = ""))}>{names[kind]}<Icon name="x" size={10} /></button>{/if}
          <input class="in" type="search" bind:value={q} placeholder={t("Name, Zweck oder Betrag", "Name, purpose or sum")} aria-label={t("Suchen", "Search")} />
        </div>
        {#if shown.length}<Bills bills={shown} {names} />{:else if read.value}<p class="mute none">{t("Dazu gibt es nichts.", "There is nothing like that.")}</p>{/if}
        <Excel count={plural(shown.length, ["Beleg", "Belege"], ["bill", "bills"])} none={!shown.length} more={read.value?.more && !older.value} ask={{ list: "expenses", text: q.trim(), category: kind as In<"exportList">["category"], state: pick === "all" ? "" : pick, ...within() }} />
      {/if}
    </section>
  {/if}
  {#if trip}<TripSheet onclose={() => (trip = false)} />{/if}
</div>

<style>
  .head .acts {
    margin-top: 12px;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
  }
  .bar .in {
    margin-left: auto;
    max-width: 280px;
    border-radius: var(--r-pill);
    min-height: 36px;
    padding: 6px 16px;
  }
  .tag {
    border: 0;
    height: 30px;
  }
  .none {
    padding: 24px 0;
  }
  @container (max-width: 34rem) {
    .bar .in {
      max-width: none;
    }
  }
  section {
    scroll-margin-top: 20px;
  }
</style>
