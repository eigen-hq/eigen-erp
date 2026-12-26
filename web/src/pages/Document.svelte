<script lang="ts">
  // One quote or invoice: the paper itself, and beside it how it stands and
  // the one thing to do next.
  import { data, day, Doing, fileURL, go, shortDay, t, talk, tell, wrong, titled, type Proposal as P } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Log from "@cell/app/Log.svelte";
  import Menu, { type Item } from "@cell/app/Menu.svelte";
  import Proposal from "@cell/app/Proposal.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { here } from "../here.svelte.ts";
  import { about, api, called, eur, exact, kindOf, may, plural, plus, stands, today, unbroken } from "../lib.ts";
  import Along from "../parts/Along.svelte";
  import Brought from "../parts/Brought.svelte";
  import Asked from "../parts/Asked.svelte";
  import Dot from "../parts/Dot.svelte";
  import Job from "../parts/Job.svelte";
  import Life, { type Step } from "../parts/Life.svelte";
  import AskSheet from "../parts/AskSheet.svelte";
  import Mails from "../parts/Mails.svelte";
  import MailSheet from "../parts/MailSheet.svelte";
  import PaidSheet from "../parts/PaidSheet.svelte";
  import Paper, { type Change } from "../parts/Paper.svelte";
  import DeliverySheet from "../parts/DeliverySheet.svelte";
  import OrderSheet from "../parts/OrderSheet.svelte";
  import PartSheet from "../parts/PartSheet.svelte";
  import ReminderSheet from "../parts/ReminderSheet.svelte";
  import YesSheet from "../parts/YesSheet.svelte";

  let { id }: { id: number } = $props();
  const read = data(() => api.getDocument({ id, page: true }), ["document", "payment", "reminder", "partner", "setting", "link", "reply", "post"]);
  // What came back from the customer waits here too, not only on the desk.
  const desk = data(async () => (may.change ? await api.listProposals({}) : { proposals: [] }) as { proposals: P[] }, ["proposal"]);
  // Said yes to, and not on its way yet: it can still be stopped here.
  const timed = data(async () => (may.change ? await api.listProposals({ ref: `document/${id}`, state: "timed" }) : { proposals: [] }) as { proposals: P[] }, ["proposal"]);
  const d = $derived(read.value?.id === id ? read.value : undefined);
  titled(() => d && [d.number ? called(d) : kindOf(d), d.doc.buyer?.name].filter(Boolean).join(", "));
  $effect(() => {
    talk.ref = `document/${id}`;
    return () => (talk.ref = "");
  });

  // A draft saves itself a moment after the last key.
  let pending: Change = {}, timer: ReturnType<typeof setTimeout> | undefined, saving = $state(false);
  function change(c: Change) {
    pending = { ...pending, ...c };
    saving = true;
    clearTimeout(timer);
    timer = setTimeout(save, "lines" in c || "title" in c || "intro" in c || "outro" in c ? 700 : 0);
  }
  // One after the other. True once all that was typed is stored, also what was on its way already.
  let under: Promise<boolean> | undefined;
  function save() {
    clearTimeout(timer);
    return after(put);
  }
  function after(step: () => Promise<boolean>) {
    const mine = (under ?? Promise.resolve(true)).then(async (ok) => (await step()) && ok);
    under = mine;
    void mine.then(() => under === mine && (under = undefined));
    return mine;
  }
  async function put() {
    const c = pending;
    if (!Object.keys(c).length) return true;
    pending = {};
    try {
      await api.updateDocument({ id, change: c });
      await read.again();
      return true;
    } catch (e) {
      wrong(e);
      await read.again();
      return false;
    } finally {
      if (!Object.keys(pending).length) saving = false;
    }
  }
  $effect(() => () => void save());
  // Stands in the same line: an invoice that is sent right after it carries the new address.
  const address = (party: object) =>
    void after(async () => {
      try {
        await api.savePartner({ id: d!.partner, change: { party } });
        await read.again();
        return true;
      } catch (e) {
        wrong(e);
        return false;
      }
    });

  let sheet = $state<"" | "send" | "paid" | "remind" | "ask" | "yes" | "order" | "delivery" | "cancel" | "part">("");
  let again = $state(false), quiet = $state(false);
  const doing = new Doing();
  const act = (f: () => Promise<unknown>, said?: string) => doing.do(async () => (await f(), said && tell(said, { undo: true })));

  const draft = $derived(d?.state === "draft");
  const open = $derived(!!d && d.kind === "invoice" && d.state === "open");
  const rest = $derived(d ? Math.round((d.gross - d.paid) * 100) / 100 : 0);
  const paidOn = $derived(d?.payments.at(-1)?.day);
  const ready = $derived((desk.value?.proposals ?? []).filter((p) => (["returned", "saidYes", "saidNo", "pays"].includes(p.kind) && p.ref === `document/${id}`) || (p.kind === "question" && d?.replies.some((r) => p.ref === `reply/${r.id}`))));
  // What the customer said on their own page, or wrote.
  const said = $derived(d?.replies.find((r) => r.kind === d.state)), asked = $derived(d?.replies.filter((r) => (r.kind === "question" || r.kind === "withdrawn" || r.kind === "mail") && !ready.some((p) => p.input.reply === r.id)) ?? []);
  // What a quote was billed with so far, and the invoice over all of it.
  const bills = $derived(d?.kind === "quote" ? d.related.filter((r) => r.kind === "invoice" && r.state !== "cancelled") : []);
  const last = $derived(bills.find((r) => r.step !== "part")), waits = $derived(bills.find((r) => r.state === "draft"));
  const whole = $derived(d?.job?.whole ?? d?.agreed?.gross ?? d?.gross ?? 0), left = $derived(whole - (d?.job?.billed ?? 0) - (d?.job?.drafts ?? 0));
  // Parts that were asked for and not paid in full: the final invoice asks for the rest.
  const short = $derived(d?.step === "final" && draft ? (d.doc.before ?? []).filter((e) => e.open).map((e) => e.number) : []);
  const wanted = $derived((d?.agreed?.chosen ?? []).map((n) => d?.doc.lines[n - 1]?.title).filter(Boolean));
  let answers = $state<Record<number, string>>({});
  const share = () =>
    doing.do(async () => {
      await navigator.clipboard.writeText(d!.link!.url ?? (await api.openLink({ id })).link!.url!);
      tell(t("Kopiert. Wer den Link hat, kann das Papier öffnen.", "Copied. Whoever has the link can open the paper."));
    });
  // Wrong, and with the customer already: the right one is written as a draft, and with the yes that sends it the old one is cancelled.
  const wrongOne = $derived(may.change && !!d && d.kind === "invoice" && (d.state === "open" || d.state === "paid") && !d.merged && !d.brought);
  const correct = () => (d!.step === "final" ? ((again = true), (sheet = "cancel")) : void act(async () => go("/income/" + (await api.correctInvoice({ id })).id)));
  // The right one goes to whoever got the wrong one: nothing is left to look up, so the yes stands beside the paper.
  const fix = $derived(may.change && draft && !!d?.takes?.along && !!d.takes.to && d.takes.to === d.mail.to);
  // They pressed, and it says what the old one said; or it comes to so much else that a slip of the finger is likelier.
  let still = $state(false), far = $state(0);
  const mail = () => void save().then(() => (sheet = "send"));
  const send = () =>
    fix
      ? act(async () => {
          if (!(await save())) return;
          const { gross, takes } = d!;
          if ((still = !!takes?.same)) return document.querySelector<HTMLElement>(".sheet .qty input")?.focus();
          if (far !== gross && (gross > takes!.gross * 2 || gross < takes!.gross / 2)) return void (far = gross);
          const out = await api.sendDocument({ id });
          // They may have pressed before the new sum was there to see.
          tell(t(`Die Rechnung über ${exact(out.gross)} ist unterwegs an ${out.sentTo}.`, `The invoice for ${exact(out.gross)} is on its way to ${out.sentTo}.`));
        })
      : mail();
  // What one could say about it. One sentence is enough: the agent changes it and lays the mail out for the yes.
  const idea = $derived.by(() => {
    const { unit, qty = 0, price = 0 } = (wrongOne || fix) && d ? (d.doc.lines[0] ?? {}) : {};
    const less = (n: number) => Number((n * 0.8).toPrecision(1)); // a round number that could be true
    if (unit === "hour" && qty > 2) return t(`Es waren nur ${plural(less(qty), ["Stunde", "Stunden"], ["", ""])}`, `It was only ${plural(less(qty), ["", ""], ["hour", "hours"])}`);
    return price > 0 ? t(`Vereinbart waren ${about(less(price))}`, `We agreed on ${about(less(price))}`) : "";
  });
  $effect(() => {
    if (idea) here.ideas = [idea];
    return () => (here.ideas = []);
  });
  const st = $derived(d && stands({ ...d, paidOn, reminded: d.reminders.length || undefined }));

  const steps = $derived.by((): Step[] => {
    if (!d) return [];
    const sent = d.sentAt ?? d.issuedAt;
    const first: Step[] = d.brought ? [{ label: t("Im alten Programm geschrieben", "Written in the old program"), sub: day(d.day), state: "done" }] : [
      { label: t("Geschrieben", "Written"), sub: day(d.at), state: draft ? "now" : "done" },
      { label: d.sentAt || !d.issuedAt ? t("Verschickt", "Sent") : t("Ausgestellt", "Issued"), sub: sent ? day(sent) + (d.sentTo ? t(`, an ${d.sentTo}`, `, to ${d.sentTo}`) : "") : undefined, state: sent ? "done" : "next" },
      ...(d.back ? [{ label: t("Kam nicht an", "Did not arrive"), sub: { gone: t("Die Adresse gibt es nicht", "There is no such address"), full: t("Das Postfach ist voll", "The mailbox is full") }[d.back] ?? t("Der Mailserver dort hat sie abgelehnt", "The mail server there refused it"), state: "warn" as const }] : []),
    ];
    if (d.kind === "cancellation") return first;
    if (d.kind === "quote") {
      return [
        ...first,
        ...(d.askedAt ? [{ label: t("Nachgefragt", "Asked again"), sub: day(d.askedAt), state: "done" as const }] : []),
        { label: d.state === "declined" ? (said ? t("Vom Kunden abgelehnt", "Declined by the customer") : t("Abgelehnt", "Declined")) : d.state === "accepted" ? (said ? t("Vom Kunden angenommen", "Accepted by the customer") : t("Angenommen", "Accepted")) : t("Antwort", "Answer"), sub: said ? day(said.at) + (said.name ? t(`, durch ${said.name}`, `, by ${said.name}`) : "") + (wanted.length ? t(`, mit ${wanted.join(", ")}`, `, with ${wanted.join(", ")}`) : "") : wanted.length ? t(`mit ${wanted.join(", ")}`, `with ${wanted.join(", ")}`) : d.state === "sent" && d.due ? t(`gültig bis ${shortDay(d.due)}`, `valid until ${shortDay(d.due)}`) : undefined, state: d.state === "accepted" || d.state === "declined" ? "done" : d.state === "sent" ? "now" : "next" },
        ...(d.state === "declined" ? [] : [{ label: t("Abgerechnet", "Billed"), sub: !bills.length ? undefined : last ? called(last) : t(`${exact(d.job?.billed ?? 0)} von ${exact(whole)}`, `${exact(d.job?.billed ?? 0)} of ${exact(whole)}`), state: last && last.state !== "draft" ? ("done" as const) : bills.length ? ("now" as const) : d.state === "accepted" ? ("now" as const) : ("next" as const) }]),
      ];
    }
    if (d.state === "cancelled") return [...first, { label: t("Storniert", "Cancelled"), state: "done" }];
    if (d.state === "merged") return [...first, { label: t("In der Schlussrechnung enthalten", "Part of the final invoice"), sub: d.paid > 0 ? t(`${exact(d.paid)} waren schon da`, `${exact(d.paid)} had come`) : undefined, state: "done" }];
    // Reminders come after the day it was due, in the order it happened.
    const due: Step[] = [{ label: d.late || d.reminders.length ? t("War fällig", "Was due") : t("Fällig", "Due"), sub: d.due ? day(d.due) : undefined, state: d.late ? "warn" : d.state === "paid" ? "done" : open ? "now" : "next" }];
    if (d.state === "lost") return [...first, { label: t("Aufgegeben", "Given up"), sub: d.given ? t(`${exact(d.given)}, die Steuer daraus holt ihr euch zurück`, `${exact(d.given)}, you get the tax in it back`) : undefined, state: "done" }];
    return [
      ...first,
      ...(d.reminders.length ? due : []),
      ...d.reminders.map((r): Step => ({ label: r.level === 1 ? t("Erinnert", "Reminded") : t(`Zum ${r.level}. Mal erinnert`, `Reminded ${r.level} times`), sub: day(r.day), state: "done" })),
      ...(d.reminders.length || d.state === "paid" ? [] : due),
      { label: t("Bezahlt", "Paid"), sub: d.state === "paid" && paidOn ? day(paidOn) : d.paid > 0 ? t(`${eur(d.paid)} sind da`, `${eur(d.paid)} have come`) : undefined, state: d.state === "paid" ? "done" : "next" },
    ];
  });

  const job = $derived(d?.kind === "quote" && d.state === "accepted"); // its next step is an invoice, the PDF is history
  const more = $derived.by((): Item[] => {
    if (!d) return [];
    const copy = (kind?: "quote" | "invoice") => act(async () => go("/income/" + (await api.copyDocument({ id, kind })).id));
    const l: Item[] = [];
    if (d.brought) {
      if (d.late) l.push({ label: t("Eine Woche nicht erinnern", "No reminder for a week"), press: () => act(() => api.waitWithReminder({ id, until: plus(today(), 7) }), t("Gut, ich warte noch.", "All right, I will wait.")) });
      if (open) l.push({ label: t("Kommt nicht mehr", "It will not come"), hint: t("Ich höre auf, daran zu erinnern.", "I stop reminding about it."), press: () => act(() => api.writeOff({ id }), t("Aufgegeben.", "Given up.")) });
      if (d.state === "lost") l.push({ label: t("Es kam doch noch Geld", "Money came after all"), press: () => (sheet = "paid") });
      if (open && !d.payments.length && !d.reminders.length) l.push("-", { label: t("Hier wieder wegnehmen", "Take it away here"), hint: t("Im alten Programm bleibt sie.", "It stays in the old program."), bad: true, press: () => act(async () => (await api.removeBrought({ id }), await go("/income")), t("Weggenommen.", "Taken away.")) });
      return l;
    }
    if (d.kind === "quote" && d.state === "accepted" && bills.length && !last && left > 0.01) l.push({ label: t("Noch einen Abschlag verlangen", "Ask for one more part"), press: () => (sheet = "part") });
    if (job && d.pdf) l.push({ label: t("PDF öffnen", "Open the PDF"), press: () => window.open(fileURL(d!.pdf!), "_blank", "noopener") });
    if (draft) l.push({ label: t("Fertigstellen, ohne zu senden", "Finish without sending"), hint: t("Bekommt eine Nummer und ein PDF.", "It gets a number and a PDF."), press: () => act(() => api.issueDocument({ id })) });
    if (draft && d.kind === "invoice" && !d.paid) {
      if (d.step) l.push({ label: t("Doch eine gewöhnliche Rechnung", "Make it a usual invoice"), press: () => change({ step: "" }) });
      if (d.step !== "part") l.push({ label: t("Als Abschlag schreiben", "Make it a progress invoice"), hint: t("Für eine Arbeit, die noch nicht fertig ist.", "For work that is not finished yet."), press: () => change({ step: "part" }) });
      if (d.step !== "final") l.push({ label: t("Als Schlussrechnung schreiben", "Make it the final invoice"), hint: t("Zieht ab, was auf Abschläge bezahlt wurde.", "Takes off what was paid on progress invoices."), press: () => change({ step: "final" }) });
    }
    if (draft && !d.step && !d.takes) l.push({ label: d.kind === "quote" ? t("Lieber eine Rechnung", "Make it an invoice") : t("Lieber ein Angebot", "Make it a quote"), press: () => change({ kind: d.kind === "quote" ? "invoice" : "quote" }) });
    if (d.kind === "quote" && d.state === "sent" && d.sentAt) l.push({ label: t("Nachfragen", "Ask about it"), hint: d.askedAt ? t("Du hast schon einmal gefragt.", "You have asked once already.") : t("Eine freundliche Mail, falls es untergegangen ist.", "A kind mail, in case it got buried."), press: () => (sheet = "ask") });
    if (job && !said) l.push({ label: t("Auftrag bestätigen", "Confirm the order"), hint: t("Mit einer Auftragsbestätigung.", "With a written confirmation."), press: () => (sheet = "order") });
    if (job || (d.kind === "invoice" && !draft && d.state !== "cancelled")) l.push({ label: t("Lieferschein schreiben", "Write a delivery note"), hint: t("Ohne Preise, zum Unterschreiben.", "Without prices, to be signed."), press: () => (sheet = "delivery") });
    if (!draft && d.kind !== "cancellation") l.push({ label: t("Erneut senden", "Send again"), press: () => (sheet = "send") });
    if (d.kind !== "cancellation") l.push({ label: t("Als Vorlage nehmen", "Use as a template"), press: () => copy() });
    if (d.link) l.push({ label: t("Link für den Kunden kopieren", "Copy the customer's link"), hint: t("Damit öffnet er das Papier ohne Anmeldung.", "It opens the paper without signing in."), press: share });
    if (d.link?.url) l.push({ label: t("Link zurückziehen", "Take the link back"), hint: t("Die Seite geht dann nicht mehr auf.", "The page no longer opens then."), press: () => act(() => api.closeLink({ id }), t("Der Link führt nirgends mehr hin.", "The link leads nowhere now.")) });
    if (d.kind === "invoice" && open && d.late) l.push({ label: t("Eine Woche nicht erinnern", "No reminder for a week"), press: () => act(() => api.waitWithReminder({ id, until: plus(today(), 7) }), t("Gut, ich warte noch.", "All right, I will wait.")) });
    if (open) l.push("-", { label: t("Kommt nicht mehr", "It will not come"), hint: t("Ich höre auf, daran zu erinnern.", "I stop reminding about it."), press: () => act(() => api.writeOff({ id }), t("Aufgegeben.", "Given up.")) });
    if (d.state === "lost") l.push({ label: t("Es kam doch noch Geld", "Money came after all"), press: () => (sheet = "paid") });
    if (d.kind === "invoice" && !draft && d.state !== "cancelled" && !d.merged) l.push({ label: t("Stornieren", "Cancel the invoice"), hint: t("Wenn es sie gar nicht geben sollte.", "When it should not exist at all."), press: () => ((again = false), (sheet = "cancel")), bad: true });
    if (draft && d.takes) l.push("-", { label: t("Doch nicht korrigieren", "Do not correct it after all"), hint: t(`Die Rechnung ${d.takes.number} bleibt, wie sie ist.`, `Invoice ${d.takes.number} stays as it is.`), press: () => act(async () => (await api.deleteDraft({ id }), await go("/income/" + d!.takes!.id)), t("Gut, sie bleibt, wie sie war.", "All right, it stays as it was.")) });
    else if (draft) l.push("-", { label: t("Entwurf löschen", "Delete the draft"), bad: true, press: () => act(async () => (await api.deleteDraft({ id }), await go("/income")), t("Gelöscht.", "Deleted.")) });
    return l;
  });

  // What is missing leads to where it is written: one press, also for who only hears the page.
  type Gap = NonNullable<typeof d>["gaps"][number];
  const spots: Record<string, string> = {
    "buyer-name": ".to input",
    "buyer-address": ".to .who + input + input",
    "when-done": ".span input[type=date]",
    "no-lines": ".what textarea",
    "line-title": ".what textarea",
    "line-qty": ".qty input",
    "line-vat": ".vat select",
  };
  const spot = (g: Gap) => spots[g.name] && (g.line ? `.sheet tbody tr:nth-child(${g.line}) ` : ".sheet ") + spots[g.name];
  /** While one writes, the list of what is missing never gets shorter in height: on a phone the paper stands below it. */
  const steady = (el: HTMLElement) => {
    let wide = 0, tall = 0;
    const o = new ResizeObserver(() => {
      if (el.offsetWidth !== wide) ((wide = el.offsetWidth), (tall = 0), (el.style.minHeight = ""));
      tall = Math.max(tall, el.offsetHeight);
      el.style.minHeight = tall + "px";
    });
    o.observe(el);
    return () => (o.disconnect(), (el.style.minHeight = ""));
  };
  function lead(g: Gap) {
    const field = document.querySelector<HTMLElement>(spot(g) || "nothing");
    field?.scrollIntoView({ block: "center" });
    field?.focus({ preventScroll: true });
  }
</script>

<!-- Leaving the field first: what was just typed in it goes along. -->
<svelte:window onkeydown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && draft && may.change && !d?.gaps.length && !sheet && (e.preventDefault(), document.activeElement instanceof HTMLElement && document.activeElement.blur(), void send())} />

<div class="page">
  <a class="lk back" href="/income"><Icon name="back" size={14} />{t("Einnahmen", "Income")}</a>
  {#if read.fault && !d}<Fault fault={read.fault} again={read.again} />
  {:else if !d}<div class="desk"><div class="wait tall"></div><div class="wait"></div></div>
  {:else}
    <div class="desk">
      {#if d.brought}<Brought {d} />
      {:else}<Paper page={d.page!} doc={d.doc} partner={d.partner} usual={d.usual} like={d.like} edit={draft && may.change} wait={saving} {change} {address} />{/if}
      <aside>
        <div class="card now" {@attach draft && steady}>
          <div class="sum">
            <h1>{d.number ? called(d) : draft && d.takes ? t(`Korrektur zu ${d.takes.number}`, `Correction of ${d.takes.number}`) : kindOf(d)}</h1>
            <p class="t-num">{exact(open && d.paid > 0 ? rest : (d.agreed?.gross ?? d.gross))}</p>
            {#if draft && d.takes && Math.abs(d.takes.gross - d.gross) > 0.004}<p class="t2 small">{t(`statt ${exact(d.takes.gross)}`, `instead of ${exact(d.takes.gross)}`)}</p>{/if}
            <Dot tone={st!.tone} text={saving ? t("Wird gespeichert …", "Saving …") : st!.text} />
          </div>
          {#if draft && d.gaps.length && may.change}
            <div class="gaps">
              <b>{t("Bevor sie rausgeht", "Before it goes out")}</b>
              <ul>
                {#each d.gaps as g (g.name + (g.line ?? ""))}
                  <li>
                    {#if spot(g)}<button class="lead" onclick={() => lead(g)}>{g.says}</button>
                    {:else}{g.says}{#if g.where === "company"}{" "}<a class="lk" href="/settings">{t("Eintragen", "Enter it")}</a>{/if}{/if}
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
          {#if draft && may.change && !d.gaps.length && d.assumed?.includes("when") && d.doc.from}<p class="t2 small">{t(`Als Tag der Arbeit steht ${day(d.doc.from)} darauf. War es ein anderer, ändere ihn auf dem Papier.`, `It says the work was done ${day(d.doc.from)}. If it was another day, change it on the paper.`)}</p>{/if}
          {#if short.length}<p class="t2 small">{t(`Auf ${short.join(", ")} ist noch Geld offen. Kommt es, bevor diese Rechnung rausgeht, ziehe ich es ab. Sonst ist es hier enthalten.`, `Money is still open on ${short.join(", ")}. If it comes before this invoice goes out, I take it off. Otherwise it is included here.`)}</p>{/if}
          {#if fix}<p class="t2 small">{t(`Ändere auf dem Papier, was nicht stimmt. Dann bekommt ${d.takes!.to} die neue Rechnung und das Storno zu ${d.takes!.number} in einer Mail. Bis dahin gilt die alte.`, `Change on the paper what is wrong. Then ${d.takes!.to} gets the new invoice and the cancellation of ${d.takes!.number} in one mail. Until then the old one holds.`)}</p>
          {:else if draft && d.takes && may.change}<p class="t2 small">{t("Ändere, was nicht stimmt.", "Change what is wrong.")} {d.takes.along ? t(`Mit dem Senden wird ${d.takes.number} storniert, und der Kunde bekommt beides in einer Mail. Bis dahin gilt sie weiter.`, `Sending it cancels ${d.takes.number}, and the customer gets both in one mail. Until then that one holds.`) : t(`Mit dem Senden wird ${d.takes.number} storniert. Wer sie bekommen hat, erfährt das in einer eigenen Mail.`, `Sending it cancels ${d.takes.number}. Whoever got that one hears of it in a mail of its own.`)}</p>{/if}
          {#if fix && still && d.takes!.same}<p class="gaps" role="alert">{t("Auf dem Papier steht noch dasselbe wie vorher. Ändere zuerst, was nicht stimmt.", "The paper still says what it said before. Change first what is wrong.")}</p>
          {:else if fix && far === d.gross}<p class="gaps" role="alert">{t(`Das sind jetzt ${exact(d.gross)} statt ${exact(d.takes!.gross)}. Wenn das stimmt, drück noch einmal auf Senden.`, `That is ${exact(d.gross)} now instead of ${exact(d.takes!.gross)}. If it is right, press send once more.`)}</p>{/if}
          {#if d.correction}<p class="t2 small">{t("Sie wird gerade korrigiert. Solange die neue nicht verschickt ist, gilt diese hier.", "It is being corrected. As long as the new one has not been sent, this one holds.")}</p>{/if}
          <div class="acts">
            {#if d.correction}<a class="b p l" href="/income/{d.correction}"><Icon name="files" size={14} />{t("Korrektur ansehen", "See the correction")}</a>{/if}
            {#if !may.change}<!-- only to look at -->
            {:else if draft}
              <button class="b p l" disabled={d.gaps.length > 0 || doing.now} onclick={() => void send()}><Icon name="mail" size={14} />{fix ? t("Korrektur senden", "Send the correction") : t("Ansehen und senden", "Review and send")}</button>
              {#if fix}<button class="b l" disabled={d.gaps.length > 0 || doing.now} onclick={mail}>{t("Mail ansehen", "See the mail")}</button>{/if}
            {:else if d.kind === "quote" && d.state === "sent"}
              <button class="b l" class:p={!ready.length} disabled={doing.now} onclick={() => (d!.doc.lines.some((l) => l.optional) ? (sheet = "yes") : act(() => api.answerQuote({ id, yes: true }), t("Glückwunsch! Der Auftrag gehört euch.", "Congratulations! The job is yours.")))}><Icon name="check" size={14} />{t("Hat zugesagt", "They said yes")}</button>
              <button class="b l" disabled={doing.now} onclick={() => act(() => api.answerQuote({ id, yes: false }), t("Schade. Notiert.", "A pity. Noted."))}>{t("Hat abgesagt", "They said no")}</button>
            {:else if d.kind === "quote" && d.state === "accepted"}
              {#if waits ?? last}<a class="b p l" href="/income/{(waits ?? last)!.id}"><Icon name="files" size={14} />{waits ? t("Entwurf ansehen", "See the draft") : t("Zur Rechnung", "To the invoice")}</a>
              {:else}<button class="b p l" disabled={doing.now} onclick={() => act(async () => go("/income/" + (await api.billQuote({ id })).id))}><Icon name="files" size={14} />{bills.length ? t("Schlussrechnung schreiben", "Write the final invoice") : t("Rechnung daraus machen", "Turn it into an invoice")}</button>{/if}
              {#if !bills.length && left > 0.01}<button class="b l" onclick={() => (sheet = "part")}>{t("Abschlag verlangen", "Ask for a part")}</button>{/if}
            {:else if open && d.late}
              {#if d.reminders.some((r) => r.day === today())}<button class="b l" disabled><Icon name="check" size={14} />{t("Heute erinnert", "Reminded today")}</button>
              {:else}<button class="b l" class:p={!ready.length && !d.correction} onclick={() => (sheet = "remind")}><Icon name="bell" size={14} />{t("An die Zahlung erinnern", "Remind them")}</button>{/if}
              <button class="b l" onclick={() => (sheet = "paid")}>{t("Ist bezahlt", "It is paid")}</button>
            {:else if open}
              <button class="b l" onclick={() => (sheet = "paid")}>{t("Schon bezahlt", "Already paid")}</button>
            {/if}
            {#if d.pdf && (!job || !may.change) && !d.brought}<a class="b l" href={fileURL(d.pdf)} target="_blank" rel="noopener">PDF</a>{/if}
            {#if wrongOne && !d.correction}<button class="b l" disabled={doing.now} onclick={correct}>{t("Korrigieren", "Correct it")}</button>{/if}
            {#if more.length && may.change}<Menu label={t("Mehr", "More")} class="b l round" items={more}><Icon name="dots" size={16} /></Menu>{/if}
          </div>
        </div>
        {#each ready as p (p.id)}<section class="card ready"><Proposal {p} again={() => (desk.again(), read.again())} /></section>{/each}
        {#each timed.value?.proposals ?? [] as p (p.id)}<section class="card"><Proposal {p} again={() => (timed.again(), desk.again(), read.again())} /></section>{/each}
        {#if d.job}<div class="card"><Job j={d.job} /></div>{/if}
        <div class="card"><Life {steps} /></div>
        {#if draft && may.change}<div class="card"><Along {d} {change} /></div>{/if}
        {#each asked as r (r.id)}
          <div class="card ask">
            <b>{r.kind === "withdrawn" ? t("Der Kunde widerruft", "The customer withdraws") : r.kind === "mail" ? t("Der Kunde schreibt", "The customer writes") : t("Der Kunde fragt", "The customer asks")}</b>
            <Asked reply={r} />
            {#if r.kind !== "withdrawn" && !r.answeredAt && r.means !== "nothing" && may.change}
              <form onsubmit={(e) => (e.preventDefault(), act(() => api.answerQuestion({ reply: r.id, text: answers[r.id] }).then(() => tell(t("Die Antwort ist unterwegs.", "The answer is on its way.")))))}>
                <textarea class="in" rows="2" required aria-label={t("Deine Antwort", "Your answer")} placeholder={t("Deine Antwort", "Your answer")} bind:value={answers[r.id]}></textarea>
                <button class="b" disabled={doing.now}>{t("Antworten", "Answer")}</button>
              </form>
            {/if}
          </div>
        {/each}
        {#if d.payments.length || d.related.length || d.letters.length || d.project || d.link?.url || (!draft && d.doc.with?.length)}
          <div class="card with">
            {#if d.link?.url}<a class="row" href={d.link.url} target="_blank" rel="noopener"><Icon name="globe" size={16} /><span class="mid">{t("Seite des Kunden", "The customer's page")}<small>{d.link.accept ? t("Dort kann er annehmen, ablehnen oder fragen", "They can accept, decline or ask there") : t("So sieht er das Papier", "This is how they see the paper")}</small></span></a>{/if}
            {#each d.payments as p (p.id)}
              <a class="row" href={p.entry ? `/account?entry=${p.entry}` : undefined}><Icon name="card" size={16} /><span class="mid">{p.how === "cash" ? t("Bar bezahlt", "Paid in cash") : t("Auf dem Konto", "On the account")}<small>{day(p.day)}{p.early ? t(`, ${exact(p.early)} Skonto`, `, ${exact(p.early)} discount`) : ""}{p.carried ? t(", von der stornierten Rechnung", ", from the cancelled invoice") : ""}</small></span><b>{exact(p.sum)}</b></a>
            {/each}
            {#each d.related as r (r.id)}
              <a class="row" href="/income/{r.id}"><Icon name="files" size={16} /><span class="mid">{r.number ? unbroken(called(r)) : kindOf(r)}<small>{stands(r).text}</small></span><b>{exact(r.agreed || r.gross)}</b></a>
            {/each}
            {#each d.letters as l (l.id)}<a class="row" href={fileURL(l.file)} target="_blank" rel="noopener"><Icon name="files" size={16} /><span class="mid">{l.kind === "order" ? t("Auftragsbestätigung", "Order confirmation") : t("Lieferschein", "Delivery note")}<small>{day(l.day)}{l.sentTo ? t(`, an ${l.sentTo}`, `, to ${l.sentTo}`) : ""}</small></span></a>{/each}
            {#if !draft}{#each d.doc.with ?? [] as f (f.file)}<a class="row" href={fileURL(f.file)} target="_blank" rel="noopener"><Icon name="clip" size={16} /><span class="mid">{f.name.replace(/\.\w+$/, "")}<small>{t("Ging mit", "Went along")}</small></span></a>{/each}{/if}
            {#if d.project}<a class="row" href="/projects/{d.project}"><Icon name="todo" size={16} /><span class="mid">{t("Zum Projekt", "To the project")}{#if d.hours || d.costs}<small>{[d.hours && plural(d.hours, ["Stunde", "Stunden"], ["hour", "hours"]), d.costs && plural(d.costs, ["Beleg", "Belege"], ["bill", "bills"])].filter(Boolean).join(t(" und ", " and "))} {t("abgerechnet", "billed here")}</small>{/if}</span></a>{/if}
          </div>
        {/if}
        {#if d.mails.length}<div class="card sentout"><Mails mails={d.mails} name={kindOf(d)} /></div>{/if}
        {#if !draft}<details class="card"><summary>{t("Was damit passiert ist", "What happened with it")}</summary><Log ref="document/{id}" tables={["document", "payment", "reminder", "reply", "link", "letter", "post"]} limit={20} /></details>{/if}
      </aside>
    </div>

    {#if sheet === "send"}
      <MailSheet
        title={draft ? t(`${kindOf(d)} über ${exact(d.gross)} senden`, `Send the ${kindOf(d).toLowerCase()} of ${exact(d.gross)}`) : t(`${called(d)} erneut senden`, `Send ${called(d)} again`)}
        mail={d.mail}
        partner={d.partner}
        files={[kindOf(d) + ".pdf" + (d.kind === "quote" ? "" : t(", mit E-Rechnung darin", ", with the e-invoice inside")), ...(d.doc.with ?? []).map((f) => f.name), ...(draft && d.doc.sheet ? [t("Stundennachweis.pdf", "Timesheet.pdf")] : []), ...(d.takes?.along ? [t(`Storno zu ${d.takes.number}.pdf`, `Cancellation of ${d.takes.number}.pdf`)] : [])]}
        yes={t("Senden", "Send")}
        hint={draft && d.takes ? t(`Damit ist die Rechnung ${d.takes.number} storniert. Statt … setze ich beim Senden die neue Nummer ein.`, `This cancels invoice ${d.takes.number}. I fill in the new number for … when it goes out.`) : draft ? t("Statt … setze ich beim Senden die Nummer ein. Danach ändert sich nichts mehr.", "I fill in the number for … when it goes out. After that nothing changes any more.") : ""}
        onclose={() => (sheet = "")}
        send={async (m) => {
          const out = await api.sendDocument({ id, ...m });
          tell(t(`Ist unterwegs an ${out.sentTo}.`, `On its way to ${out.sentTo}.`));
        }}
      />
    {:else if sheet === "paid"}<PaidSheet ref="document/{id}" open={rest} what={called(d)} onclose={() => (sheet = "")} />
    {:else if sheet === "part"}<PartSheet quote={id} {whole} {left} usual={d.doc.down} onclose={() => (sheet = "")} />
    {:else if sheet === "ask"}<AskSheet {id} file="{kindOf(d)}.pdf" onclose={() => (sheet = "")} />
    {:else if sheet === "yes"}<YesSheet {id} doc={d.doc} onclose={() => (sheet = "")} />
    {:else if sheet === "order"}<OrderSheet {id} onclose={() => (sheet = "")} />
    {:else if sheet === "delivery"}<DeliverySheet {id} doc={d.doc} agreed={d.agreed?.chosen} onclose={() => (sheet = "")} />
    {:else if sheet === "remind"}<ReminderSheet documents={[id]} onclose={() => (sheet = "")} />
    {:else if sheet === "cancel"}
      <Sheet title={t(`${called(d)} stornieren?`, `Cancel ${called(d)}?`)} onclose={() => (sheet = "")}>
        <div class="stack">
          <p class="t2">{t("Eine Rechnung, die raus ist, darf man nicht mehr ändern. Deshalb schreibe ich eine Stornorechnung, die sie ganz aufhebt. Beide bleiben in den Büchern.", "An invoice that went out must not be changed. So I write a cancellation that takes it back in full. Both stay in the books.")}</p>
          {#if !d.correction}<label class="opt"><input type="checkbox" bind:checked={again} /><span>{t("Gleich eine neue anlegen, um sie zu berichtigen", "Also start a new one to correct it")}</span></label>{/if}
          {#if d.paid > 0}<p class="t2 small">{again || d.correction ? t(`Die ${exact(d.paid)}, die schon da sind, zählen dann für die neue.`, `The ${exact(d.paid)} that came in count for the new one.`) : t(`Die ${exact(d.paid)}, die schon da sind, gehen zurück. Ich lege sie zu den Zahlungen.`, `The ${exact(d.paid)} that came in go back. I put them with the payments.`)}</p>{/if}
          {#if d.sentAt}<label class="opt"><input type="checkbox" checked={!quiet} onchange={(e) => (quiet = !e.currentTarget.checked)} /><span>{t(`Das Storno an ${d.sentTo} senden`, `Send the cancellation to ${d.sentTo}`)}</span></label>{/if}
        </div>
        {#snippet foot()}
          <button
            class="b p l"
            disabled={doing.now}
            onclick={() =>
              doing.do(async () => {
                const out = await api.cancelInvoice({ id, again, quiet: quiet || !d.sentAt });
                sheet = "";
                tell(t("Storniert.", "Cancelled."));
                await go("/income/" + (out.draft ?? out.cancellation.id));
              })}>{t("Stornieren", "Cancel it")}</button
          >
          <button class="b l" onclick={() => (sheet = "")}>{t("Lieber nicht", "Not now")}</button>
        {/snippet}
      </Sheet>
    {/if}
  {/if}
</div>

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    justify-self: start;
    margin-bottom: 4px;
  }
  .desk {
    display: grid;
    grid-template-columns: minmax(0, 820px) minmax(17.5rem, 1fr);
    gap: 24px;
    align-items: start;
  }
  .wait {
    height: 220px;
  }
  .wait.tall {
    height: 900px;
  }
  aside {
    position: sticky;
    top: 72px;
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  .now {
    display: grid;
    gap: 18px;
  }
  .sum {
    display: grid;
    gap: 4px;
  }
  h1 {
    color: var(--t2);
    font-size: var(--t-body);
    font-weight: 500;
  }
  .gaps {
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  .gaps ul {
    margin-top: 6px;
    display: grid;
    gap: 6px;
    color: var(--t2);
  }
  .lead {
    min-height: 24px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    text-align: start;
    color: inherit;
    text-decoration: underline;
    text-decoration-color: color-mix(in oklab, currentColor 45%, transparent);
    text-underline-offset: 3px;
  }
  .lead:hover {
    color: var(--t1);
  }
  .with {
    padding: 8px;
  }
  .sentout {
    padding-block: 12px;
  }
  /* The paper itself lies beside it already. */
  .ready :global(.side) {
    grid-template-columns: minmax(0, 1fr);
  }
  .ready :global(.side .pic) {
    display: none;
  }
  .ask,
  .ask form {
    display: grid;
    gap: 12px;
  }
  .ask .b {
    justify-self: start;
  }
  .with small {
    display: block;
    color: var(--mute);
  }
  .with b {
    font-variant-numeric: tabular-nums;
    font-weight: 500;
  }
  .opt {
    display: flex;
    gap: 10px;
    align-items: flex-start;
  }
  .opt input {
    margin: 3px 0 0;
    accent-color: var(--ink);
  }
  summary {
    cursor: pointer;
    color: var(--t2);
    font-weight: 500;
  }
  @container (max-width: 61.25rem) {
    .desk {
      grid-template-columns: minmax(0, 1fr);
    }
    /* What is to be done first, then the paper, then all the rest. */
    aside {
      display: contents;
    }
    .now {
      order: -1;
    }
    aside > :global(:not(.now)) {
      order: 1;
    }
  }
</style>
