<script lang="ts">
  // Customers or suppliers, the ones that count most first: the bar is what
  // they brought or cost.
  import { at, data, Doing, go, t } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { finds } from "../find.ts";
  import { about, api, eur, may, plural, today, type Partner } from "../lib.ts";
  import Excel from "../parts/Excel.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  const kind = $derived(at.path === "/suppliers" ? "supplier" : "customer");
  const MANY = 300;
  let q = $state(""), make = $state(false), name = $state(""), mail = $state("");
  const read = data(() => api.listPartners({ kind, limit: MANY, sort: "size" }), ["partner", "document", "expense", "payment"]);
  const total = $derived(read.value?.total ?? 0), late = $derived(read.value?.late ?? 0);
  // Of many, those who count most are here; a search looks at all of them.
  const rest = data(async () => (total > MANY && q.trim() ? api.listPartners({ kind, limit: MANY, sort: "size", text: q.trim() }) : undefined));
  // Who was taken off the list is still found by name: somebody may ask what is stored about them.
  const removed = data(async () => (q.trim().length > 1 ? ((await api.listPartners({ kind: "", limit: 1, text: q.trim() })).removed ?? []) : []), ["partner"]);
  const mine = $derived(kind === "customer");
  const counted = (n: number) => (mine ? plural(n, ["Kunde", "Kunden"], ["customer", "customers"]) : plural(n, ["Lieferant", "Lieferanten"], ["supplier", "suppliers"]));
  const all = $derived(read.value?.partners ?? []);
  // One calendar year at a time, as everywhere else. In the first days of January that is still the last one.
  const THIS = Number(today().slice(0, 4));
  let asked = $state<number>();
  const now = (p: Partner) => (mine ? p.sold : p.spent), then = (p: Partner) => (mine ? p.soldBefore : p.spentBefore);
  const year = $derived(asked ?? (all.some(now) || !all.some(then) ? THIS : THIS - 1));
  const worth = (p: Partner) => (year === THIS ? now(p) : then(p));
  const shown = $derived((rest.value?.partners ?? all.filter((p) => finds(q, 0, p.name, p.city, p.email))).toSorted((a, b) => worth(b) - worth(a)));
  const most = $derived(Math.max(1, ...all.map(worth)));
  const doing = new Doing();
  const save = () => doing.do(async () => go("/people/" + (await api.savePartner({ change: { party: { name: name.trim(), email: mail.trim() || undefined } } })).partner.id), true);
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">
      {#if !read.value}&nbsp;
      {:else if !all.length}{mine ? t("Hier stehen eure Kunden.", "This is where your customers are.") : t("Hier steht, bei wem ihr kauft.", "This is who you buy from.")}
      {:else if mine}{counted(total)}{late ? t(`, ${late} davon ${late === 1 ? "zahlt" : "zahlen"} gerade zu spät.`, `, ${late} of them ${late === 1 ? "is" : "are"} late.`) : "."}
      {:else}{t("Ihr kauft bei", "You buy from")} {counted(total)}.{/if}
    </h1>
    {#if may.change}<div class="acts top">
      {#if mine}<button class="b p l" onclick={() => (make = true)}><Icon name="plus" size={14} />{t("Kunde", "Customer")}</button>{/if}
      {#if read.value}<a class="b l" href={mine ? "/bring" : "/bring?as=suppliers"}>{t("Liste übernehmen", "Import a list")}</a>{/if}
    </div>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="320px"></div>
  {:else}
    <section class="card">
      {#if !all.length}<Empty mood="hello" title={mine ? t("Noch niemand da.", "Nobody here yet.") : t("Noch kein Beleg da.", "No bill yet.")} text={mine ? t("Wer eine Rechnung oder ein Angebot bekommt, steht danach von selbst hier.", "Whoever gets an invoice or a quote is here by themselves afterwards.") : t("Wer euch eine Rechnung schickt, steht danach von selbst hier.", "Whoever sends you a bill is here by themselves afterwards.")} />
      {:else}
        {#if all.length > 8}<input class="in" type="search" bind:value={q} placeholder={t("Name oder Ort", "Name or place")} aria-label={t("Suchen", "Search")} />{/if}
        <div class="which">
          <p class="mute small">{mine ? t(`${year} in Rechnung gestellt, mit Umsatzsteuer`, `Invoiced in ${year}, with VAT`) : t(`${year} ausgegeben, mit Umsatzsteuer`, `Spent in ${year}, with VAT`)}</p>
          {#if all.some(then)}<div class="seg" role="radiogroup" aria-label={t("Jahr", "Year")}>{#each [THIS - 1, THIS] as y (y)}<button role="radio" aria-checked={year === y} onclick={() => (asked = y)}>{y}</button>{/each}</div>{/if}
        </div>
        <div class="rows play">
          {#each shown as p (p.id)}
            <a class="row" href="/people/{p.id}">
              <Avatar name={p.name} company size={34} />
              <span class="mid cut">{p.name}<small>{p.city ?? ""}</small></span>
              <span class="bar">{#if worth(p)}<i style:--w={worth(p) / most}></i><b>{about(worth(p))}</b>{/if}</span>
              <span class="st">{#if p.late}<i class="dot warn"></i>{t(`${eur(p.late)} überfällig`, `${eur(p.late)} overdue`)}{:else if p.owes}{t(`${eur(p.owes)} offen`, `${eur(p.owes)} open`)}{:else if p.owed}{t(`${eur(p.owed)} zu zahlen`, `${eur(p.owed)} to pay`)}{/if}</span>
            </a>
          {:else}{#if !removed.value?.length}<p class="mute">{t("Dazu gibt es niemanden.", "There is nobody like that.")}</p>{/if}{/each}
        </div>
        {#if q.trim() && removed.value?.length}
          <p class="mute small">{t("Aus den Listen entfernt", "Removed from the lists")}</p>
          <div class="rows">{#each removed.value as p (p.id)}<a class="row" href="/people/{p.id}"><Avatar name={p.name} company size={34} /><span class="mid cut">{p.name}<small>{p.city ?? ""}</small></span></a>{/each}</div>
        {/if}
        {#if !q.trim() && total > all.length}<p class="mute small">{mine ? t(`Das sind die ${all.length} mit dem meisten Umsatz. Die übrigen findest du über die Suche.`, `These are the ${all.length} who buy most. The search finds the others.`) : t(`Das sind die ${all.length}, bei denen ihr am meisten kauft. Die übrigen findest du über die Suche.`, `These are the ${all.length} you buy most from. The search finds the others.`)}</p>{/if}
        <Excel count={counted(q.trim() ? (rest.value?.total ?? shown.length) : total)} none={!shown.length} ask={{ list: mine ? "customers" : "suppliers", text: q.trim() }} />
      {/if}
    </section>
  {/if}
</div>
{#if make}
  <Sheet title={t("Neuer Kunde", "New customer")} onclose={() => (make = false)}>
    <form id="who" class="stack" onsubmit={(e) => (e.preventDefault(), void save())}>
      <label class="field"><span>{t("Name der Firma oder der Person", "Name of the company or person")}</span><input bind:value={name} required /></label>
      <label class="field"><span>{t("E-Mail", "E-mail")}</span><input type="email" bind:value={mail} /></label>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </form>
    {#snippet foot()}<button class="b p" form="who" disabled={doing.now || !name.trim()}>{t("Anlegen", "Create")}</button>{/snippet}
  </Sheet>
{/if}

<style>
  .which {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px 16px;
  }
  .top {
    margin-top: 12px;
  }
  .in {
    max-width: 320px;
    margin-bottom: 10px;
    border-radius: var(--r-pill);
  }
  small {
    display: block;
    color: var(--mute);
  }
  .mid {
    flex: 0 1 280px;
  }
  .bar {
    display: flex;
    flex: 1 1 200px;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .bar i {
    flex: 0 1 calc(var(--w) * 80%);
    min-width: 3px;
    height: 10px;
    border-radius: 2px 4px 4px 2px;
    background: var(--vizg);
  }
  .bar b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .st {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
    flex: 0 0 190px;
    color: var(--t2);
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warn);
  }
  @container (max-width: 43.75rem) {
    .row {
      flex-wrap: wrap;
    }
    .mid {
      flex: 1 1 60%;
    }
    .bar {
      flex: 1 1 100%;
      order: 3;
      padding-left: 46px;
    }
    .st {
      flex: 1 0 100%;
      justify-content: flex-start;
      margin-top: -8px;
      padding-left: 46px;
    }
    .st:empty {
      display: none;
    }
  }
</style>
