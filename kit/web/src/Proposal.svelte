<script lang="ts">
  // A prepared step: what it is, why now, the thing itself to look at and
  // change, and one yes. Whoever says no can say why; the agent learns from it.
  import Icon from "@cell/ui/Icon.svelte";
  import type { Snippet } from "svelte";
  import { call, Fault as Broken, lastAct } from "./api.ts";
  import Avatar from "./Avatar.svelte";
  import { lookOf, type Proposal } from "./cards.svelte.ts";
  import Fault from "./Fault.svelte";
  import { here, team, type Colleague } from "./me.svelte.ts";
  import Menu from "./Menu.svelte";
  import Prose from "./Prose.svelte";
  import { Doing, tell } from "./say.svelte.ts";
  import { talk } from "./talk.svelte.ts";
  import { ahead, day, first, say, t, time, utc, when } from "./words.ts";

  let { p, lead, again }: { p: Proposal; lead?: Snippet; again?: () => void } = $props();
  const look = $derived(lookOf(p));
  let patch = $state.raw<Record<string, any>>({});
  const input = $derived({ ...p.input, ...patch });
  const over = $derived(p.state !== "open" && p.state !== "failed");
  const doing = new Doing();
  // What stands in place of the buttons while one says more: why not, who else, when.
  let more = $state<"" | "no" | "hand" | "time">(""), reason = $state(""), colleagues = $state.raw<Colleague[]>([]);
  const me = $derived(here.me?.person.sub ?? "");
  const theirs = $derived(p.for && p.for !== me ? (here.team?.find((c) => c.sub === p.for)?.name ?? "") : "");
  $effect(() => {
    if (p.for && p.for !== me) void team().catch(() => {});
  });

  const yes = (at?: string) =>
    doing.do(async () => {
      await call("acceptProposal", { id: p.id, at, changes: Object.keys(patch).length ? patch : undefined });
      const act = lastAct();
      more = "";
      tell(at ? t(`Abgemacht: ${when(at)}.`, `Agreed: ${when(at)}.`) : look.did ? say(look.did) : t("Erledigt.", "Done."), { act: act || undefined });
      again?.();
    }, true);
  const times = () => {
    const monday = [1, 2, 3, 4, 5, 6, 7].find((n) => new Date(ahead(n, 12)).getUTCDay() === 1)!;
    return [...new Set([1, monday])].map((n) => ({ label: when(ahead(n, 8)).replace(/^./, (c) => c.toUpperCase()), press: () => void yes(ahead(n, 8)) }));
  };
  const later = (days: number) =>
    doing.do(async () => {
      const until = ahead(days, 7);
      await call("postponeProposal", { id: p.id, until });
      tell(t(`Kommt ${day(until)} wieder.`, `Comes back ${day(until)}.`), { undo: true });
      again?.();
    });
  // Not yet after all: it is on the desk again.
  const back = () => doing.do(async () => (await call("postponeProposal", { id: p.id, until: new Date().toISOString() }), again?.()));
  const hand = (to: string, name = "") =>
    doing.do(async () => {
      await call("handProposal", { id: p.id, to });
      more = "";
      tell(to === "me" ? t("Liegt jetzt bei dir.", "It is yours now.") : name ? t(`Liegt jetzt bei ${name}.`, `${name} has it now.`) : t("Nimmt sich jetzt, wer zuerst kommt.", "Whoever comes first takes it now."), { undo: true });
      again?.();
    });
  const choose = () => doing.do(async () => ((colleagues = (await team()).filter((c) => c.sub !== (p.for || me))), (more = "hand")));
  const decline = () =>
    doing.do(async () => {
      await call("declineProposal", { id: p.id, reason: reason.trim() || undefined });
      more = "";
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
          : p.state === "timed"
            ? t(`Abgemacht für ${day(p.until ?? "")} um ${time(p.until ?? "")}`, `Agreed for ${day(p.until ?? "")} at ${time(p.until ?? "")}`)
            : t("Nicht mehr nötig", "No longer needed"),
  );
  // Agreed for later and did not work: the card is back and says why.
  const went = $derived.by(() => {
    try {
      return p.state === "failed" && p.result ? new Broken(JSON.parse(p.result)) : undefined;
    } catch {
      return undefined;
    }
  });
  const plain = $derived(Object.entries(input).filter(([, v]) => v !== "" && v != null && typeof v !== "object"));
</script>

<article class="p" class:over aria-label={p.title}>
  <header>
    <div class="h">
      {@render lead?.()}
      <h3>{p.title}</h3>
    </div>
    {#if over}<span class="tag"><Icon name={p.state === "done" ? "check" : p.state === "later" || p.state === "timed" ? "clock" : "x"} size={12} />{settled}</span>
    {:else if theirs}<span class="tag">{t(`Liegt bei ${first(theirs)}`, `With ${first(theirs)}`)}</span>{/if}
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
  {#if doing.fault}<Fault fault={doing.fault} small />{:else if went}<Fault fault={went} small />{/if}
  {#if p.state === "timed"}
    <div class="acts">
      <button class="b" disabled={doing.now} onclick={() => yes()}>{t("Doch gleich", "Do it now")}</button>
      <button class="b q" disabled={doing.now} onclick={back}>{t("Doch noch nicht", "Not yet after all")}</button>
    </div>
  {:else if !over}
    {#if more === "no"}
      <form class="no" onsubmit={(e) => (e.preventDefault(), decline())}>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="in" bind:value={reason} autofocus placeholder={t("Warum nicht? Hilft mir beim nächsten Mal.", "Why not? It helps me next time.")} aria-label={t("Warum nicht?", "Why not?")} onkeydown={(e) => e.key === "Escape" && ((more = ""), e.stopPropagation())} />
        <button class="b" disabled={doing.now}>{t("Weg damit", "Drop it")}</button>
      </form>
    {:else if more === "time"}
      <form class="no" onsubmit={(e) => (e.preventDefault(), void yes(utc(new FormData(e.currentTarget).get("at") as string)))}>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="in" type="datetime-local" name="at" required autofocus aria-label={t("Wann?", "When?")} onkeydown={(e) => e.key === "Escape" && ((more = ""), e.stopPropagation())} />
        <button class="b p" disabled={doing.now}>{t("Dann", "Then")}</button>
        <button type="button" class="b q" onclick={() => (more = "")}>{t("Zurück", "Back")}</button>
      </form>
    {:else if more === "hand"}
      <div class="hand" role="group" aria-label={t("Weitergeben an", "Hand on to")}>
        {#each colleagues as c (c.sub)}
          <button class="b" disabled={doing.now} onclick={() => hand(c.sub, first(c.name))}><Avatar name={c.name} size={20} />{c.name}</button>
        {/each}
        {#if p.for}<button class="b" disabled={doing.now} onclick={() => hand("")}>{t("Wer zuerst kommt", "Whoever comes first")}</button>{/if}
        <button class="b q" onclick={() => (more = "")}>{t("Zurück", "Back")}</button>
      </div>
    {:else}
      <div class="veil" aria-hidden="true"><i></i></div>
      <div class="acts bar">
        <span class="yes" class:two={look.later}>
          <button class="b p l" disabled={doing.now} onclick={() => yes()}>{look.yes ? say(look.yes) : t("Ja, machen", "Yes, do it")}</button>
          {#if look.later}<Menu label={t("Später machen", "Do it later")} class="b p l at" items={[...times(), { label: t("Andere Zeit", "Another time"), press: () => (more = "time") }]}><Icon name="caret" size={12} /></Menu>{/if}
        </span>
        <button class="b l" onclick={() => talk.begin({ ref: `proposal/${p.id}`, label: p.title })}><Icon name="ai" size={14} /><span class="long">{t("Ändern lassen", "Have it changed")}</span><span class="short">{t("Ändern", "Change")}</span></button>
        <Menu
          label={t("Nicht jetzt", "Not now")}
          class="b q l"
          items={[
            { label: t("Morgen wieder", "Again tomorrow"), press: () => later(1) },
            { label: t("In einer Woche", "In a week"), press: () => later(7) },
            { label: t("In einem Monat", "In a month"), press: () => later(30) },
            "-",
            ...(p.for && p.for !== me ? [{ label: t("Zu mir nehmen", "Take it over"), press: () => void hand("me") }] : []),
            ...(here.me?.team ? [{ label: t("Weitergeben", "Hand it on"), press: () => void choose() }] : []),
            { label: t("Brauche ich nicht", "I do not need this"), press: () => (more = "no") },
          ]}>{t("Nicht jetzt", "Not now")}</Menu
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
  .hand {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  /* One yes with a second way: now, or at a time. */
  .yes {
    display: inline-flex;
    gap: 1px;
  }
  .two > .b {
    border-top-right-radius: 6px;
    border-bottom-right-radius: 6px;
  }
  .yes :global(.at) {
    padding: 0 14px 0 11px;
    border-top-left-radius: 6px;
    border-bottom-left-radius: 6px;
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
    .bar :global(.b.p:not(.at)) {
      padding: 0 20px;
    }
  }
</style>
