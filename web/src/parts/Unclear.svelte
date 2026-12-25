<script lang="ts">
  // Money nobody has explained yet: what it probably is as one yes, the other
  // papers and purposes one step deeper.
  import { data, day, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, signed, type Entry, type Out } from "../lib.ts";
  import Drop from "./Drop.svelte";
  import Kinds from "./Kinds.svelte";
  let { e, kinds }: { e: Entry; kinds?: Out<"listCategories"> } = $props();
  const read = data(() => api.getEntry({ id: e.id }), ["entry", "payment", "document", "expense"]);
  const all = $derived(read.value?.candidates ?? []);
  const best = $derived(all.filter((c) => c.hint));
  const rest = $derived(all.filter((c) => !c.hint));
  const sum = $derived(Math.abs(e.sum));
  const what = (ref: string) => (ref.startsWith("document") ? t("Rechnung", "Invoice") : t("Beleg", "Bill"));
  let more = $state<"" | "papers" | "purpose" | "lost">("");
  const doing = new Doing();
  const to = (refs: string[]) => doing.do(async () => (await api.assignEntry({ entry: e.id, papers: refs.map((ref) => ({ ref })) }), tell(t("Zugeordnet.", "Matched."), { undo: true })), true);
  const mean = (purpose: string) => doing.do(async () => (await api.setPurpose({ entry: e.id, purpose }), tell(t("Alles klar. Die nächste vom selben Absender erkenne ich dann.", "Got it. I will know the next one from the same sender."), { undo: true })), true);
  const lost = (category: string) => doing.do(async () => (await api.noPaper({ entry: e.id, category: category as never }), tell(t("Gut, ich frage nicht mehr danach. Die Steuer darin bekommt ihr ohne Beleg nicht zurück.", "Fine, I will not ask again. Without a bill you do not get the tax in it back."), { undo: true })), true);
  const purposes = $derived((kinds?.purposes ?? []).filter((p) => !!p.in === e.sum > 0));
</script>

<article class="card un" id="entry-{e.id}">
  <div class="mv">
    <span class="mute">{day(e.day)}</span>
    <b class="t-num">{signed(e.sum)}</b>
    <span>{e.name || t("Ohne Namen", "No name")}</span>
    {#if e.text}<small>{e.text}</small>{/if}
  </div>
  <div class="stack">
    {#if !read.value}<div class="wait" style:height="96px"></div>
    {:else}
      {#if best.length && !more}
        <p>{best.length > 1 ? t("Das könnte beides zusammen sein:", "This could be these together:") : t("Das gehört vermutlich hierzu:", "This probably belongs here:")}</p>
        <div class="ps">{#each best as c (c.ref + (c.said ?? ""))}<div class="leaf"><span>{what(c.ref)} {c.text}</span><b>{c.printed ?? exact(c.rest)}</b><span class="cut">{c.name}</span></div>{/each}</div>
        {#if best.length === 1 && best[0]!.said}<p class="t2 small">{best[0]!.said === "cash" ? t("Es ist als bar bezahlt eingetragen. Mit deinem Ja zählt diese Bewegung stattdessen.", "It is entered as paid in cash. With your yes this movement counts instead.") : t("Es ist schon als bezahlt eingetragen. Mit deinem Ja steht dahinter diese Bewegung.", "It is entered as paid already. With your yes this movement stands behind it.")}</p>
        {:else if best.length === 1 && !best[0]!.printed && best[0]!.rest - sum > 0.004}<p class="t2 small">{t(`Danach bleiben noch ${exact(best[0]!.rest - sum)} offen.`, `After that ${exact(best[0]!.rest - sum)} are still open.`)}</p>{/if}
        <div class="acts"><button class="b p" disabled={doing.now} onclick={() => to(best.map((c) => c.ref))}><Icon name="check" size={14} />{t("Ja, stimmt", "Yes, that is it")}</button><button class="b" onclick={() => (more = rest.length ? "papers" : "purpose")}>{t("Nein, etwas anderes", "No, something else")}</button></div>
      {:else if !more && e.sum < 0}
        <p>{t("Dazu fehlt mir der Beleg.", "I have no bill for this.")}</p>
        <Drop slim title={t("Beleg hierher ziehen oder fotografieren", "Drop the bill here or take a photo")} />
        <div class="acts">
          {#if rest.length}<button class="b" onclick={() => (more = "papers")}>{t("Ist schon da", "It is here already")}</button>{/if}
          <button class="b" onclick={() => (more = "purpose")}>{t("Braucht keinen", "It needs none")}</button>
          <button class="b" onclick={() => (more = "lost")}>{t("Ist verloren", "It is lost")}</button>
        </div>
      {:else}
        {@const papers = more === "papers" || (!more && rest.length)}
        <p>{more === "lost" ? t("Wofür war das?", "What was it for?") : papers ? t("Wozu gehört es?", "What does it belong to?") : t("Was war das?", "What was it?")}</p>
        {#if papers}
          <div class="pick">{#each more ? all : rest as c (c.ref + (c.said ?? ""))}<button disabled={doing.now} onclick={() => to([c.ref])}><span class="cut">{c.name}</span><small>{what(c.ref)} {c.text}{#if c.said}, {c.said === "cash" ? t("bar eingetragen", "entered as cash") : t("schon als bezahlt eingetragen", "entered as paid already")}{/if}</small><b>{c.printed ?? exact(c.rest)}</b></button>{/each}</div>
          <div class="acts"><button class="b q" onclick={() => (more = "purpose")}>{t("Es gehört zu keinem Papier", "It belongs to no paper")}</button></div>
        {:else if more === "lost"}
          <Kinds all={kinds?.categories ?? []} off={doing.now} pick={lost} />
        {:else}
          <div class="chips">{#each purposes as p (p.key)}<button class="b sm" disabled={doing.now} onclick={() => mean(p.key)}>{p.name}</button>{/each}</div>
          {#if e.sum < 0}<details><summary>{t("Kosten, für die es einen Vertrag gibt, wie Miete", "A cost with a contract, such as rent")}</summary><Kinds all={kinds?.categories ?? []} off={doing.now} pick={mean} /></details>{/if}
        {/if}
        {#if more}<button class="lk" onclick={() => (more = "")}>{t("Zurück", "Back")}</button>{/if}
      {/if}
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    {/if}
  </div>
</article>

<style>
  .un {
    display: grid;
    grid-template-columns: minmax(180px, 2fr) minmax(0, 5fr);
    gap: 32px;
    align-items: start;
  }
  .mv {
    display: grid;
    gap: 2px;
  }
  .mv .t-num {
    font-size: 1.875rem;
  }
  .mv small {
    color: var(--mute);
  }
  .stack {
    gap: 12px;
    justify-items: start;
  }
  .stack > :global(*) {
    max-width: 100%;
  }
  .stack > .wait,
  .stack > :global(.drop) {
    width: 100%;
  }
  .ps {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .leaf {
    display: grid;
    gap: 1px;
    min-width: 200px;
    padding: 12px 16px;
    border-radius: 6px;
    background: light-dark(#fff, #f1f0ee);
    color: #17181c;
    box-shadow:
      0 0 0 1px #17181c14,
      0 8px 18px -12px #00000059;
  }
  .leaf span {
    color: #64676e;
    font-size: var(--t-sm);
  }
  .pick {
    display: grid;
    width: 100%;
  }
  .pick button {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto 110px;
    gap: 14px;
    align-items: center;
    min-height: 44px;
    padding: 0 12px;
    margin: 0 -12px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    text-align: left;
  }
  .pick button:hover {
    background: var(--field);
  }
  .pick small {
    color: var(--mute);
  }
  .pick b {
    text-align: right;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  details[open] summary {
    margin-bottom: 10px;
  }
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  @container (max-width: 40rem) {
    .un {
      grid-template-columns: minmax(0, 1fr);
      gap: 18px;
    }
    .pick button {
      grid-template-columns: minmax(0, 1fr) auto;
      margin: 0;
      padding: 8px 0;
    }
    .pick small {
      grid-row: 2;
    }
  }
</style>
