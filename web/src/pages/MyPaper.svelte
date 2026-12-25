<script lang="ts">
  // One receipt or trip of somebody's own: the paper, how it stands, and what they can still put right.
  import { Doing, go, t, talk, tell, titled, type Data } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, either, exact, inCoin, onPaper, standOf, titleOf, type In, type Mine } from "../lib.ts";
  import Dot from "../parts/Dot.svelte";
  import MyFields from "../parts/MyFields.svelte";
  import Slip from "../parts/Slip.svelte";
  import TripSheet from "../parts/TripSheet.svelte";

  let { id, mine }: { id: number; mine: Data<Mine> } = $props();
  const r = $derived(mine.value?.receipts.find((x) => x.id === id));
  titled(() => r && titleOf(r));
  $effect(() => {
    talk.ref = `expense/${id}`;
    return () => (talk.ref = "");
  });
  type Said = In<"changeMine">["change"];
  let said = $state<Said>({}), trip = $state(false);
  const v = $derived<Said>({ gross: r?.gross, currency: r?.currency, date: r?.date, shop: r?.shop, text: r?.text, paid: r?.paid, occasion: r?.occasion, guests: r?.guests, note: r?.note, ...said });
  const changed = $derived(Object.keys(said).some((k) => (said[k as "text"] ?? "") !== (r?.[k as "text"] ?? "")));
  // What is missing stands first. It can still be told when the money is back already.
  const asks = $derived(r?.state === "ask" ? (r.asks ?? []) : []);
  const rest = $derived(r?.free ? ["gross", "date", "shop", "text", ...(v.occasion || v.guests ? ["occasion", "guests"] : []), ...(r.noReceipt ? [] : ["paid"])].filter((k) => !asks.includes(k)) : []);
  const doing = new Doing();
  const save = (e: SubmitEvent) => {
    e.preventDefault();
    void doing.do(async () => {
      if (!(await api.changeMine({ id, change: said }))) return;
      await mine.again();
      said = {};
      tell(t("Berichtigt.", "Corrected."), { undo: true });
    }, true);
  };
  const withdraw = () =>
    doing.do(async () => {
      await api.withdrawMine({ id });
      await go("/");
      tell(t("Zurückgezogen.", "Withdrawn."), { undo: true });
    });
  const facts = $derived(
    ([
      [t("Wann", "When"), onPaper(r?.date, t("de", "en"))],
      [t("Wo", "Where"), r?.shop],
      [t("Wofür", "What for"), r?.trip ? r.trip.purpose : r?.text],
      [t("Worum es ging", "What it was about"), r?.occasion],
      [t("Wer dabei war", "Who took part"), r?.guests],
      [t("Bezahlt hat", "Paid by"), r?.trip ? undefined : r?.paid === "company" ? t("Die Firma", "The company") : r?.paid === "nobody" ? t("Noch niemand", "Nobody yet") : t("Du selbst", "Yourself")],
      [t("Notiz", "Note"), r?.note],
    ] as [string, string | undefined][]).filter((x) => x[1]),
  );
</script>

<div class="page">
  <a class="lk back" href="/"><Icon name="back" size={14} />{t("Meine Belege", "My receipts")}</a>
  {#if mine.fault && !mine.value}<Fault fault={mine.fault} again={mine.again} />
  {:else if !mine.value}<div class="desk"><div class="wait" style:height="600px"></div><div class="wait" style:height="220px"></div></div>
  {:else if !r}
    <header class="head">
      <h1 class="headline">{t("Diesen Beleg finde ich bei dir nicht.", "I do not find this receipt among yours.")}</h1>
      <p class="lead">{t(`Vielleicht hast du ihn zurückgezogen, oder er gehört jemand anderem. Frag sonst ${either(mine.value.keepers)}.`, `You may have withdrawn it, or it belongs to somebody else. Else ask ${either(mine.value.keepers)}.`)}</p>
    </header>
  {:else}
    {@const s = standOf(r)}
    <div class="desk">
      <Slip pages={r.pages} name={titleOf(r)} />
      <aside>
        <section class="card now">
          <div class="sum">
            <h1>{titleOf(r)}</h1>
            <p class="t-num">{r.gross ? (r.currency ? inCoin(r.gross, r.currency) : exact(r.gross)) : "…"}</p>
            {#if r.euros}<p class="t2">{t(`In Euro sind das ${exact(r.euros)}.`, `In euros that is ${exact(r.euros)}.`)}</p>{/if}
            <Dot tone={s.tone} text={r.says} />
          </div>
          {#if r.free}<div class="acts">
            {#if r.trip}<button class="b" onclick={() => (trip = true)}><Icon name="write" size={14} />{t("Reise ändern", "Change the trip")}</button>{/if}
            <button class="b q" disabled={doing.now} onclick={withdraw}>{t("Zurückziehen", "Withdraw it")}</button>
          </div>{:else if r.state !== "back" && r.state !== "refused"}<p class="mute small">{t(`Stimmt etwas nicht? Sag ${either(mine.value.keepers)} Bescheid, sie ändern es für dich.`, `Is something wrong? Tell ${either(mine.value.keepers)}, they change it for you.`)}</p>{/if}
        </section>
        {#if r.trip?.lines.length}
          <section class="card"><h2 class="ct">{t("So kommt es zusammen", "How it adds up")}</h2>
            <ul class="lines">{#each r.trip.lines as l, i (i)}<li><span>{l.title}<small>{l.text}{#if l.sum}, {l.sum}{/if}</small></span><b>{l.is}</b></li>{/each}</ul>
          </section>
        {/if}
        {#if !r.trip && r.state !== "reading" && (rest.length || asks.length)}
          <form class="card form" onsubmit={save}>
            {#each [[t("Das fehlt noch", "This is still missing"), asks], [r.noReceipt ? t("Das hast du eingetragen", "This is what you entered") : t("Das steht darauf", "This is what it says"), rest]] as const as [head, only] (head)}
              {#if only.length}<h2 class="ct">{head}</h2><MyFields {v} {only} put={(c) => (said = { ...said, ...c })} />{/if}
            {/each}
            {#if doing.fault}<Fault fault={doing.fault} small />{/if}
            {#if changed}<div class="acts"><button class="b p l" disabled={doing.now}>{t("Speichern", "Save")}</button><button type="button" class="b l" onclick={() => (said = {})}>{t("Doch nicht", "Never mind")}</button></div>{/if}
          </form>
        {:else if facts.length}
          <section class="card"><dl>{#each facts as f (f[0])}<div><dt>{f[0]}</dt><dd>{f[1]}</dd></div>{/each}</dl></section>
        {/if}
      </aside>
    </div>
    {#if trip}<TripSheet own={r} saved={() => void mine.again()} onclose={() => (trip = false)} />{/if}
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
  aside {
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  .now,
  .form {
    display: grid;
    gap: 16px;
  }
  .form .ct {
    margin-bottom: 0;
  }
  .sum {
    display: grid;
    gap: 4px;
  }
  .sum h1 {
    color: var(--t2);
    font-size: var(--t-body);
    font-weight: 500;
  }
  .lines li {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 9px 0;
  }
  .lines li + li,
  dl > div + div {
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
  dl > div {
    display: grid;
    grid-template-columns: 9rem minmax(0, 1fr);
    gap: 12px;
    padding: 9px 0;
  }
  dt {
    color: var(--mute);
  }
  dd {
    overflow-wrap: anywhere;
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
