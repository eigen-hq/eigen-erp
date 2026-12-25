<script lang="ts">
  // The start: how the company stands in one sentence, what needs a yes, the
  // money as a curve, and what the agent did meanwhile.
  import { at, first, t, type Data, type Me, type Proposal } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Log from "@cell/app/Log.svelte";
  import { about, days, plural, type Today } from "../lib.ts";
  import Curve from "../parts/Curve.svelte";
  import Drop from "../parts/Drop.svelte";
  import Stack from "../parts/Stack.svelte";
  import Todo from "../parts/Todo.svelte";
  import Hello from "./Hello.svelte";

  let { me, now, open }: { me: Me; now: Data<Today>; open: Data<{ proposals: Proposal[] }> } = $props();
  const d = $derived(now.value);
  // Asked without a sign-in, so the office learns whether people outside get here: customers open their papers that way.
  $effect(() => void (me.more.reached === false && fetch("/p/here", { credentials: "omit" }).catch(() => {})));
  const hour = new Date().getHours();
  const hello = $derived(hour < 5 ? t("Noch wach", "Still up") : hour < 11 ? t("Guten Morgen", "Good morning") : hour < 18 ? t("Hallo", "Hello") : t("Guten Abend", "Good evening"));
  // The first sentence is the headline, the rest explains it.
  const parts = $derived(/^(.+?[.!?])(?:\s+(?=[A-ZÄÖÜ0-9])(.*))?$/s.exec(d?.says ?? ""));

  const heaps = $derived(
    d
      ? [
          { href: "/income", n: d.late, label: t("überfällig", "overdue"), tone: "warn" },
          { href: "/income", n: { count: d.owed.count - d.late.count, sum: d.owed.sum - d.late.sum }, label: t("noch nicht fällig", "not due yet") },
          { href: "/projects", n: d.unbilled, label: t("noch nicht abgerechnet", "not billed yet") },
          { href: "/income", n: d.offered, label: t("angeboten", "offered") },
          { href: "/expenses", n: d.toPay, label: t("zu zahlen", "to pay") },
          { href: "/expenses?pay", n: d.prepared, label: t("bei der Bank abzuschicken", "to send at the bank") },
        ].filter((h) => h.n.count > 0)
      : [],
  );
  const old = $derived(d?.balanceDay ? Math.round((Date.now() - Date.parse(d.balanceDay)) / 864e5) : 0);
</script>

<div class="page">
  {#if now.fault && !d}<Fault fault={now.fault} again={now.again} />
  {:else if !d}<div class="head"><div class="wait" style:height="96px"></div></div><div class="wait" style:height="320px"></div>
  {:else if d.empty || at.query.has("hello")}<Hello {me} {d} />
  {:else}
    <header class="head">
      <p class="eyebrow">{hello}, {first(me.person.name)}.</p>
      <h1 class="headline long">{parts?.[1] ?? d.says}</h1>
      {#if parts?.[2]}<p class="lead">{parts[2]}</p>{/if}
    </header>

    <Stack read={open} name={me.person.name} />
    <Todo todo={d.todo.filter((x) => x.ref !== "start")} />
    {#if d.gaps.length}
      <section class="card need gaps">
        <div><b>{t("Für Rechnungen und Erinnerungen fehlt noch etwas", "Something is missing for invoices and reminders")}</b><p class="t2">{d.gaps.map((g) => g.says).join(" ")}</p></div>
        <a class="b" href="/?hello">{t("Eintragen", "Enter it")}</a>
      </section>
    {/if}

    <section class="card">
      <div class="money">
        <div>
          <p class="ct">{t("Auf dem Konto", "On the account")}</p>
          {#if d.known}<p class="t-num">{about(d.balance)}</p>{/if}
          {#if old > 3}<small>{t(`Stand vor ${days(old).replace("Tage", "Tagen")}`, `As of ${days(old)} ago`)}. <a class="lk" href="/account">{t("Neuer Auszug", "New statement")}</a></small>{/if}
        </div>
        <ul>
          {#each heaps as h (h.label)}<li><a href={h.href}><b class={h.tone}>{about(h.n.sum)}</b><span>{h.label}</span></a></li>{/each}
        </ul>
      </div>
      {#if d.known}<Curve past={d.past} outlook={d.outlook} balance={d.balance} />
      {:else}<Drop title={t("Zieh einen Kontoauszug hierher", "Drop a bank statement here")} text={t("Dann sehe ich, was da ist, und kann vorausrechnen. Eure Bank gibt ihn als CAMT, MT940 oder CSV heraus.", "Then I see what is there and can look ahead. Your bank offers it as CAMT, MT940 or CSV.")} />{/if}
    </section>

    <section class="card">
      <p class="ct">{t("Was zuletzt passiert ist", "What happened lately")}</p>
      <Log limit={8} tables={["document", "payment", "expense", "reminder", "month"]} />
    </section>
    {#if d.reading}<p class="mute small">{t(`Ich lese gerade ${plural(d.reading, ["Beleg", "Belege"], ["bill", "bills"])}.`, `I am reading ${plural(d.reading, ["Beleg", "Belege"], ["bill", "bills"])}.`)}</p>{/if}
  {/if}
</div>

<style>
  .gaps {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 24px;
  }
  .gaps > div {
    flex: 1 1 280px;
  }
  .money {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 40px;
    justify-content: space-between;
    margin-bottom: 20px;
  }
  .money .ct {
    margin-bottom: 2px;
  }
  .money small {
    color: var(--mute);
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 28px;
    align-items: end;
  }
  li a {
    display: grid;
  }
  li b {
    font-size: var(--t-lead);
    font-variant-numeric: tabular-nums;
  }
  li span {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  li a:hover span {
    color: var(--ink);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .warn {
    color: var(--warn-ink);
  }
</style>
