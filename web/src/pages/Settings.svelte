<script lang="ts">
  // How the office does things: the letterhead with the letter beside it,
  // what is usually agreed, and what goes out without asking.
  import { at, data, fileURL, go, t, upload, wrong } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Install from "@cell/app/Install.svelte";
  import Look from "@cell/app/Look.svelte";
  import Routines from "@cell/app/Routines.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, fullDay, iban, type In } from "../lib.ts";
  import Answers from "../parts/Answers.svelte";
  import Howto from "../parts/Howto.svelte";
  import Num from "../parts/Num.svelte";
  import Paper from "../parts/Paper.svelte";
  import Prices from "../parts/Prices.svelte";
  import Switch from "../parts/Switch.svelte";
  const read = data(() => api.getCompany({ page: true }), ["setting", "counter"]);
  const v = $derived(read.value), c = $derived(v?.company);
  type Change = In<"updateCompany">["change"];
  const monthly = $derived((c?.tax.every || "month") === "month");
  let byHand = $state(false);
  async function save(change: Change) {
    try {
      await api.updateCompany({ change });
    } catch (x) {
      wrong(x);
    }
    await read.again();
  }
  const parts: [string, string][] = [
    ["letter", t("Briefkopf", "Letterhead")],
    ["terms", t("Abmachungen", "Terms")],
    ["prices", t("Preise", "Prices")],
    ["reminders", t("Erinnerungen", "Reminders")],
    ["customers", t("Kunden", "Customers")],
    ["tax", t("Steuer", "Tax")],
    ["alone", t("Von selbst", "By itself")],
    ["look", t("Aussehen", "Look")],
  ];
  const on = $derived(parts.find((p) => at.path === "/settings/" + p[0])?.[0] ?? "letter");
  type Seller = NonNullable<Change["seller"]>;
  const fields: [keyof Seller, string, string?][] = [
    ["name", t("Name der Firma", "Name of the company"), "wide"],
    ["street", t("Straße", "Street"), "wide"],
    ["zip", t("PLZ", "Postcode")],
    ["city", t("Ort", "Town")],
    ["email", t("E-Mail", "E-mail"), "long"],
    ["website", t("Webseite", "Website"), "long"],
    ["phone", t("Telefon", "Phone")],
    ["contact", t("Wer unterschreibt", "Who signs")],
    ["taxNumber", t("Steuernummer", "Tax number")],
    ["vatId", t("USt-IdNr.", "VAT ID")],
    ["iban", "IBAN", "wide"],
    ["bank", t("Bank", "Bank")],
    ["bic", "BIC"],
    ["register", t("Handelsregister", "Company register"), "wide"],
    ["directors", t("Geschäftsführung", "Managing directors"), "wide"],
  ];
  // Where money and papers go, what leaves unseen and the numbers are an admin's to change.
  const locked = $derived(!!v?.admins?.length), who = $derived((v?.admins ?? []).slice(0, 3).join(t(" oder ", " or ")));
  // On a phone the tabs run out of the screen: the open one is moved into sight.
  const shows = (nav: HTMLElement) => {
    const b = nav.querySelectorAll("button")[parts.findIndex((p) => p[0] === on)];
    if (b) nav.scrollTo({ left: b.offsetLeft - (nav.clientWidth - b.offsetWidth) / 2 });
  };
  const missing = $derived(new Set((v?.gaps ?? []).map((g) => g.name)));
  const colors = ["#17181c", "#0f4c81", "#1f7a4d", "#7a1f3d", "#b4451c", "#6b4fa0", "#8a6d1d", "#0f7173"];
  let file = $state<HTMLInputElement>();
  const logo = async (l: FileList | null) => {
    if (!l?.[0]) return;
    try {
      await save({ look: { logo: (await upload(l[0])).id } });
    } catch (x) {
      wrong(x);
    }
  };
  const names = [t("Freundliche Erinnerung", "Friendly reminder"), t("Mahnung", "Second reminder"), t("Letzte Mahnung", "Last reminder")];
  const step = (i: number, x: Partial<NonNullable<typeof c>["reminders"][number]>) => save({ reminders: c!.reminders.map((r, n) => (n === i ? { ...r, ...x } : r)) });
  const number = async (kind: string, s: string) => {
    const n = Number(/(\d+)\D*$/.exec(s)?.[1]);
    if (!n) return read.again();
    try {
      await api.setNextNumber({ kind, next: n });
    } catch (x) {
      wrong(x);
    }
    await read.again();
  };
</script>

{#snippet only()}<small class="only"><Icon name="lock" size={14} />{t(`Das ändert nur ${who}.`, `Only ${who} can change this.`)}</small>{/snippet}

<div class="page">
  <header class="head">
    <h1 class="headline">{t("So arbeitet euer Büro.", "How your office works.")}</h1>
    <nav class="seg" aria-label={t("Einstellungen", "Settings")} {@attach shows}>{#each parts as p (p[0])}<button aria-pressed={on === p[0]} onclick={() => go("/settings/" + p[0])}>{p[1]}</button>{/each}</nav>
  </header>
  {#if read.fault && !v}<Fault fault={read.fault} again={read.again} />
  {:else if !v || !c}<div class="wait" style:height="420px"></div>
  {:else if on === "letter"}
    <div class="desk">
      <div class="stack">
        {#if v.gaps.length}<section class="card need"><p>{t("Damit Rechnungen gültig sind, fehlt noch:", "For invoices to be valid, this is still missing:")}</p><ul class="gaps">{#each v.gaps as g (g.name)}<li>{g.says}</li>{/each}</ul></section>{/if}
        <section class="card form">
          {#each fields as f (f[0])}<label class={["field", f[2], missing.has(f[0]) && "miss"]}><span>{f[1]}</span><input value={f[0] === "iban" ? (c.seller.iban ?? "").replace(/(.{4})(?=.)/g, "$1 ") : (c.seller[f[0]] ?? "")} readonly={locked && (f[0] === "iban" || f[0] === "email")} onchange={(e) => save({ seller: { [f[0]]: e.currentTarget.value.trim() } })} />{#if locked && (f[0] === "iban" || f[0] === "email")}{@render only()}{/if}</label>{/each}
        </section>
        <section class="card stack">
          <div class="field"><span>{t("Logo", "Logo")}</span>
            <div class="acts">{#if c.look.logo}<img class="logo" src={fileURL(c.look.logo)} alt="" />{/if}<button class="b" onclick={() => file?.click()}><Icon name="plus" size={14} />{c.look.logo ? t("Anderes Logo", "Another logo") : t("Logo auswählen", "Choose a logo")}</button>{#if c.look.logo}<button class="b q" onclick={() => save({ look: { logo: 0 } })}>{t("Weglassen", "Leave it out")}</button>{/if}<input bind:this={file} type="file" accept="image/png,image/svg+xml,image/jpeg" hidden onchange={(e) => logo(e.currentTarget.files)} /></div>
          </div>
          <div class="field"><span>{t("Farbe der Überschriften", "Color of the headlines")}</span>
            <div class="colors" role="radiogroup" aria-label={t("Farbe der Überschriften", "Color of the headlines")}>{#each colors as x (x)}<button role="radio" aria-checked={(c.look.color || "#17181c").toLowerCase() === x} aria-label={x} style:--c={x} onclick={() => save({ look: { color: x } })}></button>{/each}<label class="own" class:on={!!c.look.color && !colors.includes(c.look.color.toLowerCase())} style:--c={c.look.color || "#888888"}><input type="color" value={c.look.color || "#17181c"} aria-label={t("Eigene Farbe", "Your own color")} onchange={(e) => save({ look: { color: e.currentTarget.value } })} /><Icon name="plus" size={14} /></label></div>
          </div>
        </section>
      </div>
      <div class="hold">{#if v.page}<Paper page={v.page} />{/if}</div>
    </div>
  {:else if on === "terms"}
    <section class="card form three">
      <p class="ct">{t("Was gilt, wenn nichts anderes abgemacht ist", "What holds when nothing else is agreed")}</p>
      <div class="field"><span>{t("Tage zum Zahlen", "Days to pay")}</span><Num late digits={0} label={t("Tage zum Zahlen", "Days to pay")} value={c.terms.days} change={(n) => save({ terms: { days: n ?? 14 } })} /></div>
      <div class="field"><span>{t("Eine Stunde kostet", "An hour costs")}</span><Num late money label={t("Eine Stunde kostet", "An hour costs")} value={c.terms.rate || undefined} change={(n) => save({ terms: { rate: n ?? 0 } })} /></div>
      <div class="field"><span>{t("Angebote gelten (Tage)", "Quotes are good for (days)")}</span><Num late digits={0} label={t("Angebote gelten (Tage)", "Quotes are good for (days)")} value={c.quoteDays} change={(n) => save({ quoteDays: n ?? 30 })} /></div>
      <div class="field"><span>{t("Skonto in Prozent", "Early discount in per cent")}</span><Num late label={t("Skonto in Prozent", "Early discount in per cent")} value={c.terms.early?.rate || undefined} placeholder={t("keins", "none")} change={(n) => save({ terms: { early: n ? { rate: n, days: c.terms.early?.days || 7 } : { rate: 0, days: 0 } } })} /></div>
      {#if c.terms.early?.rate}<div class="field"><span>{t("bei Zahlung in (Tagen)", "when paid within (days)")}</span><Num late digits={0} label={t("bei Zahlung in (Tagen)", "when paid within (days)")} value={c.terms.early.days} change={(n) => save({ terms: { early: { rate: c.terms.early!.rate, days: n ?? 7 } } })} /></div>{/if}
    </section>
    <section class="card form three">
      <p class="ct">{t("Die nächsten Nummern", "The next numbers")}</p>
      {#each [["invoice", t("Rechnung", "Invoice")], ["quote", t("Angebot", "Quote")], ["project", t("Projekt", "Project")]] as [k, n] (k)}<label class="field"><span>{n}</span><input value={v.next[k as "invoice"]} readonly={locked} onchange={(e) => number(k!, e.currentTarget.value)} /></label>{/each}
      <details><summary>{t("Wie sie aufgebaut sind", "How they are built")}</summary><div class="form three">{#each [["invoice", t("Rechnung", "Invoice")], ["quote", t("Angebot", "Quote")], ["project", t("Projekt", "Project")]] as [k, n] (k)}<label class="field"><span>{n}</span><input value={c.numbers[k as "invoice"]} readonly={locked} onchange={(e) => save({ numbers: { [k!]: e.currentTarget.value.trim() } })} /></label>{/each}</div><p class="mute small">{t("{YYYY} ist das Jahr, {000} die laufende Nummer mit drei Stellen.", "{YYYY} is the year, {000} the running number with three digits.")}</p></details>
      {#if locked}<div class="wide">{@render only()}</div>{/if}
    </section>
    <section class="card"><label class="field"><span>{t("So enden eure Mails", "How your mails end")}</span><textarea rows="3" value={c.greeting} onchange={(e) => save({ greeting: e.currentTarget.value })}></textarea></label></section>
  {:else if on === "prices"}<Prices />
  {:else if on === "reminders"}
    <section class="card">
      <p class="ct">{t("Wenn eine Rechnung nicht bezahlt wird", "When an invoice is not paid")}</p>
      <ol class="steps">
        <li><i class="dot"></i><div><b>{t("Fällig", "Due")}</b><p class="t2 small">{t("Noch passiert nichts, manchmal braucht eine Bank ein paar Tage.", "Nothing happens yet, a bank sometimes takes a few days.")}</p></div></li>
        {#each c.reminders as r, i (i)}
          <li style:--i={i}><i class="dot n">{i + 1}</i>
            <div class="step"><b>{names[Math.min(i, 2)]}</b>
              <div class="form three">
                <div class="field"><span>{t("Nach (Tagen)", "After (days)")}</span><Num late digits={0} label={t("Nach (Tagen)", "After (days)")} value={r.after} change={(n) => step(i, { after: n ?? 7 })} /></div>
                <div class="field"><span>{t("Neue Frist (Tage)", "New deadline (days)")}</span><Num late digits={0} label={t("Neue Frist (Tage)", "New deadline (days)")} value={r.days} change={(n) => step(i, { days: n ?? 7 })} /></div>
                <div class="field"><span>{t("Gebühr", "Fee")}</span><Num late money label={t("Gebühr", "Fee")} value={r.fee || undefined} placeholder={t("keine", "none")} change={(n) => step(i, { fee: n ?? 0 })} /></div>
              </div>
              <Switch on={!!r.interest} change={(x) => step(i, { interest: x })} label={t("Verzugszinsen verlangen", "Ask for interest")} hint={t("So viel, wie das Gesetz erlaubt. Bei Firmen dazu einmal 40 €.", "As much as the law allows. For companies plus 40 € once.")} />
            </div>
            {#if c.reminders.length > 1}<button class="b q round sm" aria-label={t("Weglassen", "Leave it out")} onclick={() => save({ reminders: c.reminders.filter((_, n) => n !== i) })}><Icon name="x" size={12} /></button>{/if}
          </li>
        {/each}
        {#if c.reminders.length < 3}<li><i class="dot"></i><button class="b" onclick={() => save({ reminders: [...c.reminders, { after: 14, days: 7, interest: true }] })}><Icon name="plus" size={14} />{t("Noch eine Stufe", "One more step")}</button></li>{/if}
      </ol>
    </section>
  {:else if on === "customers"}
    <section class="card">
      <p class="ct">{t("Eine eigene Seite zu jedem Papier", "A page of their own for every paper")}</p>
      <Switch on={v.links} change={(x) => save({ online: { links: x ? "on" : "off" } })} label={t("Kunden dürfen Angebote online annehmen", "Customers may accept quotes online")} hint={t("In der Mail steht dann ein Link. Dort sehen sie das Papier ohne Anmeldung, nehmen an, fragen etwas oder finden alles zum Bezahlen.", "The mail then has a link. There they see the paper without signing in, accept, ask something or find all they need to pay.")} />
      {#if !v.links && !c.online.links}<p class="t2 small tip">{t("Noch aus, weil ich nicht weiß, ob man euer Büro von außen erreicht. Ich schalte es ein, sobald ich es sehe. Oder probier es selbst: einschalten, dir ein Angebot schicken und den Link am Handy ohne WLAN öffnen.", "Still off, because I do not know whether your office can be reached from outside. I switch it on once I see it. Or try it yourself: switch it on, send yourself a quote and open the link on your phone without wifi.")}</p>{/if}
    </section>
    {#if v.links}
      <section class="card">
        <label class="field"><span>{t("Eure Widerrufsbelehrung für Privatleute", "Your notice of withdrawal for private customers")}</span><textarea rows="5" value={c.online.withdrawal ?? ""} onchange={(e) => save({ online: { withdrawal: e.currentTarget.value.trim() } })}></textarea></label>
        <p class="mute small tip">{t("Wer privat online zusagt, kann meist 14 Tage lang widerrufen und muss das vorher lesen können. Sobald euer Text hier steht, dürfen auch Privatleute online annehmen und dort widerrufen. Einen passenden Text hat eure Kammer (HWK oder IHK). Bis dahin sagen sie per Mail zu.", "Private customers who accept online can usually withdraw for 14 days, and must be able to read so before. Once your text is here, they may accept online too, and withdraw there. Your chamber (HWK or IHK) has a text that fits. Until then they accept by mail.")}</p>
      </section>
    {/if}
    <Answers />
  {:else if on === "tax"}
    <section class="card form">
      <p class="ct">{t("Eure Steuerberatung", "Your tax advisor")}</p>
      <label class="field long"><span>{t("Name", "Name")}</span><input value={c.advisor.name ?? ""} onchange={(e) => save({ advisor: { name: e.currentTarget.value.trim() } })} /></label>
      <label class="field long"><span>{t("Dorthin gehen die Monate", "Where the months go")}</span><input type="email" value={c.advisor.email ?? ""} readonly={locked} onchange={(e) => save({ advisor: { email: e.currentTarget.value.trim() } })} /></label>
      {#if locked}<div class="wide">{@render only()}</div>{/if}
      <details class="wide"><summary>{t("Für DATEV, die Kanzlei nennt euch die Angaben", "For DATEV, your advisor tells you these")}</summary>
        <div class="form">
          <div class="field"><span>{t("Beraternummer", "Advisor number")}</span><Num late digits={0} label={t("Beraternummer", "Advisor number")} value={c.advisor.office || undefined} change={(n) => save({ advisor: { office: n ?? 0 } })} /></div>
          <div class="field"><span>{t("Mandantennummer", "Client number")}</span><Num late digits={0} label={t("Mandantennummer", "Client number")} value={c.advisor.client || undefined} change={(n) => save({ advisor: { client: n ?? 0 } })} /></div>
          <div class="field"><span>{t("Kontenrahmen", "Chart of accounts")}</span><div class="seg" role="radiogroup" aria-label={t("Kontenrahmen", "Chart of accounts")}>{#each ["03", "04"] as k (k)}<button role="radio" aria-checked={(c.advisor.chart || "03") === k} onclick={() => save({ advisor: { chart: k as "03" } })}>SKR {k}</button>{/each}</div></div>
        </div>
      </details>
    </section>
    <section class="card">
      <p class="ct">{t("Umsatzsteuer", "VAT")}</p>
      <Switch on={!!c.tax.small} change={(x) => save({ tax: { small: x } })} label={t("Wir sind Kleinunternehmer", "We are a small business")} hint={c.tax.small && c.tax.until ? t(`Bis zum ${fullDay(c.tax.until)}. Was ihr danach leistet, berechne ich mit Umsatzsteuer.`, `Until ${fullDay(c.tax.until)}. What you do after that I bill with VAT.`) : t("Auf Rechnungen steht dann keine Umsatzsteuer.", "Invoices then carry no VAT.")} />
      {#if c.tax.small && c.tax.until}<p class="small"><button class="lk" onclick={() => save({ tax: { small: true } })}>{t("Doch Kleinunternehmer bleiben", "Stay a small business after all")}</button></p>
      {:else if c.tax.small}<p class="small"><a class="lk" href="/years/{new Date().getFullYear()}">{t("Wie weit es bis zur Grenze ist, steht beim Jahr", "How far it is to the limit stands with the year")}</a></p>{/if}
      {#if !c.tax.small || c.tax.until}
        <div class="line"><span>{t("Meistens gilt", "Usually it is")}</span><div class="seg" role="radiogroup" aria-label={t("Meistens gilt", "Usually it is")}>{#each ["19", "7"] as k (k)}<button role="radio" aria-checked={(c.tax.usual || "19") === k} onclick={() => save({ tax: { usual: k as "19" } })}>{k} %</button>{/each}</div></div>
        <div class="line"><span>{t("Ans Finanzamt melden wir", "We report to the tax office")}</span><div class="seg" role="radiogroup" aria-label={t("Ans Finanzamt melden wir", "We report to the tax office")}>{#each [["month", t("jeden Monat", "every month")], ["quarter", t("jedes Vierteljahr", "every quarter")], ["never", t("einmal im Jahr", "once a year")]] as k (k[0])}<button role="radio" aria-checked={(c.tax.every || "month") === k[0]} onclick={() => save({ tax: { every: k[0] } })}>{k[1]}</button>{/each}</div></div>
        <Switch on={!!c.tax.paid} change={(x) => save({ tax: { paid: x } })} label={t("Erst zahlen, wenn der Kunde gezahlt hat", "Owed once the customer has paid")} hint={t("Das Finanzamt nennt es Ist-Versteuerung und muss es genehmigt haben.", "The tax office calls it Ist-Versteuerung and has to have approved it.")} />
        <Switch on={!!c.tax.later} change={(x) => save({ tax: { later: x } })} label={t("Einen Monat länger Zeit", "One month more time")} hint={monthly && c.tax.later ? t("Mit einer Dauerfristverlängerung. Dafür geht jedes Jahr bis zum 10. Februar ein Elftel der Umsatzsteuer vom Vorjahr voraus ans Finanzamt.", "With a standing extension (Dauerfristverlängerung). For it an eleventh of last year's VAT goes to the tax office ahead of time, by 10 February each year.") : t("Mit einer Dauerfristverlängerung.", "With a standing extension (Dauerfristverlängerung).")} />
        {#if monthly && c.tax.later && !c.advisor.email}<p class="small"><a class="lk" href="/months/{new Date().getFullYear() + (new Date().getMonth() > 9 ? 1 : 0)}-advance">{t("Zum Antrag und zur Sondervorauszahlung", "To the request and the special advance")}</a></p>{/if}
        {#if !c.advisor.email}
          <div class="line"><span>{t("Bezahlt wird", "It is paid")}</span><div class="seg" role="radiogroup" aria-label={t("Bezahlt wird", "It is paid")}><button role="radio" aria-checked={byHand || (!v.office.debit && !!v.office.iban)} onclick={() => (byHand = true)}>{t("per Überweisung", "by transfer")}</button><button role="radio" aria-checked={!byHand && !!v.office.debit} onclick={() => ((byHand = false), save({ tax: { office: { debit: true } } }))}>{t("das Finanzamt bucht ab", "the tax office takes it")}</button></div></div>
          {#if byHand || (!v.office.debit && v.office.iban)}<div class="form office">
            <label class="field"><span>{t("IBAN des Finanzamts", "IBAN of the tax office")}</span><input value={iban(v.office.iban ?? "")} autocomplete="off" onchange={(e) => save({ tax: { office: { iban: e.currentTarget.value.trim() } } })} /></label>
            <label class="field"><span>{t("Name des Finanzamts", "Name of the tax office")}</span><input value={v.office.name} onchange={(e) => save({ tax: { office: { name: e.currentTarget.value.trim() } } })} /></label>
          </div>{/if}
        {/if}
      {/if}
    </section>
    <Howto />
    <p class="mute small">{t("Will das Finanzamt eure Daten sehen, findest du sie", "When the tax office wants to see your data, you find it")} <a class="lk" href="/years/{new Date().getFullYear()}">{t("beim Jahr, ganz unten", "with the year, at the bottom")}</a>.</p>
  {:else if on === "alone"}
    <section class="card">
      <p class="ct">{t("Was ohne dein Ja rausgeht", "What goes out without your yes")}</p>
      <Switch on={!!c.alone.contracts} change={(x) => save({ alone: { contracts: x } })} label={t("Rechnungen aus Verträgen", "Invoices of contracts")} hint={t("Am vereinbarten Tag, so wie sie jedes Mal aussehen.", "On the agreed day, as they look every time.")} disabled={locked} />
      <Switch on={!!c.alone.reminders} change={(x) => save({ alone: { reminders: x } })} label={t("Die erste, freundliche Erinnerung", "The first, friendly reminder")} hint={t("Alles danach zeige ich dir weiter vorher.", "I still show you everything after that.")} disabled={locked} />
      <Switch on={!!c.alone.quotes} change={(x) => save({ alone: { quotes: x } })} label={t("Eine Nachfrage, wenn ein Angebot still bleibt", "A question when a quote stays quiet")} hint={t("Einmal je Angebot, nach einer Woche ohne Antwort.", "Once for each quote, after a week without an answer.")} disabled={locked} />
      <Switch on={!!c.alone.months} change={(x) => save({ alone: { months: x } })} label={t("Vollständige Monate an die Steuerberatung", "Complete months to the tax advisor")} hint={c.advisor.email ? t(`An ${c.advisor.email}.`, `To ${c.advisor.email}.`) : t("Dafür brauche ich ihre Adresse.", "I need their address for that.")} disabled={locked || (!c.advisor.email && !c.alone.months)} />
      {#if locked}{@render only()}{/if}
    </section>
    <section class="card always"><p class="ct">{t("Das mache ich immer selbst", "This I always do myself")}</p><ul>{#each [t("Belege lesen, prüfen und ablegen", "Read, check and file bills"), t("Zahlungen den Rechnungen zuordnen", "Match payments to invoices"), t("Fehlendes suchen und danach fragen", "Look for what is missing and ask for it"), t("Ausrechnen, ob das Geld reicht", "Work out whether the money lasts")] as x (x)}<li><Icon name="check" size={14} />{x}</li>{/each}</ul><p class="mute small">{t("Rückgängig machen kannst du es immer, unter Heute.", "You can always undo it, on Today.")}</p></section>
    <section class="card always"><p class="ct">{t("Und das nie ohne dich", "And this never without you")}</p><ul>{#each [t("Neue Rechnungen und Angebote verschicken", "Send new invoices and quotes"), t("Mahnen, sobald es ernst wird", "Send reminders once it gets serious"), t("Geld überweisen: das machst du bei deiner Bank", "Transfer money: you do that at your bank")] as x (x)}<li><Icon name="user" size={14} />{x}</li>{/each}</ul></section>
    <section class="card" id="routines">
      <h2 class="ct">{t("Feste Aufträge", "Standing orders")}</h2>
      <p class="t2 intro">{t("Das mache ich für dich immer wieder. Was ich finde, liegt dann auf Heute.", "I do this for you again and again. What I find is then on Today.")}</p>
      <Routines ideas={[t("Sag mir jeden Montag um 8, wer uns noch Geld schuldet und was diese Woche zu zahlen ist", "Tell me every Monday at 8 who still owes us money and what is to be paid this week"), t("Jeden Freitag um 15 Uhr: Welche Angebote sind noch ohne Antwort?", "Every Friday at 3 pm: which quotes have no answer yet?"), t("Am 1. jedes Monats: Was haben wir letzten Monat verdient, und wofür ging das Geld weg?", "On the 1st of every month: what did we earn last month, and where did the money go?")]} />
    </section>
  {:else}
    <section class="card"><Look /></section>
    <Install />
  {/if}
</div>

<style>
  .head .seg {
    justify-self: start;
    margin-top: 14px;
    max-width: 100%;
    border-radius: 1.125rem;
    overflow-x: auto;
  }
  .intro {
    margin-bottom: 14px;
  }
  .desk {
    display: grid;
    grid-template-columns: minmax(320px, 1fr) minmax(0, 1.15fr);
    gap: 24px;
    align-items: start;
  }
  .desk > .stack {
    gap: 12px;
  }
  .hold {
    position: sticky;
    top: 24px;
  }
  .form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 14px 12px;
    align-items: end;
  }
  .form.three {
    grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  }
  .form > :is(.ct, .wide, details) {
    grid-column: 1 / -1;
  }
  @container (max-width: 30rem) {
    .form > .long {
      grid-column: 1 / -1;
    }
  }
  .form .ct {
    margin: 0;
  }
  details .form {
    margin-top: 14px;
  }
  .only {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  input:read-only {
    color: var(--t2);
  }
  .tip {
    max-width: 68ch;
    margin-top: 10px;
  }
  .miss input {
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  .gaps {
    margin-top: 8px;
    color: var(--t2);
  }
  .logo {
    height: 40px;
    max-width: 140px;
    padding: 4px;
    border-radius: 6px;
    background: #fff;
    object-fit: contain;
  }
  .colors {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    padding: 3px;
  }
  .colors > * {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    background: var(--c);
    box-shadow: 0 0 0 1px var(--hl);
    color: #fff;
    cursor: pointer;
  }
  .colors > :is([aria-checked="true"], .on) {
    box-shadow:
      0 0 0 2px var(--surface),
      0 0 0 4px var(--ink);
  }
  .own input {
    position: absolute;
    width: 0;
    height: 0;
    opacity: 0;
  }
  .steps {
    display: grid;
  }
  .steps li {
    position: relative;
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    gap: 18px;
    padding-bottom: 28px;
  }
  .steps li:not(:last-child)::before {
    content: "";
    position: absolute;
    top: 30px;
    bottom: -2px;
    left: 15px;
    width: 2px;
    background: var(--hl);
  }
  .dot {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--field);
    font-style: normal;
    font-weight: 600;
    font-size: var(--t-sm);
  }
  .dot.n {
    background: color-mix(in srgb, var(--warn) calc(16% + var(--i) * 12%), var(--surface));
  }
  .step {
    display: grid;
    gap: 12px;
  }
  .steps b {
    font-weight: 600;
    line-height: 32px;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 20px;
    min-height: 52px;
  }
  .always ul {
    display: grid;
    gap: 10px;
    margin-bottom: 12px;
  }
  .always li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  summary {
    cursor: pointer;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  @container (max-width: 56.25rem) {
    .desk {
      grid-template-columns: minmax(0, 1fr);
    }
    .hold {
      position: static;
      order: -1;
    }
  }
  @container (max-width: 30rem) {
    .steps li {
      gap: 12px;
    }
  }
</style>
