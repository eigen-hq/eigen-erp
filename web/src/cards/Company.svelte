<script lang="ts">
  // Something about the company that decides where money and papers go, or a habit the agent may
  // take over: what it is now and what it would be.
  import { data, num, t, type CardProps } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, iban } from "../lib.ts";
  import Change from "../parts/Change.svelte";
  let { p, input, done }: CardProps = $props();
  const firm = data(() => api.getCompany({}), ["setting"]);
  const old = $derived(firm.value?.company), to = $derived(input.change ?? {});
  const alone: [string, string][] = [
    ["contracts", t("Rechnungen aus Verträgen", "Invoices of contracts")],
    ["reminders", t("Die erste, freundliche Erinnerung", "The first, friendly reminder")],
    ["quotes", t("Eine Nachfrage, wenn ein Angebot still bleibt", "A question when a quote stays quiet")],
    ["months", t("Vollständige Monate an die Steuerberatung", "Complete months to the tax advisor")],
  ];
  const names: Record<string, string> = {
    "seller.iban": t("Unser Konto auf Rechnungen", "Our account on invoices"),
    "advisor.email": t("Fertige Monate gehen an", "Finished months go to"),
    greeting: t("Gruß unter den Mails", "How mails end"),
    "seller.name": t("Name der Firma", "Name of the company"),
    "seller.contact": t("Ansprechpartner", "Contact"),
    "seller.extra": t("Zusatz in der Adresse", "Second line of the address"),
    "seller.street": t("Straße", "Street"),
    "seller.zip": t("PLZ", "Postcode"),
    "seller.city": t("Ort", "Town"),
    "seller.country": t("Land", "Country"),
    "seller.vatId": t("USt-IdNr.", "VAT ID"),
    "seller.taxNumber": t("Steuernummer", "Tax number"),
    "seller.email": t("Mailadresse", "Mail address"),
    "seller.phone": t("Telefon", "Phone"),
    "seller.website": t("Website", "Website"),
    "seller.register": t("Handelsregister", "Company register"),
    "seller.directors": t("Geschäftsführung", "Directors"),
    "seller.bank": t("Name der Bank", "Name of the bank"),
    "seller.bic": "BIC",
    "terms.days": t("Tage zum Zahlen", "Days to pay"),
    "terms.rate": t("Eine Stunde kostet", "An hour costs"),
    "terms.early": t("Skonto", "Discount for paying soon"),
    "terms.format": t("Form der Rechnungen", "Form of invoices"),
    quoteDays: t("Angebote gelten (Tage)", "Quotes are good for (days)"),
    reminders: t("Erinnerungen", "Reminders"),
    "numbers.invoice": t("Muster für Rechnungsnummern", "Pattern of invoice numbers"),
    "numbers.quote": t("Muster für Angebotsnummern", "Pattern of quote numbers"),
    "numbers.project": t("Muster für Projektnummern", "Pattern of project numbers"),
    "tax.small": t("Kleinunternehmer", "Small business"),
    "tax.until": t("Kleinunternehmer bis", "Small business until"),
    "tax.usual": t("Übliche Steuer in Prozent", "Usual tax in per cent"),
    "tax.every": t("Umsatzsteuer-Meldung", "VAT return"),
    "tax.paid": t("Steuer erst, wenn Kunden bezahlt haben", "Tax only once customers have paid"),
    "tax.later": t("Ein Monat mehr Zeit für die Meldung", "One more month for the return"),
    "tax.office.iban": t("Konto des Finanzamts", "Account of the tax office"),
    "tax.office.name": t("Finanzamt", "Tax office"),
    "tax.office.debit": t("Das Finanzamt bucht selbst ab", "The tax office takes it itself"),
    "advisor.name": t("Steuerberatung", "Tax advisor"),
    "advisor.office": t("Beraternummer", "Advisor number"),
    "advisor.client": t("Mandantennummer", "Client number"),
    "advisor.chart": t("Kontenrahmen", "Chart of accounts"),
    "advisor.start": t("Das Geschäftsjahr beginnt im Monat", "The business year starts in month"),
    "look.color": t("Farbe der Briefe", "Colour of letters"),
    "look.logo": t("Logo", "Logo"),
  };
  type Any = Record<string, any>;
  /** A detail in words. */
  function said(key: string, v: any): string {
    if (v === undefined || v === null || v === "" || v === 0) return "";
    if (typeof v === "boolean") return v ? t("ja", "yes") : t("nein", "no");
    if (key.endsWith(".iban")) return iban(v);
    if (key === "terms.rate") return exact(v);
    if (key === "terms.early") return v.rate ? t(`${num(v.rate)} % bis zum ${v.days}. Tag`, `${num(v.rate)}% within ${v.days} days`) : "";
    if (key === "reminders") return (v as Any[]).map((s, i) => `${i + 1}. ${t(`nach ${s.after} Tagen`, `after ${s.after} days`)}${s.fee ? ", " + exact(s.fee) : ""}${s.interest ? t(", mit Zinsen", ", with interest") : ""}`).join("\n");
    if (key === "look.logo") return t("ein anderes Bild", "another picture");
    return String(v);
  }
  /** Everything the change names that is different from now: a person says yes to all of it, so all of it is here. */
  const rows = $derived.by(() => {
    const out: { key: string; label: string; from: string; to: string }[] = [];
    const walk = (now: Any | undefined, next: Any, at: string) => {
      for (const [k, v] of Object.entries(next)) {
        const key = at + k;
        if (key === "alone") continue;
        if (v && typeof v === "object" && !Array.isArray(v) && !(key in names)) walk(now?.[k], v, key + ".");
        else {
          const from = said(key, now?.[k]), to = said(key, v);
          if (from !== to) out.push({ key, label: names[key] ?? key, from, to: to || t("leer", "empty") });
        }
      }
    };
    if (old) walk(old, to, "");
    const order = Object.keys(names); // where money and papers go stands first
    return out.sort((a, b) => order.indexOf(a.key) - order.indexOf(b.key));
  });
</script>

{#if !done}{#each rows as r (r.key)}<Change label={r.label} from={r.from} to={r.to} />{/each}{/if}
{#if to.alone}
  {#if p.kind !== "alone"}<ul>
      {#each alone as [k, name] (k)}{#if to.alone[k]}<li><Icon name="check" size={14} />{name}</li>{:else if to.alone[k] === false}<li><Icon name="x" size={14} />{t(`${name}: künftig wieder mit Rückfrage`, `${name}: I ask again from now on`)}</li>{/if}{/each}
    </ul>{/if}
  {#if alone.some(([k]) => to.alone[k])}<p class="t2"><Icon name="set" size={14} /> {t("Du kannst es jederzeit in den Einstellungen zurücknehmen.", "You can take it back in the settings at any time.")}</p>{/if}
{/if}

<style>
  p,
  li {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  ul {
    display: grid;
    gap: 6px;
    list-style: none;
  }
</style>
