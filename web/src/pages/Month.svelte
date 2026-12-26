<script lang="ts">
  // One month: is everything there, what came in and went out, and the way
  // to the tax advisor.
  import { data, Doing, fileURL, month as named, shortDay, t, tell, titled } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, iconOf, may, onDay, OnDay, pageOf, plural, signed, size } from "../lib.ts";
  import Bars from "../parts/Bars.svelte";
  import Drop from "../parts/Drop.svelte";
  import Folder from "../parts/Folder.svelte";
  import MailSheet from "../parts/MailSheet.svelte";
  import Vat from "../parts/Vat.svelte";
  let { month }: { month: string } = $props();
  const read = data(() => api.getMonth({ month }), ["month", "document", "expense", "entry", "payment", "lost_paper"]);
  const m = $derived(read.value);
  const tax = data(() => api.getVat({ period: month }), ["vat_return", "document", "expense", "payment", "setting", "loss"]);
  const vat = $derived(tax.value && ["open", "filed", "changed"].includes(tax.value.state) ? tax.value : undefined);
  const name = $derived(named(month + "-15")), bare = $derived(name.replace(/ \d{4}$/, ""));
  titled(() => name);
  const top = $derived(Math.max(1, m?.in ?? 0, m?.out ?? 0));
  const papers = $derived(m ? [m.papers && plural(m.papers, ["Rechnung", "Rechnungen"], ["invoice", "invoices"]), m.bills && plural(m.bills, ["Beleg", "Belege"], ["bill", "bills"]), m.entries && plural(m.entries, ["Bewegung", "Bewegungen"], ["movement", "movements"])].filter(Boolean).join(", ") : "");
  /** Nobody else reports it, so it is what this page is about. It stays where it is once it is reported. */
  const first = $derived(!!vat?.self);
  const pass = $derived(!!m && m.state !== "running" && (m.state !== "handed" || m.fresh > 0));
  let sheet = $state(false);
  const doing = new Doing();
  const self = () => doing.do(async () => (await api.handOverMonth({ month, self: true }), tell(t("Die Dateien liegen unten bereit.", "The files are ready below."), { undo: true })));
</script>

<div class="page">
  <a class="lk back" href="/months"><Icon name="back" size={14} />{t("Monate", "Months")}</a>
  {#if read.fault && !m}<Fault fault={read.fault} again={read.again} />
  {:else if !m}<div class="wait" style:height="320px"></div>
  {:else}
    <section class="top">
      <Folder {name} papers={m.papers + m.bills} state={m.state} missing={m.gaps.length} big />
      <div class="stack">
        <h1 class="headline">
          {#if m.state === "handed"}{t(`${bare} liegt bei der Steuerberatung.`, `The tax advisor has ${bare}.`)}
          {:else if m.state === "running"}{t(`${bare} läuft noch.`, `${bare} is still running.`)}
          {:else if m.gaps.length}{t(m.gaps.length === 1 ? `In ${bare} fehlt noch eine Sache.` : `In ${bare} fehlen noch ${m.gaps.length} Sachen.`, m.gaps.length === 1 ? `One thing is missing in ${bare}.` : `${m.gaps.length} things are missing in ${bare}.`)}
          {:else}{t(`${bare} ist vollständig.`, `${bare} is complete.`)}{/if}
        </h1>
        <p class="lead">
          {#if m.state === "handed"}{m.handedAt ? t(`${OnDay(m.handedAt.slice(0, 10))} ${m.sentTo ? `an ${m.sentTo} geschickt` : "übergeben"}.`, `${m.sentTo ? `Sent to ${m.sentTo}` : "Handed over"} ${onDay(m.handedAt.slice(0, 10))}.`) : ""}{#if m.fresh} {t(`Seitdem kam noch etwas dazu, das kommt noch nach.`, `Something has been added since, it will follow.`)}{/if}
          {:else}{papers}.{/if}
        </p>
        {#if may.change}<div class="acts">
          {#if pass && !first}<button class={["b l", !m.gaps.length && "p"]} onclick={() => (sheet = true)}><Icon name="mail" size={14} />{m.state === "handed" ? t("Nachreichen", "Send the rest") : t("An die Steuerberatung", "To the tax advisor")}</button>{/if}
          {#if pass && (first || m.state !== "handed")}<Menu label={t("Mehr", "More")} class="b l round" items={[...(first ? [{ label: t("An eine Steuerberatung schicken", "Send it to a tax advisor"), hint: t("Buchungen, Belege und eine Übersicht.", "Bookings, bills and an overview."), press: () => void (sheet = true) }] : []), { label: t("Nur die Dateien erstellen", "Only make the files"), hint: t("Wenn du sie selbst übergeben willst.", "If you want to hand them over yourself."), press: () => void self() }]}><Icon name="dots" size={16} /></Menu>{/if}
        </div>{/if}
      </div>
    </section>

    {#if m.gaps.length}
      <section class="card need">
        <p class="ct">{m.state === "running" ? t("Das ist noch offen", "This is still open") : t("Das fehlt noch", "This is still missing")}</p>
        <div class="rows">
          {#each m.gaps as g, i (i)}
            <a class="row" href={g.ref ? pageOf(g.ref) : undefined}><Icon name={iconOf[(g.ref ?? "").split("/")[0]!] ?? "info"} size={16} /><span class="mid">{g.name || g.says}{#if g.name}<small>{g.says}</small>{/if}</span>{#if g.day}<span class="mute small when">{shortDay(g.day)}</span>{/if}{#if g.sum}<b>{signed(g.sum)}</b>{/if}<Icon name="arrow" size={14} /></a>
          {/each}
        </div>
        {#if may.change}<Drop slim title={t("Fehlende Belege hierher ziehen", "Drop missing bills here")} />{/if}
      </section>
    {/if}

    {#if vat && first}<Vat v={vat} />{/if}

    <div class="grid2">
      <section class="card">
        <p class="ct">{t("Rein und raus, ohne Umsatzsteuer", "In and out, without VAT")}</p>
        <dl>
          <dt>{t("Eingenommen", "Earned")}</dt><dd><i class="in-" style:--w={m.in / top}></i><b>{exact(m.in)}</b></dd>
          <dt>{t("Ausgegeben", "Spent")}</dt><dd><i style:--w={m.out / top}></i><b>{exact(m.out)}</b></dd>
        </dl>
        <p class="left"><span>{m.in >= m.out ? t("Bleibt übrig", "Left over") : t("Mehr ausgegeben als eingenommen", "Spent more than earned")}</span><b class="t-num">{exact(Math.abs(m.in - m.out))}</b></p>
        {#if vat?.period !== month}<p class="left small"><span>{m.tax >= 0 ? m.state === "running" ? t("Umsatzsteuer bisher", "VAT so far") : t("Umsatzsteuer ans Finanzamt", "VAT to the tax office") : t("Umsatzsteuer zurück", "VAT back")}</span><b>{exact(Math.abs(m.tax))}</b></p>{/if}
      </section>
      {#if m.costs.length}<section class="card"><p class="ct">{t("Wofür", "What for")}</p><Bars costs={m.costs.filter((c) => c.sum > 0)} /></section>{/if}
    </div>

    {#if vat && !first}<Vat v={vat} />{/if}

    {#if m.files.length}
      <section class="card"><p class="ct">{t("Was übergeben wurde", "What was handed over")}</p><div class="rows">{#each m.files as f (f.id)}<a class="row" href={fileURL(f.id)} download><Icon name="files" size={16} /><span class="mid cut">{f.name}<small>{size(f.size)}</small></span></a>{/each}</div></section>
    {/if}
    {#if sheet}<MailSheet title={t(`${name} übergeben`, `Hand over ${name}`)} mail={m.mail} files={[t("Buchungen für DATEV", "Bookings for DATEV"), t("Alle Belege", "All bills"), t("Übersicht", "Overview")]} yes={t("Übergeben", "Hand it over")} hint={m.gaps.length ? t("Was noch fehlt, steht in der Mail und kommt nach.", "What is missing is named in the mail and follows later.") : ""} send={(x) => api.handOverMonth({ month, to: x.to, message: x.text })} onclose={() => (sheet = false)} />{/if}
  {/if}
</div>

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    justify-self: start;
  }
  .top {
    display: grid;
    grid-template-columns: 250px minmax(0, 1fr);
    gap: 48px;
    align-items: center;
    padding: 26px 0 30px;
  }
  .top .stack {
    gap: 14px;
  }
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 10px 16px;
    align-items: center;
  }
  dt {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  dd {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  dd i {
    flex: 0 1 calc(var(--w) * 100%);
    min-width: 3px;
    height: 18px;
    border-radius: 3px 5px 5px 3px;
    background: color-mix(in oklch, var(--viz) 34%, transparent);
  }
  dd .in- {
    background: var(--vizg);
  }
  dd b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .left {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 16px;
    margin-top: 18px;
    padding-top: 14px;
    border-top: 1px solid var(--hl);
    color: var(--t2);
  }
  .left .t-num {
    color: var(--ink);
    font-size: 1.625rem;
    white-space: nowrap;
  }
  .left.small {
    margin-top: 10px;
    padding-top: 0;
    border: 0;
  }
  .left.small b {
    font-weight: 500;
  }
  .need .rows {
    margin-bottom: 14px;
  }
  small {
    display: block;
    color: var(--mute);
  }
  @container (max-width: 47.5rem) {
    .when,
    .need .row > :global(svg:last-child) {
      display: none;
    }
    .top > :global(.f) {
      width: 220px;
    }
    .top {
      grid-template-columns: minmax(0, 1fr);
      gap: 26px;
      padding-top: 12px;
    }
  }
</style>
