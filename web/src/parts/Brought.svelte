<script lang="ts">
  // An invoice the program before wrote: no paper of ours, so what we know
  // about it, and its own paper where someone brought that along.
  import { day, Doing, fileURL, t, tell, upload } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, type Doc } from "../lib.ts";
  let { d }: { d: Doc } = $props();
  let pick = $state<HTMLInputElement>();
  const doing = new Doing();
  const whole = $derived(d.doc.lines[0]?.text ?? ""), taxes = $derived((d.totals?.groups ?? []).filter((g) => g.tax));
  /** Its paper goes along with a reminder. */
  const add = (f?: File) =>
    f &&
    doing.do(async () => {
      const up = await upload(f);
      await api.bringInvoices({ invoices: [{ number: d.number!, partner: d.partner, day: d.day, due: d.due, gross: d.gross, net: d.net, title: d.title, file: up.id }] });
      tell(t("Liegt dabei. Mit einer Erinnerung geht es mit.", "It is there now, and goes along with a reminder."), { undo: true });
    });
</script>

<section class="card">
  <a class="who" href="/people/{d.partner}"><Avatar name={d.doc.buyer.name} company size={44} /><span><b>{d.doc.buyer.name}</b><small>{[d.doc.buyer.city, d.doc.buyer.email].filter(Boolean).join(", ")}</small></span></a>
  <dl>
    {#if d.title}<div><dt>{t("Wofür", "What for")}</dt><dd>{d.title}</dd></div>{/if}
    <div><dt>{t("Geschrieben am", "Written on")}</dt><dd>{day(d.day)}</dd></div>
    {#if d.due}<div><dt>{t("Zu zahlen bis", "To be paid by")}</dt><dd>{day(d.due)}</dd></div>{/if}
    <div><dt>{t("Noch zu zahlen, als sie herkam", "Still to pay when it came here")}</dt><dd>{exact(d.gross)}{#if whole}<small>{whole}</small>{/if}</dd></div>
    {#if taxes.length}<div><dt>{t("Darin Umsatzsteuer", "VAT in it")}</dt><dd>{exact(taxes.reduce((s, g) => s + g.tax, 0))}</dd></div>{/if}
  </dl>
  <p class="t2 small note"><Icon name="info" size={14} />{t("Diese Rechnung kommt aus eurem früheren Programm. Ihr Umsatz und ihre Steuer gehören dorthin, hier warte ich nur auf das Geld.", "This invoice comes from the program you used before. Its revenue and tax belong there, here I only wait for the money.")}</p>
  <div class="acts">
    {#if d.pdf}<a class="b" href={fileURL(d.pdf)} target="_blank" rel="noopener"><Icon name="files" size={14} />{t("Rechnung öffnen", "Open the invoice")}</a>{/if}
    {#if d.state === "open"}<button class="b" disabled={doing.now} onclick={() => pick?.click()}><Icon name="clip" size={14} />{d.pdf ? t("Anderes PDF dazulegen", "Add another PDF") : t("Ihr PDF dazulegen", "Add its PDF")}</button><input bind:this={pick} type="file" accept="application/pdf" hidden onchange={(e) => (void add(e.currentTarget.files?.[0]), (e.currentTarget.value = ""))} />{/if}
  </div>
</section>

<style>
  .card {
    display: grid;
    gap: 22px;
    padding: clamp(20px, 5cqi, 44px);
  }
  .who {
    display: flex;
    align-items: center;
    gap: 14px;
    justify-self: start;
    min-width: 0;
  }
  .who b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  dl {
    display: grid;
  }
  dl > div {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
    gap: 4px 20px;
    padding: 12px 0;
    border-top: 1px solid var(--hl);
  }
  dt {
    color: var(--t2);
  }
  dd {
    font-variant-numeric: tabular-nums;
    overflow-wrap: anywhere;
  }
  .note {
    display: grid;
    grid-template-columns: 14px 1fr;
    gap: 10px;
    max-width: 68ch;
    line-height: 1.5;
  }
  .note :global(svg) {
    margin-top: 3px;
  }
  @media (max-width: 32.5em) {
    dl > div {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
