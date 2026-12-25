<script lang="ts">
  // What somebody paid for the company: hand it in, say what only they know, see when it comes back.
  import { at, first, t, type Data, type Me } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, either, exact, greeting, iban, plural, standOf, titleOf, type Bill, type Mine } from "../lib.ts";
  import Bills from "../parts/Bills.svelte";
  import Drop from "../parts/Drop.svelte";
  import MyAccount from "../parts/MyAccount.svelte";
  import MyAsk from "../parts/MyAsk.svelte";
  import MySheet from "../parts/MySheet.svelte";
  import TripSheet from "../parts/TripSheet.svelte";

  let { me, mine }: { me: Me; mine: Data<Mine> } = $props();
  const m = $derived(mine.value);
  const asks = $derived((m?.receipts ?? []).filter((r) => r.state === "ask"));
  const rows = $derived((m?.receipts ?? []).map((r): Bill => ({ id: r.id, state: "ok", name: titleOf(r), text: r.trip ? r.trip.purpose : r.shop ? r.text : "", day: r.date || undefined, at: r.at, gross: r.euros ?? r.gross ?? 0, paid: 0, how: "", page: r.pages[0] })));
  const stand = (b: Bill) => standOf(m!.receipts.find((r) => r.id === b.id)!);
  const checks = $derived(m?.checking ? t(`${m.back ? "Weitere " : ""}${exact(m.checking)} sieht sich vorher ${either(m.keepers)} an.`, `${either(m.keepers)} looks at ${m.back ? "another " : ""}${exact(m.checking)} first.`) : "");
  const where = $derived(m?.back && m.iban ? t(`Das Geld kommt mit der nächsten Überweisung auf dein Konto ${iban(m.iban)}.`, `The money comes to your account ${iban(m.iban)} with the next transfer.`) : "");

  const touch = matchMedia("(pointer: coarse)").matches; // nothing to drag from
  let own = $state(true), sheet = $state<"trip" | "none">();
  const give = async (files: number[]) => {
    const got = await api.handIn({ files, paid: own ? "me" : "company" });
    if (!got) return; // no network: it waits on the device, and they were told
    await mine.again();
    const n = got.receipts.length;
    return [
      n && t(n === 1 ? "Danke, ich lese ihn gleich." : `Danke, ich lese die ${n} Belege gleich.`, n === 1 ? "Thank you, I read it right away." : `Thank you, I read the ${n} receipts right away.`),
      got.known && t(got.known === 1 ? "Einen davon habe ich schon." : `${got.known} davon habe ich schon.`, `I have ${plural(got.known, ["", ""], ["of them", "of them"])} already.`),
    ].filter(Boolean).join(" ");
  };
</script>

<div class="page">
  {#if mine.fault && !m}<Fault fault={mine.fault} again={mine.again} />
  {:else if !m}<div class="head"><div class="wait" style:height="96px"></div></div><div class="wait" style:height="320px"></div>
  {:else}
    <header class="head">
      <p class="eyebrow">{greeting()}, {first(me.person.name)}.</p>
      <h1 class="headline">{m.back ? t(`Du bekommst ${exact(m.back)} zurück.`, `You get ${exact(m.back)} back.`) : m.checking ? t(`${exact(m.checking)} sind eingereicht.`, `${exact(m.checking)} is handed in.`) : m.receipts.length ? t("Alles ist erledigt.", "Everything is settled.") : t("Hast du etwas für die Firma bezahlt?", "Did you pay for something for the company?")}</h1>
      {#if where || checks}<p class="lead">{[where, checks].filter(Boolean).join(" ")}</p>{:else if !m.receipts.length}<p class="lead">{t("Gib den Beleg hier ab, dann bekommst du dein Geld zurück.", "Hand in the receipt here, and you get your money back.")}</p>{/if}
    </header>

    <section class="give">
      <Drop file={Number(at.query.get("file")) || undefined} {give} title={touch ? t("Beleg fotografieren", "Take a photo of the receipt") : t("Beleg fotografieren oder hierher ziehen", "Take a photo of the receipt or drop it here")} text={t("Kassenzettel, Rechnung, Fahrkarte. Auch mehrere auf einmal.", "Receipts, invoices, tickets. Several at once are fine.")} />
      <div class="under">
        <div class="paid"><span id="who-paid">{t("Bezahlt hat", "Paid by")}</span><div class="seg" role="radiogroup" aria-labelledby="who-paid"><button role="radio" aria-checked={own} onclick={() => (own = true)}>{t("Ich selbst", "Myself")}</button><button role="radio" aria-checked={!own} onclick={() => (own = false)}>{t("Die Firma", "The company")}</button></div></div>
        <div class="acts">
          <button class="b" onclick={() => (sheet = "trip")}><Icon name="plus" size={14} />{t("Fahrt oder Reise", "A drive or a trip")}</button>
          <button class="b" onclick={() => (sheet = "none")}><Icon name="write" size={14} />{t("Ich habe keinen Beleg", "I have no receipt")}</button>
        </div>
      </div>
    </section>

    {#if !m.iban && (m.back || m.checking)}<MyAccount {mine} />{/if}
    {#each asks as r (r.id)}<MyAsk {r} done={mine.again} />{/each}

    <section class="card">
      {#if rows.length}<Bills bills={rows} {stand} />
      {:else}<Empty mood="hello" title={t("Hier steht dann, was du abgegeben hast.", "What you handed in will stand here.")} text={t("Du siehst bei jedem Beleg, ob das Geld schon unterwegs ist.", "For each receipt you see whether the money is on its way.")} />{/if}
    </section>
  {/if}
  {#if sheet === "trip"}<TripSheet mine saved={() => void mine.again()} onclose={() => (sheet = undefined)} />
  {:else if sheet}<MySheet saved={mine.again} onclose={() => (sheet = undefined)} />{/if}
</div>

<style>
  .give {
    display: grid;
    gap: 12px;
  }
  .under {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 24px;
  }
  .paid {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
</style>
