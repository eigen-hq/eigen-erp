<script lang="ts">
  // One bill: the paper on the left as it came, on the right what I read
  // from it. Everything there can be put right.
  import { data, day, Doing, go, t, talk, tell, wrong, titled } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Log from "@cell/app/Log.svelte";
  import Menu, { type Item } from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, days, exact, fullDay, iban, inCoin, may, type In, type Tone } from "../lib.ts";
  import Dot from "../parts/Dot.svelte";
  import Facts from "../parts/Facts.svelte";
  import Num from "../parts/Num.svelte";
  import Parts from "../parts/Parts.svelte";
  import PaidSheet from "../parts/PaidSheet.svelte";
  import Slip from "../parts/Slip.svelte";
  import Sum from "../parts/Sum.svelte";
  import Told from "../parts/Told.svelte";
  import TripSheet from "../parts/TripSheet.svelte";
  import Which from "../parts/Which.svelte";
  import Who from "../parts/Who.svelte";

  let { id }: { id: number } = $props();
  const read = data(() => api.getExpense({ id }), ["expense", "payment", "transfer", "partner"]);
  const e = $derived(read.value?.id === id ? read.value : undefined);
  /** There was no receipt, so the app wrote the paper: it has no number, and no tax comes back. */
  const own = $derived(!!e?.doc.noReceipt);
  titled(() => e && [e.doc.supplier?.name || (own ? e.doc.text : ""), e.doc.number].filter(Boolean).join(", "));
  const kinds = data(() => api.listCategories());
  const projects = data(() => api.listProjects({ state: "open" }), ["project"]);
  $effect(() => {
    talk.ref = `expense/${id}`;
    return () => (talk.ref = "");
  });
  type Change = In<"updateExpense">["change"];
  let pending: Change = {}, timer: ReturnType<typeof setTimeout> | undefined, saving = $state(false), to = $state<string>(), paid = $state(false), trip = $state(false);
  function change(c: Change, soon = false) {
    pending = { ...pending, ...c };
    saving = true;
    clearTimeout(timer);
    timer = setTimeout(save, soon ? 700 : 0);
  }
  async function save() {
    clearTimeout(timer);
    const c = pending;
    if (!Object.keys(c).length) return;
    pending = {};
    try {
      read.set(await api.updateExpense({ id, change: c }));
    } catch (x) {
      wrong(x);
      await read.again();
    } finally {
      saving = false;
    }
  }
  $effect(() => () => void save());

  /** What is printed, when it is not in euros. The euros are an estimate until someone or the account says. */
  const abroad = $derived(e?.doc.foreign);
  const guess = $derived(!!abroad && abroad.by !== "bank" && abroad.by !== "said");
  const splits = $derived(abroad?.splits ?? e?.doc.splits ?? []);
  const meal = $derived(splits.some((s) => s.category === "entertainment"));
  let parts = $state(false);
  const one = $derived(e && splits.length <= 1 && !parts ? splits[0] : undefined);
  const unread = $derived(!!e && !e.readBy);
  /** The discount as it stands on the paper: so much within so many days. Half of it is not saved yet. */
  let half = $state<{ rate?: number; days?: number }>({});
  const early = $derived({ rate: half.rate ?? e?.doc.early?.rate ?? 0, days: half.days ?? e?.doc.early?.days ?? 0 });
  function cut(x: { rate?: number; days?: number }) {
    half = { ...half, ...x };
    const none = !(x.rate ?? x.days);
    if (!none && !(early.rate && early.days)) return;
    change({ early: none ? { rate: 0, days: 0 } : { ...early } });
    half = {};
  }
  const off = $derived((e?.findings ?? []).filter((f) => !f.fine));
  const rest = $derived(e ? Math.round((e.gross - e.paid) * 100) / 100 : 0);
  const done = $derived(!!e && (rest <= 0 || e.how === "cash"));
  const st = $derived.by((): { text: string; tone: Tone } => {
    if (!e) return { text: "", tone: "" };
    if (saving) return { text: t("Wird gespeichert …", "Saving …"), tone: "mute" };
    if (e.state === "reading") return { text: t("Ich lese ihn gerade", "I am reading it"), tone: "mute" };
    if (e.state === "look") return { text: t("Bitte einmal ansehen", "Please have a look"), tone: "warn" };
    if (e.state === "gone") return { text: t("Aussortiert", "Set aside"), tone: "mute" };
    if (done) return { text: e.payments.at(-1) ? t(`Bezahlt ${day(e.payments.at(-1)!.day)}`, `Paid ${day(e.payments.at(-1)!.day)}`) : t("Bezahlt", "Paid"), tone: "ok" };
    if (e.pay?.sent) return { text: t("Bei der Bank abgeschickt", "Sent at the bank"), tone: "" };
    if (e.pay?.accounts) return { text: t("Welches Konto gilt?", "Which account counts?"), tone: "warn" };
    if (e.pay?.ready) return { text: t("Überweisung ist vorbereitet", "The transfer is prepared"), tone: "" };
    if (e.pay?.late) return { text: t(`${days(e.pay.late)} überfällig`, `${days(e.pay.late)} overdue`), tone: "warn" };
    if (e.pay?.printed) return { text: t("Ins Ausland zu überweisen", "To be transferred abroad"), tone: "" };
    if (e.how === "card") return { text: t("Geht von selbst vom Konto ab", "Leaves the account by itself"), tone: "mute" };
    return { text: e.due ? t(`Fällig ${day(e.due)}`, `Due ${day(e.due)}`) : t("Zu zahlen", "To pay"), tone: "" };
  });
  const ways: [string, string][] = [
    ["transfer", t("Überweisen", "Transfer")],
    ["card", t("Karte, Lastschrift", "Card, debit")],
    ["cash", t("Bar", "Cash")],
    ["person", t("Ausgelegt", "Advanced")],
  ];
  const taxes: [string, string][] = [
    ["19", "19 %"],
    ["7", "7 %"],
    ["none", t("ohne", "none")],
    ["reverse", t("schulden wir (§ 13b)", "owed by us (reverse charge)")],
    ["eu-goods", t("Ware aus der EU", "goods from the EU")],
    ["import", t("Einfuhrumsatzsteuer", "import VAT")],
  ];
  // The same for who may only look, as a list.
  const facts = $derived<([string, string] | false)[]>(
    !e ? [] : [
      !!e.name && [t("Von wem", "From whom"), e.name],
      !!e.doc.text && [t("Wofür", "What for"), e.doc.text],
      !!e.doc.meal?.occasion && [t("Anlass", "Occasion"), e.doc.meal.occasion],
      !!e.doc.meal?.guests && [t("Dabei waren", "Who took part"), e.doc.meal.guests],
      !!e.number && [t("Nummer", "Number"), e.number],
      !!e.day && [t("Vom", "Dated"), fullDay(e.day)],
      !!e.due && !done && [t("Fällig", "Due"), fullDay(e.due)],
      ...splits.map((x): [string, string] => [kinds.value?.categories.find((k) => k.key === x.category)?.name ?? t("Sonstiges", "Other"), (splits.length > 1 ? inCoin(x.gross ?? 0, e.doc.currency || "EUR") + ", " : "") + `${t("Steuer", "tax")} ${taxes.find((k) => k[0] === (x.tax || "none"))?.[1] ?? x.tax}`]),
      [t("Bezahlt wird er", "How it is paid"), ways.find((w) => w[0] === e.how)?.[1] ?? ""],
      e.how === "transfer" && !!e.doc.iban && ["IBAN", iban(e.doc.iban)],
      e.how === "person" && !!e.payer && [t("Ausgelegt hat", "Advanced by"), e.payer],
      !!e.project && [t("Projekt", "Project"), projects.value?.projects.find((p) => p.id === e.project)?.name ?? ""],
    ],
  );
  const doing = new Doing();
  const act = (f: () => Promise<unknown>, said?: string) => doing.do(async () => (await save(), await f(), said && tell(said, { undo: true })));
  const more = $derived<Item[]>([
    ...(e && !done && e.state === "ok" ? [{ label: t("Ist schon bezahlt", "It is already paid"), press: () => void (paid = true) }] : []),
    ...(e?.state === "ok" && off.some((f) => f.code === "no-occasion") ? [{ label: t("Ohne Angaben lassen", "Leave it without"), hint: t("Das Finanzamt erkennt die Bewirtung dann nicht an.", "The tax office will not accept the meal then."), press: () => act(() => api.acceptExpense({ id }), t("Gut, ich frage nicht mehr.", "Fine, I will not ask again.")) }] : []),
    { label: t("Gehört nicht hierher", "Does not belong here"), hint: t("Doppelt, privat oder kein Beleg.", "Twice, private or not a bill."), press: () => act(async () => (await api.discardExpense({ id }), await go("/expenses")), t("Aussortiert.", "Set aside.")), bad: true },
  ]);
</script>

<div class="page">
  <a class="lk back" href="/expenses"><Icon name="back" size={14} />{t("Ausgaben", "Expenses")}</a>
  {#if read.fault && !e}<Fault fault={read.fault} again={read.again} />
  {:else if !e}<div class="desk"><div class="wait tall"></div><div class="wait"></div></div>
  {:else}
    <div class="desk">
      {#if !e.pages.length && e.doc.gross}<Told {e} />{:else}<Slip pages={e.pages} name={e.name} />{/if}
      <aside>
        <div class="card now">
          <div class="sum">
            <h1>{e.name || (own && e.doc.text) || t("Neuer Beleg", "New bill")}</h1>
            <p class="t-num">{unread ? "…" : !guess ? exact(e.gross) : e.gross ? t(`etwa ${exact(e.gross)}`, `about ${exact(e.gross)}`) : inCoin(abroad!.gross, e.doc.currency)}</p>
            {#if abroad && e.gross}<p class="t2">{abroad.by === "bank" ? t(`${inCoin(abroad.gross, e.doc.currency)} auf dem Beleg, abgebucht in Euro`, `${inCoin(abroad.gross, e.doc.currency)} on the bill, charged in euros`) : guess && (e.how === "card" || e.how === "transfer") ? t(`${inCoin(abroad.gross, e.doc.currency)} auf dem Beleg. Was es kostet, sagt die Zahlung auf dem Konto.`, `${inCoin(abroad.gross, e.doc.currency)} on the bill. The payment on the account will tell what it costs.`) : t(`${inCoin(abroad.gross, e.doc.currency)} auf dem Beleg`, `${inCoin(abroad.gross, e.doc.currency)} on the bill`)}</p>{/if}
            <Dot tone={st.tone} text={st.text} />
            {#if e.from && !e.asked}<p class="t2 small">{t(`Abgegeben von ${e.from}`, `Handed in by ${e.from}`)}</p>{/if}
          </div>
          {#if e.call}<p class="off"><Icon name="info" size={16} /><span>{t("Die Nummer, die ich schon vorher kannte: ", "The number I knew before: ")}<a class="lk" href="tel:{e.call.replace(/[^+\d]/g, "")}">{e.call}</a></span></p>{/if}
          {#if e.asked && may.change}<p class="off"><Icon name="info" size={16} /><span>{t(`${e.from} hat ihn abgegeben und wird zuerst gefragt, was fehlt. Bis ${day(new Date(Date.parse(e.asked) + 3 * 864e5).toISOString())} warte ich darauf, dann frage ich dich.`, `${e.from} handed it in and is asked first for what is missing. I wait for that until ${day(new Date(Date.parse(e.asked) + 3 * 864e5).toISOString())}, then I ask you.`)}</span></p>{/if}
          {#each off as f (f.code)}<p class="off"><Icon name={f.stop ? "warn" : "info"} size={16} /><span>{f.says}{#if f.code === "twin" && f.seen}{" "}<a class="lk" href="/{f.seen.replace("expense/", "expenses/")}">{t("Den anderen ansehen", "See the other one")}</a>{/if}</span></p>{/each}
          {#if e.pay?.accounts && may.change}
            <Which accounts={e.pay.accounts} value={to ?? e.pay.accounts.best} pick={(x) => (to = x)} />
          {:else if e.how === "transfer" && !done && e.pay?.iban && e.doc.iban && iban(e.pay.iban) !== iban(e.doc.iban)}<p class="off"><Icon name="info" size={16} /><span>{t(`Das Geld geht an ${iban(e.pay.iban)}, nicht an das Konto auf der Rechnung. So ist es entschieden.`, `The money goes to ${iban(e.pay.iban)}, not to the account on the bill. That was decided.`)}</span></p>{/if}
          {#if e.pay?.saves && !e.pay.ready}<p class="off"><Icon name="info" size={16} /><span>{t(`Bis ${day(e.pay.early!)} bezahlt spart es ${exact(e.pay.saves)} Skonto.`, `Paid by ${day(e.pay.early!)} it saves ${exact(e.pay.saves)}.`)}</span></p>{/if}
          {#if e.pay?.missed}<p class="off"><Icon name="info" size={16} /><span>{t(`Eine Überweisung vom ${day(e.pay.missed)} steht nicht auf dem Kontoauszug. Schau bei der Bank nach, bevor du noch einmal bezahlst.`, `A transfer of ${day(e.pay.missed)} does not show on the bank statement. Look at your bank before you pay again.`)}</span></p>{/if}
          {#if e.pay?.stale && may.change}<p class="off"><Icon name="info" size={16} /><span>{t(`Eine Überweisung an ${iban(e.pay.stale)} war schon vorbereitet und gilt nicht mehr. Hast du sie bei der Bank schon abgeschickt?`, `A transfer to ${iban(e.pay.stale)} was prepared already and no longer counts. Have you sent it at the bank?`)} <a class="lk" href="/expenses?pay">{t("Dann sag es hier", "Then say so here")}</a></span></p>{/if}
          {#if e.state !== "gone" && !e.handed && may.change}<div class="acts">
            {#if e.state === "look" && !unread}<button class="b p l" disabled={doing.now} onclick={() => act(() => (e.findings.some((f) => f.code === "new-iban" && !f.fine) ? api.acceptAccount({ id }) : api.acceptExpense({ id })), t("Geprüft.", "Checked."))}><Icon name="check" size={14} />{e.findings.some((f) => f.code === "new-iban" && !f.fine) ? t("Konto stimmt", "It is right") : guess && e.gross && off.length === 1 ? t(`Mit ${exact(e.gross)} eintragen`, `Enter it as ${exact(e.gross)}`) : off.some((f) => f.code !== "claimed") ? t("Trotzdem in Ordnung", "It is right anyway") : t("Stimmt so", "That is right")}</button>
            {:else if e.pay?.accounts}<button class="b p l" disabled={doing.now || !(to ?? e.pay.accounts.best)} onclick={() => act(async () => (await api.chooseAccount({ bills: [id], iban: to ?? e.pay!.accounts!.best! }), await go("/expenses?pay")))}><Icon name="out" size={14} />{t("Dorthin überweisen", "Pay it there")}</button>
            {:else if e.state === "ok" && e.pay && !e.pay.ready && !e.pay.printed}<button class="b p l" disabled={doing.now} onclick={() => act(async () => (await api.preparePayments({ refs: [`expense/${id}`] }), await go("/expenses?pay")))}><Icon name="out" size={14} />{t("Überweisen", "Pay it")}</button>
            {:else if e.pay?.ready && !e.pay.sent}<a class="b p l" href="/expenses?pay"><Icon name="out" size={14} />{t("Zur Überweisung", "To the transfer")}</a>{/if}
            <Menu label={t("Mehr", "More")} class="b l round" items={more}><Icon name="dots" size={16} /></Menu>
          </div>{/if}
          {#if e.handed && may.change}<p class="mute small">{t("Der Beleg liegt schon bei der Steuerberatung. Änderungen schicke ich mit dem nächsten Monat nach.", "The tax advisor has this one already. Changes go with the next month.")}</p>{/if}
        </div>
        {#if e.trip}
          <div class="card form">
            <p class="ct">{t("Die Reise", "The trip")}</p>
            <p>{e.doc.text}</p>
            <ul class="lines">{#each e.trip.lines as l, i (i)}<li><span>{l.title}<small>{l.text}{#if l.sum}, {l.sum}{/if}</small></span><b>{l.is}</b></li>{/each}</ul>
            {#if e.project}<p class="t2">{t("Für", "For")} <a class="lk" href="/projects/{e.project}">{projects.value?.projects.find((p) => p.id === e.project)?.name ?? t("ein Projekt", "a project")}</a></p>{/if}
            {#if !e.handed && e.state !== "gone" && may.change}<div class="acts"><button class="b" onclick={() => (trip = true)}><Icon name="write" size={14} />{t("Reise ändern", "Change the trip")}</button></div>{/if}
          </div>
        {:else if e.state !== "reading" && !may.change}
          <div class="card form"><p class="ct">{t("Das steht darauf", "This is what it says")}</p><Facts rows={facts} /></div>
        {:else if e.state !== "reading"}
          <div class="card form">
            <p class="ct">{unread ? t("Was steht darauf?", "What does it say?") : e.readBy === "person" || e.readBy === "staff" ? t("Das ist eingetragen", "This is what was entered") : t("Das habe ich gelesen", "This is what I read")}</p>
            <div class="field"><span>{t("Von wem", "From whom")}</span><Who class="in" kind="supplier" label={t("Lieferant", "Supplier")} placeholder={t("Name", "Name")} value={e.name} picked={e.partner} pick={async (c) => change({ supplier: { name: c.customer?.name ?? (await api.getPartner({ id: c.partner })).partner.name } })} /></div>
            <label class="field"><span>{t("Wofür", "What for")}</span><input value={e.doc.text ?? ""} onchange={(x) => change({ text: x.currentTarget.value })} /></label>
            {#if meal}
              <label class="field"><span>{t("Worum ging es bei dem Essen?", "What was the meal about?")}</span><input value={e.doc.meal?.occasion ?? ""} placeholder={t("Neue Website für Lindgren", "New website for Lindgren")} onchange={(x) => change({ occasion: x.currentTarget.value })} /></label>
              <label class="field"><span>{t("Wer war dabei? Alle Namen, auch deiner", "Who took part? All names, yours too")}</span><input value={e.doc.meal?.guests ?? ""} placeholder={t("Anna Lindgren (Café Lindgren), …", "Anna Lindgren (Café Lindgren), …")} onchange={(x) => change({ guests: x.currentTarget.value })} /></label>
            {/if}
            <div class="two">
              <div class="field amount"><span>{t("Betrag", "Amount")}</span><Sum value={unread ? undefined : (abroad?.gross ?? e.gross)} currency={e.doc.currency || "EUR"} change={(v) => v && v !== (abroad?.gross ?? e.gross) && change({ gross: v }, true)} coin={(c) => change({ currency: c === "EUR" ? "" : c })} label={t("Betrag", "Amount")} /></div>
              {#if abroad && abroad.by !== "bank"}<div class="field"><span>{t("In Euro", "In euros")}</span><Num money value={guess ? undefined : e.gross} placeholder={e.gross ? t(`etwa ${exact(e.gross)}`, `about ${exact(e.gross)}`) : ""} change={(v) => (v ?? 0) !== (abroad.euros ?? 0) && change({ euros: v ?? 0 }, true)} label={t("In Euro", "In euros")} /></div>{/if}
              {#if !own}<label class="field"><span>{t("Nummer", "Number")}</span><input value={e.number ?? ""} onchange={(x) => change({ number: x.currentTarget.value })} /></label>{/if}
              <label class="field"><span>{t("Vom", "Dated")}</span><input type="date" value={e.day ?? ""} onchange={(x) => change({ date: x.currentTarget.value })} /></label>
              {#if e.how === "transfer"}<label class="field"><span>{e.due && !e.doc.due ? t("Fällig (angenommen)", "Due (assumed)") : t("Fällig", "Due")}</span><input type="date" value={e.due ?? ""} onchange={(x) => change({ due: x.currentTarget.value })} /></label>
                <div class="field wide"><span>{t("Skonto", "Discount for paying soon")}</span><div class="skonto"><Num late value={early.rate || undefined} change={(v) => cut({ rate: v ?? 0 })} label={t("Skonto in Prozent", "Discount in per cent")} /><span>{t("% in", "% within")}</span><Num late digits={0} value={early.days || undefined} change={(v) => cut({ days: v ?? 0 })} label={t("Tage für das Skonto", "Days for the discount")} /><span>{t("Tagen", "days")}</span></div></div>{/if}
              {#if one}
                <label class="field"><span>{t("Art", "Kind")}</span><select value={one.category || "other"} onchange={(x) => change({ category: x.currentTarget.value as Change["category"] })}>{#each kinds.value?.categories ?? [] as c (c.key)}<option value={c.key}>{c.name}</option>{/each}</select></label>
                {#if !own}<label class="field"><span>{t("Steuer darin", "Tax in it")}</span><select value={one.tax || "none"} onchange={(x) => change({ tax: x.currentTarget.value as Change["tax"] })}>{#each taxes as x (x[0])}<option value={x[0]}>{x[1]}</option>{/each}</select></label>{/if}
              {/if}
            </div>
            {#if !one}<Parts {splits} {taxes} kinds={kinds.value?.categories ?? []} currency={e.doc.currency || "EUR"} start={parts} change={(s) => change({ splits: s })} single={() => (parts = false)} />
            {:else if !own && !unread}<button type="button" class="b q sm split" onclick={() => (parts = true)}><Icon name="plus" size={14} />{t("Auf mehrere Teile aufteilen", "Split it into parts")}</button>{/if}
            <div class="field"><span>{t("Bezahlt wird er", "How it is paid")}</span><div class="seg" role="radiogroup" aria-label={t("Bezahlt wird er", "How it is paid")}>{#each ways as w (w[0])}<button type="button" role="radio" aria-checked={e.how === w[0]} onclick={() => change({ how: w[0] })}>{w[1]}</button>{/each}</div></div>
            {#if e.how === "transfer"}<label class="field"><span>IBAN</span><input value={(e.doc.iban ?? "").replace(/(.{4})(?=.)/g, "$1 ")} onchange={(x) => change({ iban: x.currentTarget.value })} /></label>{/if}
            {#if e.how === "person"}<div class="field"><span>{t("Wer hat ausgelegt?", "Who advanced it?")}</span><Who class="in" kind="staff" label={t("Wer hat ausgelegt?", "Who advanced it?")} placeholder={t("Name", "Name")} value={e.payer ?? ""} picked={e.person} pick={async (c) => change({ person: c.partner || (await api.savePartner({ change: { party: { name: c.customer!.name }, staff: true } })).partner.id })} /></div>{/if}
            {#if projects.value?.projects.length}<label class="field"><span>{t("Für ein Projekt", "For a project")}</span><select value={e.project ?? 0} onchange={(x) => change({ project: +x.currentTarget.value })}><option value={0}>{t("Keins", "None")}</option>{#each projects.value.projects as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>{/if}
          </div>
        {/if}
        {#if e.state !== "reading"}
          {#if e.payments.length}
            <div class="card with">{#each e.payments as p (p.id)}<a class="row" href={p.entry ? `/account?entry=${p.entry}` : undefined}><Icon name="card" size={16} /><span class="mid">{p.how === "cash" ? t("Bar bezahlt", "Paid in cash") : t("Vom Konto", "From the account")}<small>{day(p.day)}{p.early ? t(`, ${exact(p.early)} Skonto`, `, ${exact(p.early)} discount`) : ""}</small></span><b>{exact(p.sum)}</b></a>{/each}</div>
          {/if}
          <details class="card"><summary>{t("Was damit passiert ist", "What happened with it")}</summary><Log ref="expense/{id}" tables={["expense", "payment"]} limit={20} /></details>
        {/if}
      </aside>
    </div>
    {#if paid}<PaidSheet ref="expense/{id}" open={guess ? 0 : rest} what={t(`Der Beleg von ${e.name || "unbekannt"}`, `The bill from ${e.name || "somebody"}`)} out onclose={() => (paid = false)} />{/if}
    {#if trip && e.trip}<TripSheet {e} saved={(x) => x && read.set(x)} onclose={() => (trip = false)} />{/if}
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
    grid-template-columns: minmax(0, 1.25fr) minmax(340px, 1fr);
    gap: 24px;
    align-items: start;
  }
  .wait {
    height: 220px;
  }
  .wait.tall {
    height: 800px;
  }
  aside {
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  .now {
    display: grid;
    gap: 16px;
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
  .seg > button {
    padding: 0 10px; /* all four side by side */
  }
  .wide {
    grid-column: 1 / -1;
  }
  .skonto {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .skonto :global(.num) {
    width: 4.5em;
    text-align: right;
  }
  .lines li {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 9px 0;
  }
  .lines li + li {
    border-top: 1px solid var(--hl);
  }
  .lines span {
    flex: 1;
  }
  .lines small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .lines b {
    white-space: nowrap;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  .off {
    display: flex;
    gap: 12px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.5;
  }
  .off :global(svg) {
    margin-top: 2px;
  }
  .form {
    display: grid;
    gap: 14px;
  }
  .form .ct {
    margin-bottom: 0;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px 12px;
  }
  .split {
    justify-self: start;
  }
  .with {
    padding: 8px;
  }
  .with small {
    display: block;
    color: var(--mute);
  }
  summary {
    cursor: pointer;
    color: var(--t2);
    font-weight: 500;
  }
  @media (max-width: 32.5em) {
    .amount {
      grid-column: 1 / -1;
    }
  }
  @container (max-width: 53.75rem) {
    .desk {
      grid-template-columns: minmax(0, 1fr);
    }
    aside {
      order: -1;
    }
  }
</style>
