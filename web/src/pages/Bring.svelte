<script lang="ts">
  // Coming over from another program: one list after the other. What is in it
  // is shown before anything lands here, and all of it goes back in one step.
  import { at, data, Doing, go, lastAct, shortDay, t, tell, upload, titled, type Me } from "@cell/app";
  import Drop from "@cell/app/Drop.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { onMount, tick } from "svelte";
  import { about, api, exact, one, plural, today, type In, type Out } from "../lib.ts";
  import Num from "../parts/Num.svelte";

  let { me }: { me: Me } = $props();

  type Found = Out<"readList">;
  type Row = Found["rows"][number];
  type Old = Out<"readInvoices">["invoices"][number];
  type Asked = In<"readList">;

  let from = $state.raw<Asked>({}); // the list, to be read again another way
  let old = $state.raw<Map<number, Old>>(); // papers instead of a list: what each says, by its row
  let v = $state.raw<Found>(), done = $state.raw<Found>();
  let without = $state.raw(new Set<number>()), whole = $state(false), read = $state(0), of = $state(0), last = $state("");
  let pick = $state<HTMLInputElement>(), top = $state<HTMLElement>();
  const doing = new Doing();
  titled(() => t("Daten mitbringen", "Bring your data"));

  /** Papers of invoices, and not a list. */
  const paper = (f: File) => /\.(pdf|xml|png|jpe?g|webp|heic)$/i.test(f.name) || /^(application\/pdf|image\/)/.test(f.type);
  const phone = matchMedia("(hover: none)").matches;
  /** The page says something else now: from its top, and for those who hear it from its headline. */
  const turn = async () => (await tick(), scrollTo(0, 0), top?.focus({ preventScroll: true }));
  const show = (x: Found) => ((v = x), (done = undefined), (without = new Set()), (whole = false), (last = ""), void turn());

  async function list(x: { file?: File; files?: File[]; words?: string }) {
    if (x.files?.length && x.files.every(paper)) return papers(x.files);
    await look({ file: x.file && (await upload(x.file)).id, words: x.words });
  }
  async function look(x: { file?: number; words?: string }) {
    from = { ...x, as: at.query.get("as") === "suppliers" ? "suppliers" : undefined };
    old = undefined;
    show(await api.readList(from));
  }
  /** A few at a time, so one sees how far it is. */
  async function papers(files: File[]) {
    const all: Found = { as: "invoices", rows: [], new: 0, more: 0, same: 0, out: 0 }, by = new Map<number, Old>();
    (of = files.length), (read = 0);
    try {
      for (let i = 0; i < files.length; i += 3) {
        const up = await Promise.all(files.slice(i, i + 3).map(upload));
        const x = await api.readInvoices({ files: up.map((f) => f.id) });
        const good = [...x.invoices];
        for (const r of x.rows) {
          if (r.state === "new" || r.state === "more") by.set(i + r.line, good.shift()!);
          all.rows.push({ ...r, line: i + r.line });
        }
        for (const k of ["new", "more", "same", "out"] as const) all[k] += x[k];
        all.numbers ||= x.numbers;
        all.next = [all.next, x.next].filter((n) => !!n).sort((a, b) => a!.localeCompare(b!, undefined, { numeric: true })).at(-1);
        read = Math.min(files.length, i + 3);
      }
    } finally {
      of = 0;
    }
    old = by;
    show(all);
  }
  const again = (how: Asked) => doing.do(async () => show(await api.readList((from = { ...from, ...how }))), true);
  /** The last number there, and what comes after it here. Papers are not read once more for that. */
  const count = () => doing.do(async () => void (old || (v = await api.readList((from = { ...from, last: last.trim() || undefined })))), true);
  const take = () =>
    doing.do(async () => {
      const end = last.trim() || undefined, columns = v!.columns ?? from.columns;
      const x = old ? await api.bringInvoices({ invoices: [...old].filter(([n]) => !without.has(n)).map(([, i]) => i), last: end }) : await api.bringList({ ...from, last: end, columns, as: columns || from.as ? v!.as : undefined, without: [...without] });
      act = lastAct();
      done = x;
      v = undefined;
      void turn();
      tell(t(`${what(x.as, x.new + x.more)} übernommen.`, `Imported ${what(x.as, x.new + x.more)}.`), { undo: true });
    }, true);
  const back = () => ((v = done = old = undefined), (doing.fault = undefined), void turn());
  // Whoever takes it back reads that here, and not that all of it is still there.
  let act = $state(0);
  const log = data(async () => (done ? api.listLog({ limit: 20 }) : undefined), ["partner", "document", "price"]);
  const undone = $derived(!!log.value?.acts.find((a) => a.id === act)?.undone);

  type Kind = "customers" | "suppliers" | "prices" | "invoices";
  const names: Record<Kind, [[string, string], [string, string]]> = {
    customers: [["Kunde", "Kunden"], ["customer", "customers"]],
    suppliers: [["Lieferant", "Lieferanten"], ["supplier", "suppliers"]],
    prices: [["Preis", "Preise"], ["price", "prices"]],
    invoices: [["offene Rechnung", "offene Rechnungen"], ["open invoice", "open invoices"]],
  };
  const what = (as: string, n: number) => plural(n, ...names[as as Kind]);
  /** The same after a verb: "einen Kunden", "5 Kunden". */
  const single: Record<Kind, [string, string]> = { customers: ["einen Kunden", "one customer"], suppliers: ["einen Lieferanten", "one supplier"], prices: ["einen Preis", "one price"], invoices: ["eine offene Rechnung", "one open invoice"] };
  const them = (as: string, n: number) => (n === 1 ? t(...single[as as Kind]) : what(as, n));
  const upper = (s: string) => s.replace(/^./, (c) => c.toUpperCase());
  const pages: Record<Kind, [string, string]> = { customers: ["/customers", t("Zu den Kunden", "To the customers")], suppliers: ["/suppliers", t("Zu den Lieferanten", "To the suppliers")], prices: ["/settings/prices", t("Zur Preisliste", "To the price list")], invoices: ["/income", t("Zu den Rechnungen", "To the invoices")] };

  const comes = $derived((v?.rows ?? []).filter((r) => r.state === "new" || r.state === "more"));
  const looks = $derived(comes.filter((r) => r.says?.length || r.was)), plain = $derived(comes.filter((r) => !r.says?.length && !r.was));
  const outs = $derived((v?.rows ?? []).filter((r) => r.state === "out")), inside = $derived((v?.rows.length ?? 0) - outs.length);
  const left = $derived(comes.filter((r) => !without.has(r.line)));
  const money = $derived(left.reduce((s, r) => s + (old?.get(r.line)?.open ?? r.sum ?? 0), 0));
  const now = today();
  const late = $derived(left.filter((r) => r.due && r.due < now).reduce((s, r) => s + (old?.get(r.line)?.open ?? r.sum ?? 0), 0));
  const overdue = $derived((done?.rows ?? []).filter((r) => (r.state === "new" || r.state === "more") && r.sum && r.due && r.due < now).length);
  const people = $derived(v && !old && !v.asks && (v.as === "customers" || v.as === "suppliers"));
  const flip = (n: number) => {
    const x = new Set(without);
    x.has(n) ? x.delete(n) : x.add(n);
    without = x;
  };
  const isOpen = (n: number, sum: number | undefined) => {
    const x = old!.get(n)!;
    if (sum && sum <= x.gross) old = new Map(old!).set(n, { ...x, open: sum });
  };
  const FEW = 12;
  // One that was given to the line below is here already.
  onMount(() => {
    const file = Number(at.query.get("file"));
    if (file) void doing.do(async () => (await look({ file }), go("/bring", true)), true);
  });
</script>

{#snippet row(r: Row)}
  <li class:off={without.has(r.line)}>
    <label>
      <input type="checkbox" checked={!without.has(r.line)} onchange={() => flip(r.line)} aria-label={t(`${r.name} übernehmen`, `Take ${r.name} over`)} />
      <span class="mid"><b>{r.name}</b>{#if r.about}<small>{r.about}</small>{/if}</span>
    </label>
    {#if v!.as === "prices"}<span class="end">{#if r.was}<small>{t("bisher", "so far")} <s>{exact(r.was)}</s></small>{/if}<b>{exact(r.sum ?? 0)}</b><small>{r.unit === "flat" ? one("flat") : `${t("je", "per")} ${one(r.unit ?? "piece")}`}</small></span>
    {:else if v!.as === "invoices"}
      <span class="end">
        {#if old?.has(r.line)}<span class="open"><small>{t("noch offen", "still open")}</small><Num late money class="in" value={old.get(r.line)!.open || old.get(r.line)!.gross} label={t(`Noch offen auf ${r.name}`, `Still open on ${r.name}`)} change={(n) => isOpen(r.line, n)} /></span>
        {:else if r.was && !r.sum}<s>{exact(r.was)}</s><b>{t("erledigt", "settled")}</b>
        {:else}{#if r.was}<small class="part">{t("bisher", "so far")} <s>{exact(r.was)}</s></small>{:else if r.whole}<small class="part">{t(`von ${exact(r.whole)}`, `of ${exact(r.whole)}`)}</small>{/if}<b>{exact(r.sum ?? 0)}</b>{/if}
        {#if !(r.was && !r.sum)}<small class:late={r.due && r.due < now}>{r.due! < now ? t(`war fällig ${shortDay(r.due!)}`, `was due ${shortDay(r.due!)}`) : t(`fällig ${shortDay(r.due!)}`, `due ${shortDay(r.due!)}`)}</small>{/if}
      </span>
    {/if}
    {#if r.says?.length}<p class="says">{r.says.join(" ")}</p>{/if}
  </li>
{/snippet}

<div class="page">
  {#if v}
    <button class="lk back" onclick={back}><Icon name="back" size={14} />{t("Eine andere Liste", "Another list")}</button>
    <header class="head">
      <h1 class="headline" tabindex="-1" bind:this={top}>{v.asks ? t("Eine Spalte erkenne ich nicht.", "There is one column I cannot make out.") : v.new + v.more ? t(`Ich habe ${them(v.as, v.new + v.more)} gefunden.`, `I found ${them(v.as, v.new + v.more)}.`) : t("Darin ist nichts Neues.", "There is nothing new in it.")}</h1>
      <p class="lead">
        {v.asks ? v.asks.question + " " + t("Übernommen ist noch nichts.", "Nothing has been imported yet.") : [
          v.as === "invoices" && money ? t(`Darauf sind noch ${about(money)} offen${late ? `, ${late === money ? "alles" : about(late)} davon überfällig` : ""}.`, `${about(money)} is still open on them${late ? `, ${late === money ? "all" : about(late)} of it overdue` : ""}.`) : "",
          v.same ? t(`${v.same === 1 ? "Eine Zeile" : `${v.same} Zeilen`} davon kenne ich schon genau so.`, `${v.same === 1 ? "One row is" : `${v.same} rows are`} here already just like that.`) : "",
          v.new + v.more ? t("Noch ist nichts übernommen. Sieh kurz darüber und nimm heraus, was ihr nicht mehr braucht.", "Nothing has been imported yet. Look it over and take out what you no longer need.") : t("Alles davon ist schon hier oder bleibt draußen.", "All of it is here already or stays out."),
        ].filter(Boolean).join(" ")}
      </p>
      {#if people}
        <div class="seg" role="radiogroup" aria-label={t("Wer das ist", "Who they are")}>
          <button role="radio" aria-checked={v.as === "customers"} disabled={doing.now} onclick={() => again({ as: "customers" })}>{t("Das sind Kunden", "These are customers")}</button>
          <button role="radio" aria-checked={v.as === "suppliers"} disabled={doing.now} onclick={() => again({ as: "suppliers" })}>{t("Das sind Lieferanten", "These are suppliers")}</button>
        </div>
      {/if}
    </header>

    {#if v.asks}
      {@const gap = v.asks}
      <section class="card">
        {#if gap.columns.length}<ul class="columns">{#each gap.columns as c (c.name)}<li><button class="b l" disabled={doing.now} onclick={() => again({ as: "invoices", columns: { ...from.columns, [gap.field]: c.name } })}>{c.name}</button>{#if c.such}<small>{t(`Darin steht ${c.such}`, `It says ${c.such}`)}</small>{/if}</li>{/each}</ul>{/if}
        <p class="t2 small">{gap.columns.length ? t("Steht es in keiner davon, ergänze die Spalte in der Liste und gib sie mir noch einmal.", "If it is in none of them, add the column to the list and give it to me again.") : t("Ergänze die Spalte in der Liste und gib sie mir noch einmal.", "Add the column to the list and give it to me again.")}</p>
      </section>
    {/if}
    {#if v.with?.length}
      <ul class="with" aria-label={t("Was die Liste über sie weiß", "What the list knows about them")}>{#each v.with as w (w.what)}<li><i style:--w={w.count / Math.max(1, inside)}></i><span>{w.what}</span><b>{w.count}</b></li>{/each}</ul>
    {/if}
    {#if v.notes?.length || v.others?.length || v.strange?.length || v.as === "invoices"}
      <ul class="notes t2 small">
        {#if v.as === "invoices" && comes.length}<li><Icon name="info" size={14} />{t("Sie kommen mit, damit ihr seht, wer noch zahlt, und ich daran erinnern kann. Umsatz und Steuer daraus bleiben im alten Programm und zählen hier nicht noch einmal.", "They come along so that you see who still has to pay, and I can remind them. Their revenue and tax stay in the old program and do not count here again.")}</li>{/if}
        {#each v.notes ?? [] as n (n)}<li><Icon name="info" size={14} />{n}</li>{/each}
        {#if v.others?.length}<li><Icon name="files" size={14} />{t(`In der Datei sind noch weitere Blätter: ${v.others.join(", ")}. Speichere sie einzeln und gib sie mir danach.`, `The file has more sheets: ${v.others.join(", ")}. Save them one by one and give them to me afterwards.`)}</li>{/if}
        {#if v.strange?.length}<li><Icon name="x" size={14} />{t(`Diese Spalten brauche ich nicht: ${v.strange.join(", ")}.`, `I do not need these columns: ${v.strange.join(", ")}.`)}</li>{/if}
      </ul>
    {/if}

    {#if v.numbers && comes.length}
      <form class="card nums" onsubmit={(e) => (e.preventDefault(), void count())}>
        <div>
          <h2 class="ct">{v.next && !(old && last.trim()) ? t(`Eure nächste Rechnung bekommt die Nummer ${v.next}`, `Your next invoice gets the number ${v.next}`) : t("Welche Nummer hatte eure letzte Rechnung?", "Which number did your last invoice have?")}</h2>
          <p class="t2 small">{v.next && !last.trim() ? t("In der Liste stehen nur die offenen. Hat das alte Programm danach noch Rechnungen geschrieben, die schon bezahlt sind, sag mir die letzte Nummer.", "The list only has the open ones. If the old program wrote invoices after these that are paid already, tell me the last number.") : t("Auch wenn sie schon bezahlt ist: Von dort zähle ich weiter, damit keine Nummer fehlt oder doppelt ist.", "Even if it is paid already: I count on from there, so that no number is missing or used twice.")}</p>
        </div>
        <input class="in" bind:value={last} onchange={count} disabled={doing.now} placeholder={v.next ? t("Letzte Nummer", "Last number") : t("Zum Beispiel RE-2026-0118", "Such as RE-2026-0118")} aria-label={t("Nummer der letzten Rechnung im alten Programm", "Number of the last invoice in the old program")} autocomplete="off" />
      </form>
    {/if}

    {#if looks.length}
      <section class="card"><h2 class="ct">{t(`Sieh hier kurz hin (${looks.length})`, `Take a look here (${looks.length})`)}</h2><ul class="list">{#each looks as r (r.line)}{@render row(r)}{/each}</ul></section>
    {/if}
    {#if plain.length}
      <section class="card">
        <h2 class="ct">{looks.length ? t(`Der Rest passt (${plain.length})`, `The rest is fine (${plain.length})`) : t(`Das kommt mit (${plain.length})`, `This comes along (${plain.length})`)}</h2>
        <ul class="list">{#each whole ? plain : plain.slice(0, FEW) as r (r.line)}{@render row(r)}{/each}</ul>
        {#if !whole && plain.length > FEW}<button class="b all" onclick={() => (whole = true)}>{t(`Alle ${plain.length} zeigen`, `Show all ${plain.length}`)}</button>{/if}
      </section>
    {/if}
    {#if outs.length}
      <details class="card" open={!comes.length}>
        <summary>{t(`Bleibt draußen (${outs.length})`, `Stays out (${outs.length})`)}<Icon name="caret" size={12} /></summary>
        <ul class="list">{#each outs as r (r.line)}<li class="out"><span class="mid"><b>{r.name || t(`Zeile ${r.line}`, `Row ${r.line}`)}</b><small>{[r.about && r.about.replace(/\.?$/, "."), ...(r.says ?? [])].filter(Boolean).join(" ")}</small></span></li>{/each}</ul>
      </details>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} />{/if}
    <div class="foot" hidden={!!v.asks}>
      {#if comes.length}<button class="b p l" disabled={doing.now || !left.length} onclick={take}><Icon name="check" size={14} />{doing.now ? t("Einen Moment …", "One moment …") : t(`${upper(them(v.as, left.length))} übernehmen`, `Import ${them(v.as, left.length)}`)}</button>{/if}
      <button class="b l" disabled={doing.now} onclick={back}>{comes.length ? t("Lieber nicht", "Not now") : t("Eine andere Liste", "Another list")}</button>
    </div>
  {:else}
    <header class="head">
      {#if done}
        <Mascot mood={undone ? "neutral" : "happy"} size={72} />
        <h1 class="headline" tabindex="-1" bind:this={top}>{undone ? t("Zurückgenommen, es ist nichts übernommen.", "Taken back, nothing was imported.") : t(`${what(done.as, done.new + done.more)} ${done.new + done.more === 1 ? "ist" : "sind"} jetzt hier.`, `${what(done.as, done.new + done.more)} ${done.new + done.more === 1 ? "is" : "are"} here now.`)}</h1>
        <p class="lead">{undone ? t("Alles ist wieder wie vorher. Du kannst mir dieselbe Liste noch einmal geben oder eine andere.", "Everything is as it was before. You can give me the same list again or another one.") : [done.as === "invoices" ? t("Kommt Geld dafür aufs Konto, erkenne ich es.", "When their money arrives on the account, I recognise it.") + " " + (overdue ? (overdue === 1 ? t("Eine davon ist schon überfällig. Die Erinnerung lege ich dir gleich auf der Seite Heute bereit.", "One of them is overdue already. I will have the reminder ready on the page Today in a moment.") : t(`${overdue} davon sind schon überfällig. Die Erinnerungen lege ich dir gleich auf der Seite Heute bereit.`, `${overdue} of them are overdue already. I will have the reminders ready on the page Today in a moment.`)) : t("Bleibt es aus, schlage ich eine Erinnerung vor.", "When it does not, I suggest a reminder.")) : done.as === "prices" ? t("Beim nächsten Angebot schlage ich sie vor.", "I suggest them with your next quote.") : t("Ab jetzt reicht der Name, den Rest fülle ich aus.", "From now on the name is enough, I fill in the rest."), done.next ? t(`Eure nächste Rechnung bekommt die Nummer ${done.next}.`, `Your next invoice gets the number ${done.next}.`) : ""].filter(Boolean).join(" ")}</p>
        {#if !undone}<div class="acts"><a class="b l" href={pages[done.as as Kind][0]}>{pages[done.as as Kind][1]}</a></div>{/if}
      {:else}
        <h1 class="headline" tabindex="-1" bind:this={top}>{t("Bring mit, was ihr schon habt.", "Bring along what you already have.")}</h1>
        <p class="lead">{t("Kunden, Lieferanten, Preise und Rechnungen, die noch nicht bezahlt sind. Was in einer Liste steht, finde ich selbst heraus, und du siehst es, bevor etwas hier landet.", "Customers, suppliers, prices and invoices that are not paid yet. I find out by myself what is in a list, and you see it before anything lands here.")}</p>
      {/if}
    </header>
    <section class="card">
      <Drop
        title={done && !undone ? t("Und die nächste Liste?", "And the next list?") : phone ? t("Gib mir eine Liste", "Give me a list") : t("Zieh eine Liste hierher", "Drop a list here")}
        says={t("Als Excel oder CSV, so wie euer altes Programm sie ausgibt. Kontakte aus dem Handy gehen auch.", "As Excel or CSV, just as your old program gives it out. Contacts from a phone work too.")}
        busy={of ? t(`Ich lese die Rechnungen, ${read} von ${of}`, `I am reading the invoices, ${read} of ${of}`) : undefined}
        accept=".xlsx,.xls,.ods,.csv,.tsv,.txt,.vcf,.pdf,.xml"
        sample={t("Firma\tE-Mail\tOrt", "Company\tE-mail\tTown")}
        many
        read={list}
      />
    </section>
    <section class="card papers">
      <Icon name="files" size={20} />
      <div><b>{t("Keine Liste eurer offenen Rechnungen?", "No list of your open invoices?")}</b><p class="t2 small">{me.more.ai === false ? t("Dann gib mir die Rechnungen selbst. Ohne KI lese ich hier nur E-Rechnungen, Fotos und einfache PDFs noch nicht. Eine Liste geht immer, auch eine selbst getippte.", "Then give me the invoices themselves. Without AI I can only read e-invoices here, not photos or plain PDFs yet. A list always works, also one you type yourself.") : t("Dann gib mir die Rechnungen selbst, als PDF und gern mehrere auf einmal. Ich lese ab, wer wie viel schuldet.", "Then give me the invoices themselves, as PDFs and several at once if you like. I read off who owes how much.")}</p></div>
      <button class="b l" disabled={doing.now} onclick={() => pick?.click()}>{doing.now ? t(`${read} von ${of} gelesen`, `Read ${read} of ${of}`) : t("Rechnungen auswählen", "Choose invoices")}</button>
      <input bind:this={pick} type="file" multiple accept="application/pdf,image/*,.xml" hidden onchange={(e) => { const f = [...(e.currentTarget.files ?? [])]; e.currentTarget.value = ""; if (f.length) void doing.do(() => papers(f), true); }} />
    </section>
    {#if doing.fault}<Fault fault={doing.fault} />{/if}
    <details class="card how">
      <summary>{t("Wo finde ich so eine Liste?", "Where do I find such a list?")}<Icon name="caret" size={12} /></summary>
      <ul class="t2 small">
        <li>{t("Such im alten Programm bei den Kontakten, den Artikeln und den Rechnungen nach „Exportieren“ oder „Herunterladen“. Meist steht es oben rechts oder hinter drei Punkten.", "In the old program, look for \"Export\" or \"Download\" with the contacts, the products and the invoices. It is mostly at the top right or behind three dots.")}</li>
        <li>{t("Fragt es nach dem Format, nimm Excel oder CSV. Wie die Spalten heißen, ist egal.", "If it asks for a format, take Excel or CSV. It does not matter what the columns are called.")}</li>
        <li>{t("Bei den Rechnungen reichen die offenen. Bezahlte bleiben im alten Programm, dort müsst ihr sie auch aufheben.", "Of the invoices, the open ones are enough. Paid ones stay in the old program, and you have to keep them there.")}</li>
        <li>{t("Ihr habt eine eigene Tabelle geführt? Die geht genauso.", "You kept a table of your own? That works just as well.")}</li>
      </ul>
    </details>
  {/if}
</div>

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    justify-self: start;
  }
  .head .acts,
  .head .seg {
    justify-self: start;
    margin-top: 12px;
  }
  /* How many of them have what: enough to see that the columns were understood. */
  .with {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 10px 20px;
    margin-bottom: 12px;
  }
  .with li {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 6px;
    font-size: var(--t-sm);
  }
  .with i {
    position: relative;
    flex: 0 0 100%;
    height: 6px;
    border-radius: 3px;
    background: var(--field);
    overflow: hidden;
  }
  .with i::before {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: inherit;
    background: var(--vizg);
    transform-origin: left;
    scale: max(var(--w), 0.02) 1;
  }
  .with span {
    color: var(--t2);
  }
  .with b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  .columns {
    display: grid;
    gap: 10px;
    margin-bottom: 14px;
  }
  .columns li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 14px;
  }
  .foot[hidden] {
    display: none;
  }
  .nums {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 24px;
  }
  .nums > div {
    flex: 1 1 320px;
    max-width: 68ch;
  }
  .nums p {
    line-height: 1.45;
  }
  .nums .in {
    flex: 0 1 220px;
  }
  .headline:focus {
    outline: none;
  }
  .notes {
    display: grid;
    gap: 8px;
    max-width: 84ch;
    margin-bottom: 8px;
  }
  .notes li {
    display: grid;
    grid-template-columns: 14px 1fr;
    gap: 10px;
    line-height: 1.45;
  }
  .notes :global(svg) {
    margin-top: 3px;
  }
  .list li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 16px;
    min-height: 48px;
    padding: 8px 0;
    content-visibility: auto;
    contain-intrinsic-height: auto 56px;
  }
  .list li + li {
    border-top: 1px solid var(--hl);
  }
  label {
    display: flex;
    flex: 1 1 240px;
    align-items: center;
    gap: 14px;
    min-width: 0;
    cursor: pointer;
  }
  label input {
    flex: none;
    width: 18px;
    height: 18px;
    margin: 0;
    accent-color: var(--ink);
  }
  .mid {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .mid b,
  .end b {
    font-weight: 500;
  }
  small {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .end {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: flex-end;
    gap: 2px 10px;
    margin-left: auto;
    font-variant-numeric: tabular-nums;
    text-align: right;
  }
  .end s {
    color: var(--mute);
  }
  .end > small:last-child {
    min-width: 128px;
  }
  .late {
    color: var(--ink);
  }
  .open {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .open :global(.in) {
    width: 120px;
    text-align: right;
  }
  .says {
    flex: 1 0 100%;
    padding-left: 32px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .off :is(b, small, s, .says) {
    opacity: 0.5;
  }
  .all {
    margin-top: 12px;
  }
  summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    cursor: pointer;
    color: var(--t2);
    font-weight: 500;
    list-style: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary :global(svg) {
    transition: rotate var(--d2) var(--ease);
  }
  details[open] > summary :global(svg) {
    rotate: 180deg;
  }
  details[open] > summary {
    margin-bottom: 12px;
  }
  .foot {
    position: sticky;
    bottom: 88px;
    z-index: 2;
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    justify-self: start;
    padding: 8px;
    border-radius: var(--r-pill);
    background: var(--surface);
    box-shadow: 0 8px 28px color-mix(in oklch, var(--ink) 14%, transparent);
  }
  .papers {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px 18px;
  }
  .papers > div {
    flex: 1 1 280px;
    max-width: 68ch;
  }
  .papers b {
    font-weight: 600;
  }
  .papers p {
    margin-top: 4px;
    line-height: 1.45;
  }
  .how ul {
    display: grid;
    gap: 10px;
    max-width: 76ch;
    padding-left: 18px;
    line-height: 1.5;
    list-style: disc;
  }
  @media (max-width: 640px) {
    .end {
      flex: 1 0 100%;
      justify-content: flex-start;
      padding-left: 32px;
      text-align: left;
    }
    .foot {
      justify-self: stretch;
      border-radius: var(--r-lg);
    }
    .foot .p {
      flex: 1;
      justify-content: center;
    }
    .part {
      order: 1;
    }
    .end > small:last-child {
      order: 2;
    }
  }
</style>
