<script lang="ts">
  // One customer or supplier: how it stands between us, and what stands on
  // their letters.
  import { data, Doing, go, t, talk, tell, wrong, titled } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Forget from "@cell/app/Forget.svelte";
  import Log from "@cell/app/Log.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { copyOf } from "@cell/app/person";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, days, exact, hours, may, today, type In } from "../lib.ts";
  import Bills from "../parts/Bills.svelte";
  import Facts from "../parts/Facts.svelte";
  import Num from "../parts/Num.svelte";
  import Papers from "../parts/Papers.svelte";
  import Who from "../parts/Who.svelte";
  let { id }: { id: number } = $props();
  const read = data(() => api.getPartner({ id }), ["partner", "document", "expense", "payment", "project"]);
  const d = $derived(read.value?.partner.id === id ? read.value : undefined);
  const p = $derived(d?.partner), s = $derived(d?.sum);
  titled(() => p?.name);
  const kinds = data(() => api.listCategories());
  const names = $derived(Object.fromEntries((kinds.value?.categories ?? []).map((c) => [c.key, c.name])));
  $effect(() => {
    talk.ref = `partner/${id}`;
    return () => (talk.ref = "");
  });
  type Change = In<"savePartner">["change"];
  const save = async (change: Change) => {
    try {
      await api.savePartner({ id, change });
    } catch (x) {
      wrong(x);
    }
    await read.again();
  };
  const fields = $derived<[keyof NonNullable<Change["party"]>, string, string?][]>([
    ["name", t("Name", "Name")],
    ["contact", t("Ansprechpartner", "Contact")],
    ["street", t("Straße", "Street")],
    ["zip", t("PLZ", "Postcode")],
    ["city", t("Ort", "Town")],
    ["email", t("E-Mail für Rechnungen", "E-mail for invoices"), "email"],
    ["phone", t("Telefon", "Phone"), "tel"],
    ["vatId", t("USt-IdNr.", "VAT ID")],
    ["reference", t("Leitweg-ID (nur Behörden)", "Leitweg-ID (authorities only)")],
  ]);
  const THIS = Number(today().slice(0, 4));
  const doing = new Doing();
  const write = (kind: "invoice" | "quote") => doing.do(async () => go("/income/" + (await api.createDocument({ kind, partner: id, lines: [] })).id));
  const back = () => doing.do(async () => (await api.savePartner({ id, change: {}, back: true }), await read.again()));
  const copy = async () => {
    try {
      await copyOf(`partner/${id}`);
      tell(t("Die Kopie liegt bei deinen Downloads. Sieh sie durch, bevor du sie weitergibst.", "The copy is in your downloads. Look through it before you hand it on."));
    } catch (x) {
      wrong(x);
    }
  };
  const drop = () => doing.do(async () => (await api.removePartner({ id }), await go(p?.supplier && !p.customer ? "/suppliers" : "/customers"), tell(t("Entfernt. Die Papiere bleiben.", "Removed. The papers stay."), { undo: true })));
  let forget = $state(false), merge = $state(false), other = $state<{ id: number; name: string }>();
  const join = () => doing.do(async () => (await api.mergePartners({ keep: id, gone: other!.id }), (merge = false), tell(t("Zusammengeführt.", "Merged."), { undo: true })), true);
  /** What they are called by in the books, and in the program before: that is on their older letters. */
  const numbers = $derived.by(() => {
    const before = (was?: string) => (was ? t(` (früher ${was})`, ` (before: ${was})`) : "");
    if (!p) return "";
    return [
      p.customer ? t(`Kundennummer ${p.customer}`, `Customer number ${p.customer}`) + before(p.customerWas) : p.customerWas && t(`Frühere Kundennummer ${p.customerWas}`, `Customer number before: ${p.customerWas}`),
      p.supplier ? t(`Lieferantennummer ${p.supplier}`, `Supplier number ${p.supplier}`) + before(p.supplierWas) : p.supplierWas && t(`Frühere Lieferantennummer ${p.supplierWas}`, `Supplier number before: ${p.supplierWas}`),
    ].filter(Boolean).join(", ");
  });
  const spaced = (iban: string) => iban.replace(/(.{4})(?=.)/g, "$1 ");
  const supplier = $derived(!!d && !d.papers.length && d.bills.length > 0);
</script>

<div class="page">
  <a class="lk back" href={supplier ? "/suppliers" : "/customers"}><Icon name="back" size={14} />{supplier ? t("Lieferanten", "Suppliers") : t("Kunden", "Customers")}</a>
  {#if read.fault && !d}<Fault fault={read.fault} again={read.again} />
  {:else if !d || !p || !s}<div class="wait" style:height="280px"></div>
  {:else}
    <header class="who">
      <Avatar name={p.name} company={!p.private && !p.staff} size={64} />
      <div class="mid"><h1>{p.name}</h1><p class="t2">{[p.party.street, [p.party.zip, p.party.city].filter(Boolean).join(" ")].filter(Boolean).join(", ")}</p>{#if numbers}<p class="mute small">{numbers}</p>{/if}</div>
      {#if may.change}<div class="acts">
        {#if !supplier}<button class="b p" disabled={doing.now} onclick={() => write("invoice")}><Icon name="plus" size={14} />{t("Rechnung", "Invoice")}</button><button class="b" disabled={doing.now} onclick={() => write("quote")}><Icon name="plus" size={14} />{t("Angebot", "Quote")}</button>{/if}
        <Menu label={t("Mehr", "More")} items={[{ label: t("Mit einem anderen zusammenführen", "Merge with another"), hint: t("Wenn es jemanden doppelt gibt.", "If someone is here twice."), press: () => void (merge = true) }, "-", { label: t("Kopie der Daten", "Copy of the data"), hint: t("Wenn jemand fragt, was ihr gespeichert habt.", "When somebody asks what you have stored."), press: () => void copy() }, "-", ...(p.gone ? [] : [{ label: t("Entfernen", "Remove"), hint: t("Nur aus den Listen.", "Only from the lists."), press: () => void drop() }]), { label: t("Daten löschen", "Delete the data"), hint: t("Für immer, wenn jemand darum bittet.", "For good, when somebody asks for it."), press: () => void (forget = true), bad: true }]}><Icon name="dots" size={16} /></Menu>
      </div>{/if}
    </header>
    {#if p.gone}<section class="card off"><p>{t("Dieser Kontakt ist entfernt und steht in keiner Liste mehr.", "This contact is removed and on no list any more.")}</p>{#if may.change}<button class="b" disabled={doing.now} onclick={back}>{t("Zurückholen", "Bring back")}</button>{/if}</section>{/if}
    <div class="two">
      <div class="stack">
        {#if s.owes || s.sold || s.soldBefore || s.owed || s.look || s.spent || s.spentBefore || d.known}<section class="card tiles">
          {#if s.owes || s.sold || s.soldBefore}<div><b class="t-num" class:warn={s.late > 0}>{about(s.owes)}</b><span>{s.late === s.owes && s.late ? t("offen und überfällig", "open and overdue") : s.late ? t(`offen, ${about(s.late)} davon überfällig`, `open, ${about(s.late)} of it overdue`) : t("offen", "open")}</span></div>{@render year(s.sold, s.soldBefore, t("in Rechnung gestellt", "invoiced"), s.net)}{/if}
          {#if s.owed || s.spent || s.spentBefore}{#if s.owed || !s.look}<div><b class="t-num">{about(s.owed)}</b><span>{t("müsst ihr zahlen", "for you to pay")}</span></div>{/if}{@render year(s.spent, s.spentBefore, t("ausgegeben", "spent"))}{/if}
          {#if s.look}<div><b class="t-num">{about(s.look)}</b><span>{t("auf Belegen, die ihr noch ansehen müsst", "on bills you still have to look at")}</span></div>{/if}
          {#if d.known}<div><b class="t-num">{d.pays > 1 ? days(d.pays) : t("Pünktlich", "On time")}</b><span>{d.pays > 1 ? t("zu spät bezahlt, im Schnitt", "late with paying, on average") : t("bezahlt, meistens", "with paying, mostly")}</span></div>{/if}
        </section>{/if}
        {#if d.projects.length}<section class="card"><p class="ct">{t("Projekte", "Projects")}</p><div class="rows">{#each d.projects as x (x.id)}<a class="row" href="/projects/{x.id}"><Icon name="todo" size={16} /><span class="mid">{x.name}<small>{hours(x.worked)}{x.openSum ? t(`, ${about(x.openSum)} noch nicht abgerechnet`, `, ${about(x.openSum)} not billed yet`) : ""}</small></span><Icon name="arrow" size={14} /></a>{/each}</div></section>{/if}
        {#if d.papers.length}<section class="card"><p class="ct">{t("Rechnungen und Angebote", "Invoices and quotes")}</p><Papers papers={d.papers} who={false} open={12} /></section>{/if}
        {#if d.bills.length}<section class="card"><p class="ct">{t("Belege", "Bills")}</p><Bills bills={d.bills} {names} who={false} open={12} /></section>{/if}
        <details class="card"><summary>{t("Was hier passiert ist", "What happened here")}</summary><Log ref="partner/{id}" tables={["partner", "document"]} limit={20} /></details>
      </div>
      {#if !may.change}
        <aside class="card form">
          <p class="ct">{t("So steht es auf den Briefen", "As it stands on the letters")}</p>
          <Facts rows={[...fields.filter((f) => p.party[f[0]]).map((f): [string, string] => [f[1], p.party[f[0]]!]), p.ibans[0] && ["IBAN", spaced(p.ibans[0])], p.terms.days && [t("Tage zum Zahlen", "Days to pay"), String(p.terms.days)], p.terms.rate && [t("Stundensatz", "Hourly rate"), exact(p.terms.rate)], p.note && [t("Notiz", "Note"), p.note]]} />
        </aside>
      {:else}<aside class="card form">
        <p class="ct">{t("So steht es auf den Briefen", "As it stands on the letters")}</p>
        {#each fields as f (f[0])}<label class="field {f[0]}"><span>{f[1]}</span><input type={f[2] ?? "text"} value={p.party[f[0]] ?? ""} onchange={(e) => save({ party: { [f[0]]: e.currentTarget.value.trim() } })} /></label>{/each}
        {#if !supplier}
          <p class="ct gap">{t("Abgemacht ist", "Agreed is")}</p>
          <div class="field half"><span>{t("Tage zum Zahlen", "Days to pay")}</span><Num late digits={0} label={t("Tage zum Zahlen", "Days to pay")} value={p.terms.days || undefined} placeholder={t("wie immer", "as usual")} change={(n) => save({ terms: { days: n ?? 0 } })} /></div>
          <div class="field half"><span>{t("Stundensatz", "Hourly rate")}</span><Num late money label={t("Stundensatz", "Hourly rate")} value={p.terms.rate || undefined} placeholder={t("wie immer", "as usual")} change={(n) => save({ terms: { rate: n ?? 0 } })} /></div>
          <div class="field"><span>{t("Briefe schreibe ich auf", "I write the letters in")}</span><div class="seg" role="radiogroup" aria-label={t("Sprache der Briefe", "Language of the letters")}>{#each [["de", "Deutsch"], ["en", "English"]] as l (l[0])}<button role="radio" aria-checked={p.lang === l[0]} onclick={() => save({ lang: l[0] })}>{l[1]}</button>{/each}</div></div>
        {:else}
          <Facts rows={[p.ibans[0] && ["IBAN", spaced(p.ibans[0])], p.category && [t("Meist", "Usually"), names[p.category] ?? ""]]} />
        {/if}
        <label class="field"><span>{t("Notiz", "Note")}</span><textarea rows="3" value={p.note ?? ""} onchange={(e) => save({ note: e.currentTarget.value.trim() })}></textarea></label>
      </aside>{/if}
    </div>
    {#if forget}<Forget ref="partner/{id}" name={p.name} onclose={() => (forget = false)} ongone={() => go(supplier ? "/suppliers" : "/customers")} />{/if}
    {#if merge}
      <Sheet title={t("Zusammenführen", "Merge")} onclose={() => (merge = false)}>
        <div class="stack"><p class="t2">{t(`Alles vom anderen kommt zu ${p.name}.`, `Everything of the other goes to ${p.name}.`)}</p><Who class="in" value={other?.name ?? ""} picked={other?.id} label={t("Wer ist doppelt?", "Who is here twice?")} placeholder={t("Wer ist doppelt?", "Who is here twice?")} pick={async (c) => c.partner && c.partner !== id && (other = { id: c.partner, name: (await api.getPartner({ id: c.partner })).partner.name })} />{#if doing.fault}<Fault fault={doing.fault} small />{/if}</div>
        {#snippet foot()}<button class="b p" disabled={!other || doing.now} onclick={join}>{t("Zusammenführen", "Merge")}</button>{/snippet}
      </Sheet>
    {/if}
  {/if}
</div>

{#snippet year(now: number, before: number, what: string, net = 0)}
  <div><b class="t-num">{about(now)}</b><span>{THIS} {what}{net && net !== now ? t(`, ${about(net)} ohne Umsatzsteuer`, `, ${about(net)} without VAT`) : ""}{before ? t(`. ${THIS - 1} waren es ${about(before)}`, `. ${THIS - 1}: ${about(before)}`) : ""}</span></div>
{/snippet}

<style>
  .row small {
    display: block;
    color: var(--mute);
  }
  .back {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    justify-self: start;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 20px;
    padding: 14px 0 22px;
  }
  .who .mid {
    flex: 1 1 260px;
  }
  h1 {
    font-size: 2rem;
    font-weight: 600;
    letter-spacing: -0.02em;
    line-height: 1.15;
  }
  .off {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 20px;
  }
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1.8fr) minmax(300px, 1fr);
    gap: 12px;
    align-items: start;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
    gap: 20px;
  }
  .tiles div {
    display: grid;
    align-content: start;
  }
  .tiles .t-num {
    font-size: 1.75rem;
  }
  .tiles span {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }
  .form > :global(*) {
    grid-column: 1 / -1;
  }
  .form > .zip,
  .form > .city,
  .form > .half {
    grid-column: auto;
  }
  .form .ct {
    margin: 0;
  }
  .gap {
    padding-top: 10px;
  }
  summary {
    cursor: pointer;
    color: var(--t2);
    font-weight: 500;
  }
  @container (max-width: 56.25rem) {
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
