<script lang="ts">
  // The price list. It writes itself from the papers that went out; what
  // someone changes here counts from then on.
  import { data, Doing, shortDay, t, tell, wrong } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { finds } from "../find.ts";
  import { api, plural, one, units, vats, type Price } from "../lib.ts";
  import Excel from "./Excel.svelte";
  import Num from "./Num.svelte";
  import PricesSheet from "./PricesSheet.svelte";
  const read = data(() => api.listPrices({}), ["price", "document"]);
  const all = $derived((read.value?.prices ?? []).toSorted((a, b) => a.title.localeCompare(b.title)));
  let find = $state(""), sheet = $state(false), fresh = $state<{ title: string; unit: string; price?: number }>();
  const shown = $derived(all.filter((p) => finds(find, p.price, p.title, p.text))), house = $derived(shown.filter((p) => p.set || (p.times ?? 0) > 1)), once = $derived(shown.filter((p) => !p.set && (p.times ?? 0) < 2));
  /** Said only where the tax is another one than usual. */
  const taxed = (p: Price) => (p.vat === "19" || p.vat === "7" || p.vat === "0" ? t(`mit ${p.vat} % Steuer`, `with ${p.vat}% tax`) : (vats.find(([k]) => k === p.vat)?.[1] ?? ""));
  const doing = new Doing();
  const same = (p: Price) => ({ title: p.title, text: p.text, unit: p.unit, price: p.price, vat: p.vat });
  async function save(p: Price, c: Partial<Price>) {
    try {
      if (c.unit && c.unit !== p.unit) await api.dropPrice({ title: p.title, unit: p.unit });
      await api.savePrices({ prices: [{ ...same(p), ...c }] });
    } catch (x) {
      wrong(x);
    }
    await read.again();
  }
  const drop = async (p: Price) => {
    try {
      await api.dropPrice({ title: p.title, unit: p.unit });
      tell(t(`„${p.title}“ schlage ich nicht mehr vor.`, `I no longer suggest “${p.title}”.`), { undo: true });
    } catch (x) {
      wrong(x);
    }
    await read.again();
  };
  const add = () =>
    doing.do(async () => {
      await api.savePrices({ prices: [{ title: fresh!.title, unit: fresh!.unit, price: fresh!.price ?? 0 }] });
      fresh = undefined;
      await read.again();
    }, true);
</script>

{#snippet row(p: Price)}
  <li>
    <span class="mid"><b>{p.title}</b><small>{[p.text, taxed(p), p.times ? t(`auf ${plural(p.times, ["Papier", "Papieren"], ["", ""])}, zuletzt ${shortDay(p.last!)}`, `on ${plural(p.times, ["", ""], ["paper", "papers"])}, last ${shortDay(p.last!)}`) : t("noch auf keinem Papier", "on no paper yet")].filter(Boolean).join(t(", ", ", "))}</small></span>
    <Num late money class="in" value={p.price} label={t(`Preis für ${p.title}`, `Price of ${p.title}`)} change={(n) => n && n !== p.price && void save(p, { price: n })} />
    <select class="in" aria-label={t(`Einheit von ${p.title}`, `Unit of ${p.title}`)} value={p.unit} onchange={(e) => void save(p, { unit: e.currentTarget.value })}>{#each units as u (u[0])}<option value={u[0]}>{one(u[0])}</option>{/each}</select>
    <button class="b q round sm" aria-label={t(`${p.title} nicht mehr vorschlagen`, `Stop suggesting ${p.title}`)} onclick={() => drop(p)}><Icon name="x" size={12} /></button>
  </li>
{/snippet}

{#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
{:else if !read.value}<div class="wait" style:height="320px"></div>
{:else}
  <section class="card">
    <p class="ct">{t("Was eure Arbeit kostet", "What your work costs")}</p>
    <p class="t2 small tip">{t("Die Liste schreibt sich aus euren Angeboten und Rechnungen. Beim Schreiben schlage ich daraus vor. Änderst du hier einen Preis, gilt er ab dem nächsten Papier. Verträge und was schon draußen ist, bleiben.", "The list writes itself from your quotes and invoices, and I suggest from it while you write. A price you change here counts from the next paper on. Contracts and what is already out stay as they are.")}</p>
    <div class="acts">
      <button class="b" onclick={() => (fresh = { title: "", unit: "piece" })}><Icon name="plus" size={14} />{t("Neuer Preis", "New price")}</button>
      {#if house.length > 1}<button class="b" onclick={() => (sheet = true)}>{t("Alle anpassen", "Adjust them all")}</button>{/if}
      <a class="b" href="/bring">{t("Liste übernehmen", "Import a list")}</a>
      {#if all.length > 10}<input class="in find" type="search" bind:value={find} placeholder={t("Suchen", "Search")} aria-label={t("Preise durchsuchen", "Search the prices")} />{/if}
    </div>
    {#if fresh}
      <form class="fresh" onsubmit={(e) => (e.preventDefault(), void add())}>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="in" autofocus required bind:value={fresh.title} placeholder={t("Tür einbauen", "Fit a door")} aria-label={t("Was", "What")} />
        <Num money class="in" value={fresh.price} label={t("Preis ohne Steuer", "Price without tax")} placeholder="0,00" change={(n) => (fresh!.price = n)} />
        <select class="in" aria-label={t("Einheit", "Unit")} bind:value={fresh.unit}>{#each units as u (u[0])}<option value={u[0]}>{one(u[0])}</option>{/each}</select>
        <button class="b p" disabled={doing.now}>{t("Merken", "Keep")}</button>
      </form>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {/if}
    {#if house.length}<ul>{#each house as p (p.title + p.unit)}{@render row(p)}{/each}</ul>
    {:else if !once.length}<p class="mute none">{find ? t("Dazu gibt es keinen Preis.", "There is no price like that.") : t("Noch leer. Nach der ersten Rechnung steht hier, was ihr genommen habt.", "Still empty. After your first invoice it says here what you charged.")}</p>{/if}
    {#if once.length}<details open={!!find || !house.length}><summary>{t(`Erst einmal berechnet (${once.length})`, `Billed once so far (${once.length})`)}</summary><ul>{#each once as p (p.title + p.unit)}{@render row(p)}{/each}</ul></details>{/if}
    <Excel count={plural(house.length + once.length, ["Preis", "Preise"], ["price", "prices"])} none={!house.length && !once.length} ask={{ list: "prices", text: find.trim() }} />
  </section>
{/if}
{#if sheet}<PricesSheet onclose={() => (sheet = false)} />{/if}

<style>
  .tip {
    max-width: 72ch;
  }
  .acts {
    margin: 16px 0 8px;
  }
  .find {
    flex: 1 1 200px;
    max-width: 280px;
    margin-left: auto;
  }
  li .b {
    color: var(--mute);
  }
  li,
  .fresh {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 120px 130px 32px;
    gap: 8px;
    align-items: center;
    padding: 8px 0;
  }
  .fresh {
    grid-template-columns: minmax(0, 1fr) 120px 130px auto;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  .mid {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .mid b {
    font-weight: 500;
  }
  small {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  details {
    margin-top: 12px;
  }
  .none {
    padding: 16px 0 4px;
  }
  @media (max-width: 40em) {
    .find {
      max-width: none;
    }
    li,
    .fresh {
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 32px;
      padding: 12px 0;
    }
    .fresh {
      grid-template-columns: 1fr 1fr;
    }
    .fresh .b {
      justify-self: start;
    }
    .mid,
    .fresh > :first-child {
      grid-column: 1 / -1;
    }
  }
</style>
