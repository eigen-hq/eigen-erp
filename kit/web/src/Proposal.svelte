<script lang="ts">
  // A prepared step: what it is, why now, the thing itself to look at and
  // change, and one yes. Whoever says no can say why; the agent learns from it.
  import Icon from "@cell/ui/Icon.svelte";
  import type { Snippet } from "svelte";
  import { asFault, call, lastAct } from "./api.ts";
  import { lookOf, type Proposal } from "./cards.svelte.ts";
  import Fault from "./Fault.svelte";
  import Menu from "./Menu.svelte";
  import Prose from "./Prose.svelte";
  import { Doing, tell } from "./say.svelte.ts";
  import { talk } from "./talk.svelte.ts";
  import { day, say, t } from "./words.ts";

  let { p, lead, again }: { p: Proposal; lead?: Snippet; again?: () => void } = $props();
  const look = $derived(lookOf(p));
  let patch = $state.raw<Record<string, any>>({});
  const input = $derived({ ...p.input, ...patch });
  const over = $derived(p.state !== "open" && p.state !== "failed");
  const doing = new Doing();
  let no = $state(false), reason = $state("");

  const yes = () =>
    doing.do(async () => {
      await call("acceptProposal", { id: p.id, changes: Object.keys(patch).length ? patch : undefined });
      const act = lastAct();
      tell(look.did ? say(look.did) : t("Erledigt.", "Done."), { act: act || undefined });
      again?.();
    }, true);
  const later = (days: number) =>
    doing.do(async () => {
      const d = new Date();
      d.setDate(d.getDate() + days);
      d.setHours(7, 0, 0, 0);
      await call("postponeProposal", { id: p.id, until: d.toISOString().replace(/\.\d+Z/, "Z") });
      tell(t(`Kommt ${day(d.toISOString())} wieder.`, `Comes back ${day(d.toISOString())}.`), { undo: true });
      again?.();
    });
  const decline = () =>
    doing.do(async () => {
      await call("declineProposal", { id: p.id, reason: reason.trim() || undefined });
      no = false;
      tell(reason.trim() ? t("Gut, das merke ich mir.", "All right, I will keep that in mind.") : t("Gut, dann nicht.", "All right, then not."), { undo: true });
      again?.();
    });
  const settled = $derived(
    p.state === "done"
      ? t("Erledigt", "Done")
      : p.state === "no"
        ? t("Abgelehnt", "Declined")
        : p.state === "later"
          ? t(`Kommt ${day(p.until ?? "")} wieder`, `Comes back ${day(p.until ?? "")}`)
          : t("Nicht mehr nötig", "No longer needed"),
  );
  const plain = $derived(Object.entries(input).filter(([, v]) => v !== "" && v != null && typeof v !== "object"));
</script>

<article class="p" class:over aria-label={p.title}>
  <header>
    <div class="h">
      {@render lead?.()}
      <h3>{p.title}</h3>
    </div>
    {#if over}<span class="tag"><Icon name={p.state === "done" ? "check" : p.state === "later" ? "clock" : "x"} size={12} />{settled}</span>{/if}
  </header>
  {#if p.why || p.without}
    <div class="why">
      {#if p.why}<Prose text={p.why} />{/if}
      {#if p.without && !over}<p class="without">{t("Wenn nicht: ", "If not: ")}{p.without}</p>{/if}
    </div>
  {/if}
  {#if look.card}
    <look.card {p} {input} change={(x) => (patch = { ...patch, ...x })} done={over} />
  {:else if plain.length}
    <dl>{#each plain as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
  {/if}
  {#if doing.fault}<Fault fault={asFault(doing.fault)} small />{/if}
  {#if !over}
    {#if no}
      <form class="no" onsubmit={(e) => (e.preventDefault(), decline())}>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="in" bind:value={reason} autofocus placeholder={t("Warum nicht? Hilft mir beim nächsten Mal.", "Why not? It helps me next time.")} aria-label={t("Warum nicht?", "Why not?")} onkeydown={(e) => e.key === "Escape" && ((no = false), e.stopPropagation())} />
        <button class="b" disabled={doing.now}>{t("Weg damit", "Drop it")}</button>
      </form>
    {:else}
      <div class="veil" aria-hidden="true"><i></i></div>
      <div class="acts bar">
        <button class="b p l" disabled={doing.now} onclick={yes}>{look.yes ? say(look.yes) : t("Ja, machen", "Yes, do it")}</button>
        <button class="b l" onclick={() => talk.begin({ ref: `proposal/${p.id}`, label: p.title })}><Icon name="ai" size={14} />{t("Ändern lassen", "Have it changed")}</button>
        <Menu
          label={t("Nicht jetzt", "Not now")}
          class="b q l"
          items={[
            { label: t("Morgen wieder", "Again tomorrow"), press: () => later(1) },
            { label: t("In einer Woche", "In a week"), press: () => later(7) },
            { label: t("In einem Monat", "In a month"), press: () => later(30) },
            "-",
            { label: t("Brauche ich nicht", "I do not need this"), press: () => (no = true) },
          ]}><span class="long">{t("Nicht jetzt", "Not now")}</span><span class="short"><Icon name="clock" size={16} /></span></Menu
        >
      </div>
    {/if}
  {/if}
</article>

<style>
  .p {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }
  .h {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  h3 {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.25;
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  .why {
    color: var(--t2);
    line-height: 1.5;
  }
  .without {
    margin-top: 4px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .over {
    opacity: 0.72;
  }
  .no {
    display: flex;
    gap: 8px;
  }
  .no .b {
    height: 40px;
  }
  /* The yes stays in reach while one reads: above the line, as long as the card is in sight. */
  .bar {
    position: sticky;
    z-index: 2;
    bottom: 92px;
    margin-top: 6px;
  }
  /* What runs on below fades out before it, down to the lower edge of the window. */
  .veil {
    position: absolute;
    z-index: 1;
    inset: 0 -4px;
    display: flex;
    align-items: flex-end;
    overflow: clip;
    pointer-events: none;
  }
  .veil i {
    position: sticky;
    bottom: 0;
    flex: 1;
    height: 156px;
    margin-bottom: -92px;
    background: linear-gradient(var(--shade, var(--surface)), var(--shade, var(--surface))), var(--bg-page);
    mask: linear-gradient(transparent, #000 20px);
  }
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 6px 16px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  dt {
    color: var(--mute);
  }
  dd {
    overflow-wrap: anywhere;
    white-space: pre-line;
  }
  .short {
    display: none;
  }
  @media (max-width: 480px) {
    .long {
      display: none;
    }
    .short {
      display: contents;
    }
  }
  @media (max-width: 720px) {
    .bar {
      flex-wrap: nowrap;
      gap: 6px;
    }
    .bar :global(.b) {
      padding: 0 13px;
      font-size: var(--t-sm);
    }
    .bar :global(.b.p) {
      padding: 0 20px;
    }
  }
</style>
