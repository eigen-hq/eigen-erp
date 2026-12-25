<script lang="ts">
  // The first day. One old invoice is enough: from it the letterhead fills
  // itself, before the person's eyes. Then the account, then real work.
  import { data, Doing, first, go, t, upload, wrong, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { api, type In, type Today } from "../lib.ts";
  import Drop from "../parts/Drop.svelte";
  import Paper from "../parts/Paper.svelte";
  let { me, d }: { me: Me; d: Today } = $props();
  const read = data(() => api.getCompany({ page: true }), ["setting"]);
  const v = $derived(read.value), c = $derived(v?.company);
  const ready = $derived(!!v && !v.gaps.length);
  let hand = $state(false), over = $state(false), pick = $state<HTMLInputElement>();
  const learning = new Doing(), doing = new Doing();
  const learn = (files: FileList | null | undefined) =>
    learning.do(async () => {
      if (!files?.[0]) return;
      const f = await upload(files[0]);
      await api.learnCompany({ file: f.id });
      await read.again();
      hand = true;
      if (pick) pick.value = "";
    }, true);
  type Seller = NonNullable<In<"updateCompany">["change"]["seller"]>;
  // The next field may be done before the last one is saved: nothing here waits.
  async function change(change: In<"updateCompany">["change"]) {
    try {
      await api.updateCompany({ change });
    } catch (x) {
      wrong(x);
    }
    await read.again();
  }
  const save = (seller: Seller) => change({ seller });
  const small = (on: boolean) => change({ tax: { small: on } });
  const fields: [keyof Seller, string, string?][] = [
    ["name", t("Name der Firma", "Name of the company"), "wide"],
    ["street", t("Straße", "Street"), "wide"],
    ["zip", t("PLZ", "Postcode")],
    ["city", t("Ort", "Town")],
    ["taxNumber", t("Steuernummer", "Tax number")],
    ["vatId", t("oder USt-IdNr.", "or VAT ID")],
    ["iban", t("IBAN, auf die Kunden zahlen", "IBAN customers pay to"), "wide"],
  ];
  const miss = $derived(new Set((v?.gaps ?? []).map((g) => g.name)));
  const write = () => doing.do(async () => go("/income/" + (await api.createDocument({ kind: "invoice", lines: [] })).id));
</script>

<div class="hello">
  <div class="left">
    <header>
      <Mascot mood={learning.now ? "think" : ready ? "happy" : "hello"} size={72} />
      <h1 class="headline">{learning.now ? t("Ich lese …", "I am reading …") : ready ? t(`Fertig, ${first(me.person.name)}. Ihr könnt loslegen.`, `Done, ${first(me.person.name)}. You can start.`) : t(`Hallo ${first(me.person.name)}. Zeig mir eine alte Rechnung von euch.`, `Hello ${first(me.person.name)}. Show me an old invoice of yours.`)}</h1>
      {#if !ready && !learning.now}<p class="lead">{t("Daraus lerne ich Adresse, Steuernummer, Konto und wie ihr nummeriert. Die nächste macht gleich da weiter.", "From it I learn your address, tax number, account and how you number them. The next one simply carries on.")}</p>{/if}
    </header>

    {#if !ready}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="drop" class:over class:wait={learning.now} ondragover={(e) => (e.preventDefault(), e.stopPropagation(), (over = true))} ondragleave={() => (over = false)} ondrop={(e) => (e.preventDefault(), e.stopPropagation(), (over = false), void learn(e.dataTransfer?.files))}>
        <button class="b p l" disabled={learning.now} onclick={() => pick?.click()}><Icon name="files" size={14} />{t("Rechnung auswählen", "Choose an invoice")}</button>
        <span class="mute">{t("oder hierher ziehen, als PDF oder Foto", "or drop it here, as a PDF or photo")}</span>
        <input bind:this={pick} type="file" accept="application/pdf,image/*,.xml" hidden onchange={(e) => learn(e.currentTarget.files)} />
      </div>
      {#if learning.fault}<Fault fault={learning.fault} small />{/if}
      {#if !hand}<button class="lk" onclick={() => (hand = true)}>{t("Ich habe keine und trage es selbst ein", "I have none and enter it myself")}</button>{/if}
    {/if}

    {#if c && (hand || ready || c.seller.name)}
      <details class="card" open={!ready}>
        <summary>{ready ? t("Euer Briefkopf", "Your letterhead") : t("Das brauche ich für gültige Rechnungen", "I need this for valid invoices")}{#if ready}<Icon name="check" size={14} />{/if}</summary>
        <div class="form">
          {#each fields as f (f[0])}<label class={["field", f[2], miss.has(f[0]) && "miss"]}><span>{f[1]}</span><input value={f[0] === "iban" ? (c.seller.iban ?? "").replace(/(.{4})(?=.)/g, "$1 ") : (c.seller[f[0]] ?? "")} onchange={(e) => save({ [f[0]]: e.currentTarget.value.trim() })} /></label>{/each}
          <label class="check wide"><input type="checkbox" checked={!!c.tax.small} onchange={(e) => small(e.currentTarget.checked)} />{t("Wir sind Kleinunternehmer und berechnen keine Umsatzsteuer", "We are a small business and charge no VAT")}</label>
        </div>
      </details>
    {/if}

    <ol class:soft={!ready}>
      <li>
        <b>{t("Der Blick aufs Geld", "An eye on the money")}</b>
        {#if d.known}<p class="t2">{t("Euer Konto kenne ich schon.", "I know your account already.")}</p>
        {:else}<Drop title={t("Einen Kontoauszug hierher ziehen", "Drop a bank statement here")} text={t("CAMT, MT940 oder CSV aus dem Online-Banking. Danach sehe ich, wer bezahlt hat und ob das Geld reicht.", "CAMT, MT940 or CSV from online banking. Then I see who has paid and whether the money lasts.")} />{/if}
      </li>
      <li>
        <b>{t("Was ihr schon habt", "What you already have")}</b>
        <a class="bring" href="/bring"><span class="ic"><Icon name="user" size={18} /></span><span>{t("Kunden, Preise und offene Rechnungen mitbringen", "Bring customers, prices and open invoices along")}<small>{t("Aus eurem alten Programm oder einer Tabelle. Tippen muss das niemand.", "From your old program or a table. Nobody has to type them in.")}</small></span><Icon name="caret" size={14} /></a>
      </li>
      <li>
        <b>{t("Und dann die Arbeit", "And then the work")}</b>
        <div class="acts"><button class={["b l", ready && "p"]} disabled={doing.now} onclick={write}><Icon name="plus" size={14} />{t("Erste Rechnung schreiben", "Write the first invoice")}</button><a class="b l" href="/expenses"><Icon name="clip" size={14} />{t("Belege abgeben", "Hand in bills")}</a></div>
      </li>
    </ol>
  </div>
  <div class="right" class:ready>{#if v?.page}{#key v.company.seller.name}<Paper page={v.page} />{/key}{/if}</div>
</div>

<style>
  .hello {
    display: grid;
    grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr);
    gap: 56px;
    align-items: start;
  }
  .left {
    display: grid;
    gap: 18px;
    justify-items: start;
  }
  .left > * {
    max-width: 100%;
  }
  header {
    display: grid;
    gap: 14px;
    justify-items: start;
  }
  .drop {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 18px;
    width: 100%;
    padding: 22px;
    border: 1.5px dashed color-mix(in oklch, var(--ink) 28%, transparent);
    border-radius: var(--r-lg);
    transition: border-color var(--d1) var(--ease);
  }
  .drop.over {
    border-color: var(--ink);
    background-color: var(--field);
  }
  details {
    width: 100%;
  }
  summary {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
    font-weight: 500;
    list-style: none;
  }
  .form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    margin-top: 16px;
  }
  .wide {
    grid-column: 1 / -1;
  }
  .miss input {
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  .check {
    display: flex;
    align-items: center;
    gap: 10px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  ol {
    display: grid;
    gap: 26px;
    width: 100%;
    margin-top: 14px;
    transition: opacity var(--d2) var(--ease);
  }
  .soft {
    opacity: 0.6;
  }
  .soft:is(:hover, :focus-within) {
    opacity: 1;
  }
  li {
    display: grid;
    gap: 12px;
  }
  li > b {
    font-weight: 600;
  }
  .bring {
    display: grid;
    grid-template-columns: auto 1fr auto;
    align-items: center;
    gap: 18px;
    padding: 18px 28px;
    border-radius: var(--r-card);
    background: var(--field);
    font-size: var(--t-lead);
    font-weight: 600;
    transition: background var(--d1) var(--ease);
  }
  .bring:hover {
    background: var(--tint-ink);
  }
  .bring > :global(svg) {
    rotate: -90deg;
  }
  .bring small {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 400;
    line-height: 1.45;
  }
  .ic {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 14px;
    background: var(--field);
  }
  .right {
    position: sticky;
    top: 40px;
    rotate: 1.6deg;
    transition: rotate var(--d3) var(--ease);
  }
  .right.ready {
    rotate: 0deg;
  }
  @container (max-width: 56.25rem) {
    .hello {
      grid-template-columns: minmax(0, 1fr);
      gap: 34px;
    }
    .right {
      position: static;
    }
  }
</style>
