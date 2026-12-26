<script lang="ts" module>
  import type { In, Out } from "../lib.ts";
  export type Page = NonNullable<Out<"getDocument">["page"]>;
  export type Change = In<"updateDocument">["change"];
</script>

<script lang="ts">
  // The letter as the customer gets it. Its words come from the same place as
  // the PDF's, so nothing here says it differently. A draft is written on the
  // paper itself: one types where it stands.
  import { fileURL, lang, moves, shortDay, t } from "@cell/app";
  import Menu from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { tick, untrack } from "svelte";
  import { api, units, vats, type Line, type Price, type Sheet } from "../lib.ts";
  import Num from "./Num.svelte";
  import Qr from "./Qr.svelte";
  import What from "./What.svelte";
  import Who from "./Who.svelte";
  import Words from "./Words.svelte";

  let {
    page,
    doc,
    partner,
    usual = "",
    like,
    edit = false,
    mini = false,
    wait = false,
    fold = false,
    change,
    address,
  }: {
    page: Page;
    doc?: Sheet;
    /** The customer it goes to. */
    partner?: number;
    /** The tax a new line gets. */
    usual?: string;
    /** The invoice the first line comes from. */
    like?: { id: number; number: string; day: string };
    edit?: boolean;
    /** A small picture of it, to look at. */
    mini?: boolean;
    /** The sums are being worked out anew. */
    wait?: boolean;
    /** Ends with the sums: enough to judge it on a card. */
    fold?: boolean;
    change?: (c: Change) => void;
    /** The customer's address was changed. */
    address?: (c: { street?: string; zip?: string; city?: string; email?: string; contact?: string }) => void;
  } = $props();

  let root = $state<HTMLElement>(), rows = $state<HTMLElement>();
  let lines = $state<(Line & { key: number; more?: boolean })[]>([]);
  let n = 0;
  // What the server knows shows here, except where someone is typing.
  $effect(() => {
    const now = doc?.lines;
    if (!edit || !now) return;
    untrack(() => {
      if (rows?.contains(document.activeElement) && lines.length >= now.length) return;
      const open = lines.filter(blank);
      const kept = open.length + now.length === lines.length ? open : []; // begun here, and nothing to store yet
      lines = [...now.map((l, i) => ({ ...l, key: lines[i]?.key ?? ++n, more: lines[i]?.more })), ...kept];
      if (!lines.length) lines.push(fresh()); // the first line is there to be written
    });
  });
  const fresh = (last?: Line) => ({ key: ++n, title: "", qty: 1, unit: last?.unit === "hour" ? "hour" : "piece", price: last?.unit === "hour" ? last.price : undefined });
  const blank = (l: Line) => !l.title && !l.text && !l.price;
  const empty = (l: Line) => !l.title && !l.text; // an hour's price it was given does not make it one
  const send = () => change?.({ lines: lines.filter((l) => l.title || l.price || l.text).map(({ key: _, more: __, ...l }) => l) });
  const set = (i: number, c: Partial<Line>) => {
    Object.assign(lines[i]!, c);
    send();
  };
  const names = () => root?.querySelectorAll<HTMLElement>("tbody .what textarea.name");
  async function add(after = lines.length - 1) {
    const last = lines[after];
    if (last && empty(last)) return names()?.[after]?.focus(); // one is waiting already
    lines.splice(after + 1, 0, fresh(last));
    await tick();
    names()?.[after + 1]?.focus();
  }
  async function drop(i: number) {
    lines.splice(i, 1);
    send();
    if (!lines.length) lines.push(fresh());
    await tick();
    names()?.[Math.max(0, i - 1)]?.focus();
  }
  function move(i: number, by: number) {
    const [l] = lines.splice(i, 1);
    lines.splice(Math.max(0, Math.min(lines.length, i + by)), 0, l!);
    send();
  }
  // What was billed before and for how much, ready before someone types.
  let prices = $state.raw<Price[]>([]);
  $effect(() => {
    if (edit) void api.listPrices({ partner }).then((r) => (prices = r.prices), () => {}); // typing goes on without them
  });
  // A known thing brings its price, its unit and its words. How many is what is left to say.
  async function priced(i: number, p: Price) {
    const l = lines[i]!;
    known(l, p);
    set(i, { title: p.title, qty: l.qty || 1 });
    await tick();
    amount(i);
  }
  const known = (l: Line, p: Price) => Object.assign(l, { text: l.text || p.text, unit: p.unit, price: p.theirs || p.price, ...(p.vat ? { vat: p.vat } : {}) });
  function amount(i: number) {
    const qty = rows?.children[i]?.querySelector<HTMLInputElement>(".qty input");
    (qty?.focus(), qty?.select());
  }
  const theirs = $derived(prices.filter((p) => p.theirsOn).sort((a, b) => b.theirsOn!.localeCompare(a.theirsOn!)));
  // Typed in full it is the same thing as picked from the list: the price comes along, if nobody gave one.
  function typed(i: number) {
    const l = lines[i], said = l?.title.trim().toLowerCase();
    if (!l || !said || l.price) return;
    const p = [...theirs, ...prices].find((p) => p.title.toLowerCase() === said && (p.unit === l.unit || (l.unit || "piece") === "piece"));
    if (p) (known(l, p), send());
  }
  // By the hour, and nobody says for how much: as last time for them.
  function counted(i: number, unit: string) {
    const p = unit === "hour" && !lines[i]!.price ? theirs.find((p) => p.unit === "hour") : undefined;
    set(i, { unit, ...(p ? { price: p.theirs || p.price } : {}) });
  }

  // Who starts a paper says first whom it is for, and then the one thing nobody else knows: how much it is.
  // The next field comes to them, unless they went on by themselves.
  const who = () => root?.querySelector<HTMLInputElement>(".who input");
  $effect(() => {
    if (untrack(() => edit && !partner && !doc?.buyer?.name) && matchMedia("(pointer: fine)").matches) who()?.focus({ preventScroll: true });
  });
  let before = untrack(() => partner);
  $effect(() => {
    if (!edit || !partner || partner === before) return;
    before = partner;
    void tick().then(() => {
      if (document.activeElement !== who()) return;
      if (!party?.street) return root?.querySelectorAll<HTMLElement>(".to input")[2]?.focus();
      const first = lines[0];
      if (first && !empty(first)) amount(0);
      else names()?.[0]?.focus();
    });
  });
  const net = (l: Line) => Math.round((l.qty ?? 0) * (l.price ?? 0) * (100 - (l.discount ?? 0))) / 100;
  const paper = $derived(doc?.lang ?? "de");
  /** Sums stand as they will on the paper, whatever language the person reads. */
  const sum = $derived.by(() => {
    const f = new Intl.NumberFormat(paper === "de" ? "de-DE" : "en-GB", { style: "currency", currency: "EUR" });
    return (n: number) => f.format(n);
  });
  const rate = (v: string | undefined) => (v === "19" || v === "7" ? v + " %" : v === "0" ? "0 %" : "–");
  const row = (i: number) => (e: KeyboardEvent) => {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) (e.preventDefault(), void add(i));
    else if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) (e.preventDefault(), move(i, e.key === "ArrowUp" ? -1 : 1));
    else if (e.key === "Backspace" && lines.length > 1 && !lines[i]!.title && !lines[i]!.text) (e.preventDefault(), void drop(i));
  };
  const party = $derived(doc?.buyer);
  let until = $state(false); // one day is the usual, and a second field for it only asks what it is for
  const flown = $derived(!mini && moves());
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="sheet" class:mini class:edit bind:this={root} style:--ac={page.color || "#17181c"}>
  <div class="p" class:fold lang={paper}>
    <div class="brand">
      {#if page.logo}<img src={fileURL(page.logo)} alt={page.brand} />{:else}{page.brand || t("Deine Firma", "Your company")}{/if}
    </div>
    <div class="top">
      <div class="to">
        <p class="sender">{page.sender}</p>
        {#if edit}
          <Who value={party?.name ?? ""} picked={partner} pick={(c) => change?.(c)} />
          {#if partner && party}
            {#key partner}
              <input class="e" value={party.contact ?? ""} placeholder={t("Ansprechperson", "Contact")} aria-label={t("Ansprechperson", "Contact")} onchange={(e) => change?.({ contact: e.currentTarget.value })} />
              <input class="e" value={party.street ?? ""} placeholder={t("Straße und Nummer", "Street and number")} aria-label={t("Straße und Nummer", "Street and number")} onchange={(e) => address?.({ street: e.currentTarget.value })} />
              <span class="town">
                <input class="e zip" value={party.zip ?? ""} placeholder={t("PLZ", "Postcode")} aria-label={t("Postleitzahl", "Postcode")} onchange={(e) => address?.({ zip: e.currentTarget.value })} />
                <input class="e" value={party.city ?? ""} placeholder={t("Ort", "City")} aria-label={t("Ort", "City")} onchange={(e) => address?.({ city: e.currentTarget.value })} />
              </span>
            {/key}
          {/if}
        {:else}
          <address>{#each page.to as l, i (i)}{l}<br />{/each}</address>
        {/if}
      </div>
      <table class="facts">
        <tbody>
          {#if edit && doc}
            <tr><td>{t("Datum", "Date")}</td><td>{t("Tag des Versands", "Day it is sent")}</td></tr>
            <tr>
              <td>{doc.kind === "quote" ? t("Ausführung", "Work planned") : t("Geleistet", "Work done")}</td>
              <td><span class="span"><input type="date" class="e" aria-label={t("Geleistet von", "Work from")} value={doc.from ?? ""} onchange={(e) => change?.({ from: e.currentTarget.value })} />{#if doc.from && (until || (doc.to && doc.to !== doc.from))}<span>–</span><input type="date" class="e" aria-label={t("Geleistet bis", "Work until")} value={doc.to ?? doc.from} onchange={(e) => change?.({ to: e.currentTarget.value })} {@attach (el) => { if (until && !doc.to) el.focus(); }} />
                {:else if doc.from}<button class="till" onclick={() => (until = true)}>{t("bis …", "until …")}</button>{/if}</span></td>
            </tr>
            <tr><td>{doc.kind === "quote" ? t("Gültig bis", "Valid until") : t("Zahlbar bis", "Pay by")}</td><td><input type="date" class="e" aria-label={t("Bis wann", "Until when")} value={doc.due ?? ""} onchange={(e) => change?.({ due: e.currentTarget.value })} /></td></tr>
            {#if doc.kind === "quote"}<tr><td>{t("Anzahlung", "Down payment")}</td><td><span class="span down"><Num class="e" digits={0} value={doc.down || undefined} placeholder="–" change={(v) => change?.({ down: v ?? 0 })} label={t("Anzahlung bei Auftrag in Prozent", "Down payment with the order in per cent")} />{#if doc.down}<span>%</span>{/if}</span></td></tr>{/if}
            <tr><td>{t("Ihre Bestellung", "Your order")}</td><td><input class="e r" value={doc.order ?? ""} placeholder="–" aria-label={t("Bestellnummer des Kunden", "The customer's order number")} onchange={(e) => change?.({ order: e.currentTarget.value })} /></td></tr>
          {:else}
            {#each page.facts as f (f.label)}<tr><td>{f.label}</td><td>{f.value}</td></tr>{/each}
          {/if}
        </tbody>
      </table>
    </div>

    <h2>{page.name}</h2>
    {#if edit && doc}
      <Words class="e title" placeholder={t("Worum geht es?", "What is it about?")} label={t("Titel", "Title")} value={doc.title} change={(title) => change?.({ title })} />
    {:else if page.title}<p class="title">{page.title}</p>{/if}
    <p class="salute">{page.salute}</p>
    {#if edit && doc}
      <Words class="e" label={t("Satz am Anfang", "Opening sentence")} value={doc.intro} change={(intro) => change?.({ intro })} />
    {:else if page.intro}<p>{page.intro}</p>{/if}

    {#if page.owed?.length}
      <table class="lines">
        <thead><tr><th class="what">{page.heads[0]}</th><th>{page.heads[1]}</th><th>{page.heads[2]}</th><th class="sum">{page.heads[3]}</th></tr></thead>
        <tbody>{#each page.owed as o (o.number)}<tr><td class="what"><b>{o.number}</b></td><td>{o.date}</td><td>{o.due}</td><td class="sum">{o.rest}</td></tr>{/each}</tbody>
      </table>
    {:else}
      <table class="lines" class:edits={edit}>
        <thead>
          <tr><th class="no">{page.heads[0]}</th><th class="what">{page.heads[1]}</th><th class="qty">{page.heads[2]}</th><th class="price">{page.heads[3]}</th>{#if edit || page.manyVats}<th class="vat">{page.heads[4]}</th>{/if}<th class="sum">{page.heads[5]}</th></tr>
        </thead>
        <tbody bind:this={rows}>
          {#if edit}
            {#each lines as l, i (l.key)}
              <tr class:opt={l.optional}>
                <td class="no">{i + 1}</td>
                <td class="what">
                  <What value={l.title} {prices} {theirs} label={t(`Zeile ${i + 1}: Leistung`, `Line ${i + 1}: description`)} type={(title) => set(i, { title })} take={(p) => void priced(i, p)} left={() => typed(i)} keys={row(i)} />
                  {#if l.text || l.more}<textarea class="e more" rows="1" placeholder={t("Beschreibung", "Description")} aria-label={t(`Zeile ${i + 1}: Beschreibung`, `Line ${i + 1}: details`)} value={l.text ?? ""} oninput={(e) => set(i, { text: e.currentTarget.value })}></textarea>{/if}
                  {#if l.discount != null && l.discount !== 0}<span class="more less">{t("abzüglich", "less")} <Num class="e pct" value={l.discount} change={(v) => set(i, { discount: v ?? 0 })} label={t("Rabatt in Prozent", "Discount in percent")} /> {t("% Rabatt", "% discount")}</span>{/if}
                  {#if l.optional}<span class="more">{t("Auf Wunsch, zählt nicht zur Summe", "Optional, not part of the total")}</span>{/if}
                </td>
                <td class="qty">
                  <span><Num class="e" digits={3} value={l.qty || undefined} placeholder="0" change={(v) => set(i, { qty: v ?? 0 })} label={t(`Zeile ${i + 1}: Menge`, `Line ${i + 1}: quantity`)} /><select class="e" aria-label={t(`Zeile ${i + 1}: Einheit`, `Line ${i + 1}: unit`)} value={l.unit || "piece"} onchange={(e) => counted(i, e.currentTarget.value)}>{#each units as u (u[0])}<option value={u[0]}>{u[paper === "de" ? 1 : 2]}</option>{/each}</select></span>
                </td>
                <td class="price"><Num class="e" money value={l.price} change={(v) => set(i, { price: v })} placeholder="0,00" label={t(`Zeile ${i + 1}: Preis`, `Line ${i + 1}: price`)} /></td>
                <td class="vat"><span class="pick"><span aria-hidden="true">{rate(l.vat || usual)}</span><select aria-label={t(`Zeile ${i + 1}: Steuer`, `Line ${i + 1}: tax`)} value={l.vat || usual || "19"} onchange={(e) => set(i, { vat: e.currentTarget.value as Line["vat"] })}>{#each vats as v (v[0])}<option value={v[0]}>{v[1]}</option>{/each}</select></span></td>
                <td class="sum">
                  {l.optional ? t("auf Wunsch", "optional") : sum(net(l))}
                  <span class="tools">
                    <Menu
                      class="dotsb"
                      label={t(`Mehr zu Zeile ${i + 1}`, `More for line ${i + 1}`)}
                      items={[
                        ...(l.text || l.more ? [] : [{ label: t("Beschreibung dazu", "Add a description"), press: () => void (lines[i]!.more = true) }]),
                        ...(l.discount ? [] : [{ label: t("Rabatt geben", "Give a discount"), press: () => set(i, { discount: 10 }) }]),
                        ...(doc?.kind === "quote" ? [{ label: l.optional ? t("Fest dabei", "Part of the quote") : t("Nur auf Wunsch", "Optional"), press: () => set(i, { optional: !l.optional }) }] : []),
                        ...(i ? [{ label: t("Nach oben", "Move up"), press: () => move(i, -1) }] : []),
                        ...(i < lines.length - 1 ? [{ label: t("Nach unten", "Move down"), press: () => move(i, 1) }] : []),
                        "-" as const,
                        { label: t("Zeile entfernen", "Remove the line"), press: () => void drop(i), bad: true },
                      ]}><Icon name="dots" size={14} /></Menu
                    >
                  </span>
                </td>
              </tr>
            {/each}
          {:else}
            {#each page.lines ?? [] as l (l.no)}
              <tr class:opt={l.optional}>
                <td class="no">{l.no}</td>
                <td class="what"><b>{l.title}</b>{#if l.text}<br /><span class="more">{l.text}</span>{/if}{#if l.discount}<br /><span class="more">{l.discount}</span>{/if}</td>
                <td class="qty">{l.qty ? l.qty + " " : ""}{l.unit}</td>
                <td class="price">{l.price ?? ""}</td>
                {#if page.manyVats}<td class="vat">{l.vat}</td>{/if}
                <td class="sum">{l.net}</td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
      {#if edit}
        <div class="under">
          <button class="plus" onclick={() => add()}><Icon name="plus" size={14} />{t("Zeile", "Line")}</button>
          {#if like}<p class="like">{t("Leistung und Preis wie auf ", "What it was and its price as on ")}<a href="/income/{like.id}">{t(`Rechnung ${like.number} vom ${shortDay(like.day)}`, `invoice ${like.number} of ${shortDay(like.day)}`)}</a></p>{/if}
        </div>
      {/if}
    {/if}

    <table class="sums" class:wait>
      <tbody>
        {#each page.sums as f (f.label)}<tr><td>{f.label}</td><td>{f.value}</td></tr>{/each}
        <tr class="total"><td>{page.total.label}</td><td>{page.total.value}</td></tr>
        {#if page.taxLeft}<tr class="left"><td>{page.taxLeft.label}</td><td>{page.taxLeft.value}</td></tr>{/if}
      </tbody>
    </table>

    {#if !fold}
      {#each page.notes ?? [] as x (x)}<p class="note">{x}</p>{/each}
      {#if page.pay?.length}
        <div class="pay">
          {#if page.code}<div class="code" class:flown><Qr text={page.code} label={page.codeHint ?? ""} /></div>{/if}
          <div>{#each page.pay as x (x)}<p>{x}</p>{/each}{#if page.codeHint}<p class="hint">{page.codeHint}</p>{/if}</div>
        </div>
      {/if}
      {#if edit && doc}
        <Words class="e outro" placeholder={t("Noch ein Satz zum Schluss?", "A sentence at the end?")} label={t("Satz am Ende", "Closing sentence")} value={doc.outro} change={(outro) => change?.({ outro })} />
      {:else if page.outro}<p class="outro">{page.outro}</p>{/if}
      <p class="close">{page.close}<br />{page.signed}</p>
      {#if page.with}<p class="with">{page.with}</p>{/if}
      <footer>{#each page.foot as col, i (i)}<div>{#each col as l (l)}{l}<br />{/each}</div>{/each}</footer>
    {/if}
  </div>
</div>

<style>
  @font-face {
    font-family: Letter;
    src: url("../../../internal/paper/font/Figtree.ttf") format("truetype");
    font-weight: 300 900;
    font-display: swap;
  }
  .sheet {
    container: paper / inline-size;
    width: 100%;
    max-width: 820px;
    border-radius: 6px;
    background: light-dark(#fff, #f1f0ee);
    box-shadow:
      0 0 0 1px light-dark(#17181c14, transparent),
      0 1px 2px #0000001f,
      0 18px 44px -18px #00000047;
  }
  /* One millimetre of the page, and everything follows from it. */
  .p {
    --m: calc(100cqi / 210);
    --pt: calc(var(--m) * 0.402);
    --g: #64676e;
    --l: #dcdde1;
    --ink: #17181c;
    --mute: #64676e;
    --field: #17181c0d;
    --surface: #fff;
    --bg: #fff;
    --t2: #4a4d55;
    --hl: #17181c1f;
    color-scheme: light;
    display: flex;
    flex-direction: column;
    min-height: 141.4cqi;
    padding: calc(var(--m) * 16) calc(var(--m) * 20) calc(var(--m) * 9) calc(var(--m) * 23);
    color: var(--ink);
    font: 400 calc(var(--pt) * 9.5) / 1.45 Letter, var(--font);
    word-spacing: 0;
    overflow-wrap: anywhere;
    text-align: left;
  }
  .p.fold {
    min-height: 0;
    padding-bottom: calc(var(--m) * 12);
  }
  .p :global(:is(input, textarea, select)) {
    font: inherit;
    font-size: inherit !important;
    word-spacing: 0;
  }
  .brand {
    min-height: calc(var(--m) * 16);
    color: var(--ac);
    font-size: calc(var(--pt) * 17);
    font-weight: 700;
    line-height: 1.2;
  }
  .brand img {
    display: block;
    max-width: 60%;
    height: calc(var(--m) * 16);
    object-fit: contain;
    object-position: left;
  }
  .top {
    display: grid;
    grid-template-columns: minmax(0, 1fr) calc(var(--m) * 70);
    gap: calc(var(--m) * 14);
    min-height: calc(var(--m) * 44);
    padding-top: calc(var(--m) * 12);
  }
  .sender {
    margin-bottom: calc(var(--m) * 1.6);
    color: var(--g);
    font-size: max(calc(var(--pt) * 6.5), 7px);
  }
  .to {
    display: grid;
    align-content: start;
    font-size: calc(var(--pt) * 10);
    line-height: 1.35;
  }
  address {
    font-style: normal;
  }
  .facts {
    align-self: start;
    width: 100%;
    margin-top: calc(var(--m) * 4);
    border-collapse: collapse;
    font-size: calc(var(--pt) * 8.5);
  }
  .facts td {
    padding: 0 0 calc(var(--m) * 1.2);
    vertical-align: baseline;
  }
  .facts td:first-child {
    padding-right: calc(var(--m) * 3);
    color: var(--g);
    white-space: nowrap;
  }
  .facts td:last-child {
    text-align: right;
  }
  h2 {
    margin: calc(var(--m) * 7) 0 calc(var(--m) * 1);
    color: var(--ac);
    font-size: calc(var(--pt) * 17);
    font-weight: 700;
    line-height: 1.2;
  }
  .p :global(.title) {
    color: var(--g);
    font-size: calc(var(--pt) * 11) !important;
  }
  .salute {
    margin: calc(var(--m) * 5) 0 calc(var(--m) * 2.6);
  }
  .lines {
    width: 100%;
    margin-top: calc(var(--m) * 4);
    border-collapse: collapse;
  }
  .lines th {
    padding: 0 calc(var(--m) * 2) calc(var(--m) * 1.6) 0;
    border-bottom: max(1px, calc(var(--pt) * 0.6)) solid var(--ac);
    color: var(--g);
    font-size: calc(var(--pt) * 7.5);
    font-weight: 500;
    text-align: right;
  }
  .lines td {
    padding: calc(var(--m) * 2.2) calc(var(--m) * 2) calc(var(--m) * 2.2) 0;
    border-bottom: 1px solid var(--l);
    vertical-align: top;
    text-align: right;
    white-space: nowrap;
  }
  .lines b {
    font-weight: 600;
  }
  .lines :is(.no, .what) {
    text-align: left;
    white-space: normal;
  }
  .lines .no {
    width: calc(var(--m) * 9);
    color: var(--g);
  }
  .lines .sum {
    padding-right: 0;
    font-variant-numeric: tabular-nums;
  }
  .lines tr.opt > td {
    color: var(--g);
  }
  .more {
    display: inline-block;
    color: var(--g);
    font-size: calc(var(--pt) * 8.5) !important;
    white-space: pre-line;
  }
  .sums {
    align-self: flex-end;
    width: calc(var(--m) * 86);
    margin-top: calc(var(--m) * 3);
    border-collapse: collapse;
    font-variant-numeric: tabular-nums;
    transition: opacity var(--d2) var(--ease);
  }
  .sums.wait {
    animation: none;
    background: none;
    opacity: 0.45;
  }
  .sums td {
    padding: calc(var(--m) * 1) 0;
  }
  .sums td:first-child {
    color: var(--g);
  }
  .sums td:last-child {
    text-align: right;
    white-space: nowrap;
  }
  .sums .total td {
    padding-top: calc(var(--m) * 2);
    border-top: max(1px, calc(var(--pt) * 0.6)) solid var(--ac);
    color: var(--ac);
    font-size: calc(var(--pt) * 12.5);
    font-weight: 700;
  }
  .sums .left td {
    padding-top: 0;
    color: var(--g);
    font-size: calc(var(--pt) * 8);
  }
  .down {
    align-items: baseline;
    flex-wrap: nowrap;
  }
  .down :global(input) {
    width: 3em;
  }
  .note {
    margin-top: calc(var(--m) * 4);
  }
  .pay {
    display: flex;
    align-items: center;
    gap: calc(var(--m) * 6);
    margin-top: calc(var(--m) * 5);
  }
  .pay p + p {
    margin-top: calc(var(--m) * 1);
  }
  .code {
    flex: none;
    width: calc(var(--m) * 25);
  }
  .hint {
    color: var(--g);
    font-size: calc(var(--pt) * 8);
  }
  .p :global(.outro),
  .close {
    margin-top: calc(var(--m) * 5);
  }
  footer {
    display: grid;
    grid-template-columns: repeat(4, auto);
    justify-content: space-between;
    gap: calc(var(--m) * 4);
    margin-top: auto;
    padding-top: calc(var(--m) * 2.4);
    border-top: 1px solid var(--l);
    color: var(--g);
    font-size: calc(var(--pt) * 7);
    line-height: 1.4;
  }
  .with {
    margin-top: calc(var(--m) * 4);
    color: var(--g);
    font-size: calc(var(--pt) * 8.5);
  }
  :is(.close, .with):last-of-type {
    margin-bottom: calc(var(--m) * 6);
  }

  /* Where one can type: quiet until the pointer or the keyboard comes. */
  .p :global(.e) {
    min-width: 0;
    min-height: 24px;
    margin: -2px -5px;
    padding: 2px 5px;
    border: 0;
    border-radius: 4px 4px 0 0;
    background: transparent;
    color: inherit;
    /* The line on a form: here one writes. The paper is white in both tones. */
    box-shadow: inset 0 -1px 0 #8a8d94;
    outline-offset: 0;
    transition: background var(--d1) var(--ease);
  }
  .p :global(.e:hover) {
    background: #17181c0d;
  }
  .p :global(.e:focus) {
    outline: 1.5px solid color-mix(in oklch, var(--ac) 70%, #888);
    background: #fff;
  }
  .p :global(.e::placeholder) {
    color: #6c6f76;
  }
  .p :global(textarea.e) {
    display: block;
    width: calc(100% + 10px);
    resize: none;
    field-sizing: content;
    line-height: inherit;
    overflow: hidden;
  }
  .to :global(.e),
  .facts .e {
    margin-block: 0;
  }
  .to .e {
    width: 100%;
  }
  .town {
    display: flex;
    gap: 8px;
  }
  .town .zip {
    flex: none;
    field-sizing: content;
    width: auto !important;
    min-width: 2.8em;
  }
  .facts .e {
    max-width: 100%;
    text-align: right;
  }
  .facts input[type="date"] {
    width: 8.6em;
  }
  .facts input[type="date"]::-webkit-calendar-picker-indicator {
    width: 0.9em;
    height: 0.9em;
    margin-left: 2px;
    opacity: 0.45;
  }
  .span {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0 6px;
  }
  /* Every column has its width: a longer word or a higher price moves nothing beside it. */
  .edits {
    table-layout: fixed;
  }
  .edits .qty {
    width: calc(var(--m) * 40);
  }
  .edits .price {
    width: calc(var(--m) * 25);
  }
  .edits .vat {
    width: calc(var(--m) * 15);
  }
  .edits .sum {
    width: calc(var(--m) * 27);
  }
  .edits .qty > span {
    display: flex;
    justify-content: flex-end;
    gap: 6px;
  }
  .edits .qty :global(input) {
    width: 4.6em;
  }
  .edits .qty select {
    width: 5.8em;
    appearance: none;
  }
  .edits .price :global(input) {
    width: 6.4em;
  }
  .less :global(.pct) {
    width: 3em;
  }
  .pick {
    position: relative;
    padding: 2px 4px;
    margin: -2px 0;
    border-radius: 4px 4px 0 0;
    box-shadow: inset 0 -1px 0 #8a8d94;
  }
  .pick:hover {
    background: var(--field);
  }
  .pick:focus-within {
    outline: 1.5px solid var(--ac);
  }
  .pick select {
    position: absolute;
    inset: 0;
    width: 100%;
    border: 0;
    appearance: none;
    background: none;
    color: transparent;
    cursor: pointer;
  }
  .pick option {
    color: #17181c;
  }
  .edits .sum {
    position: relative;
  }
  .tools {
    position: absolute;
    top: calc(var(--m) * 1.7);
    left: calc(100% + 4px);
    color: var(--ink);
  }
  .tools :global(.dotsb) {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--g);
    opacity: 0.55;
  }
  .tools :global(.dotsb:hover) {
    background: var(--field);
    opacity: 1;
  }
  .tools :global(.list) {
    --bg-page: #fff;
    --surface: #fff;
    --raised: #fff;
    font: 400 var(--t-sm) / 1.4 var(--font);
    text-align: left;
  }
  .till {
    padding: 2px 6px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--g);
    font: inherit;
  }
  .till:hover {
    background: var(--field);
    color: var(--ink);
  }
  .under {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0 12px;
  }
  .like {
    margin: 0;
    color: var(--g);
    font-size: calc(var(--pt) * 9);
  }
  .like a {
    color: inherit;
    text-decoration: underline;
    text-underline-offset: 2px;
  }
  .plus {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-top: calc(var(--m) * 2);
    padding: 4px 10px 4px 6px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--g);
    font: 500 calc(var(--pt) * 9) / 1.4 Letter, var(--font);
  }
  .plus:hover {
    background: var(--field);
    color: var(--ink);
  }

  .mini .p {
    pointer-events: none;
    user-select: none;
  }

  /* On a phone it is no longer an A4 page, but it still reads as the letter. */
  @container paper (max-width: 560px) {
    .sheet:not(.mini) .p {
      --m: 2.2px;
      --pt: 1.42px;
      min-height: 0;
      padding: 24px 20px;
    }
    .sheet:not(.mini) .top {
      grid-template-columns: minmax(0, 1fr);
      gap: 12px;
    }
    .sheet:not(.mini) .sums {
      width: 100%;
    }
    .sheet:not(.mini) footer {
      grid-template-columns: 1fr 1fr;
      margin-top: 28px;
    }
    .sheet:not(.mini) .lines:not(:has(th:nth-child(4):last-child)) {
      display: block;
    }
    .sheet:not(.mini) .lines:not(:has(th:nth-child(4):last-child)) :is(tbody, tr) {
      display: block;
    }
    .sheet:not(.mini) .lines:not(:has(th:nth-child(4):last-child)) thead {
      display: none;
    }
    .sheet:not(.mini) .lines:not(:has(th:nth-child(4):last-child)) tr {
      display: grid;
      grid-template-columns: auto auto auto minmax(0, 1fr);
      gap: 6px 12px;
      padding: 12px 0;
      border-bottom: 1px solid var(--l);
    }
    .sheet:not(.mini) .lines:not(:has(th:nth-child(4):last-child)) td {
      width: auto;
      padding: 0;
      border: 0;
    }
    .sheet:not(.mini) .lines .no {
      display: none;
    }
    .sheet:not(.mini) .lines:not(:has(th:nth-child(4):last-child)) .what {
      grid-column: 1 / -1;
    }
    .sheet:not(.mini) .lines .sum {
      grid-column: 4;
    }
    .edits .sum {
      padding-right: 28px !important;
      white-space: nowrap;
    }
    .edits .qty :global(input) {
      width: 2.6em;
    }
    .edits .price :global(input) {
      width: 5.9em;
    }
    .sheet:not(.mini) .edits:not(:has(th:nth-child(4):last-child)) tr {
      column-gap: 7px;
    }
    .tools {
      top: -2px;
      left: auto;
      right: 0;
    }
  }
  @media print {
    .sheet {
      box-shadow: none;
      max-width: none;
    }
  }
</style>
