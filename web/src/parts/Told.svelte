<script lang="ts">
  // An e-invoice is data and brings no picture of itself. This is what it
  // says, set as a paper, so that a person can read it like any other bill.
  import { t } from "@cell/app";
  import { inCoin, onPaper, type Expense } from "../lib.ts";
  let { e }: { e: Expense } = $props();
  // What is printed, in the currency of the paper.
  const d = $derived(e.doc.foreign ? { ...e.doc, gross: e.doc.foreign.gross, splits: e.doc.foreign.splits ?? [] } : e.doc);
  const exact = (n: number) => inCoin(n, d.currency || "EUR");
  const s = $derived(d.supplier);
  const say = (x: string | undefined) => onPaper(x, t("de", "en"));
  const facts = $derived(
    ([
      [t("Nummer", "Number"), d.number],
      [t("Datum", "Date"), say(d.date)],
      [t("Leistung", "Service"), d.from && (d.to && d.to !== d.from ? `${say(d.from)} – ${say(d.to)}` : say(d.from))],
      [t("Fällig", "Due"), say(d.due)],
      [t("Kundennummer", "Customer no."), d.customer],
    ] as [string, string | undefined][]).filter((x) => x[1]),
  );
  const net = $derived(d.splits.reduce((a, x) => a + (x.net ?? 0), 0));
  const vat = $derived(d.splits.reduce((a, x) => a + (x.vat ?? 0), 0));
</script>

<article class="told">
  <header>
    <b>{s.name || e.name}</b>
    <p>{[s.street, [s.zip, s.city].filter(Boolean).join(" "), s.country && s.country !== "DE" ? s.country : ""].filter(Boolean).join(", ")}</p>
  </header>
  <dl>{#each facts as f (f[0])}<dt>{f[0]}</dt><dd>{f[1]}</dd>{/each}</dl>
  <h2>{d.credit ? t("Gutschrift", "Credit note") : t("Rechnung", "Invoice")}</h2>
  {#if d.items?.length}
    <table><tbody>{#each d.items as x, i (i)}<tr><td>{x.title}</td><td>{x.qty ? x.qty.toLocaleString(t("de-DE", "en-GB")) : ""}</td><td>{exact(x.net)}</td></tr>{/each}</tbody></table>
  {/if}
  <table class="sum">
    <tbody>
      <tr><td>{t("Netto", "Net")}</td><td>{exact(net)}</td></tr>
      {#if vat}<tr><td>{t("Umsatzsteuer", "VAT")}</td><td>{exact(vat)}</td></tr>{/if}
      <tr class="all"><td>{t("Zusammen", "Total")}</td><td>{exact(d.gross)}</td></tr>
    </tbody>
  </table>
  <footer>{[s.vatId, d.taxNumber, d.iban?.replace(/(.{4})(?=.)/g, "$1 ")].filter(Boolean).join(", ")}</footer>
</article>

<style>
  .told {
    container-type: inline-size;
    --mute: #64676e;
    --ink: #17181c;
    display: grid;
    gap: 28px;
    align-content: start;
    min-height: 420px;
    padding: 9%;
    border-radius: 6px;
    background: light-dark(#fff, #f1f0ee);
    box-shadow:
      0 0 0 1px light-dark(#17181c14, transparent),
      0 1px 2px #0000001f,
      0 18px 44px -18px #00000047;
    color: var(--ink);
    font-size: var(--t-sm);
  }
  header b {
    font-size: 1.25rem;
  }
  header p,
  footer {
    color: var(--mute);
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 4px 20px;
  }
  dt {
    color: var(--mute);
  }
  dd,
  td {
    font-variant-numeric: tabular-nums;
    overflow-wrap: anywhere;
  }
  h2 {
    font-size: 1.125rem;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    margin-top: -14px;
  }
  td {
    padding: 8px 0;
    border-bottom: 1px solid #17181c1a;
    text-align: right;
    vertical-align: top;
  }
  td:first-child {
    text-align: left;
    padding-right: 16px;
  }
  .sum {
    width: min(100%, 300px);
    justify-self: end;
  }
  .sum td {
    padding: 4px 0;
    border: 0;
  }
  .all td {
    padding-top: 10px;
    border-top: 1px solid var(--ink);
    font-weight: 700;
  }
  footer {
    font-size: 0.75rem;
  }
</style>
