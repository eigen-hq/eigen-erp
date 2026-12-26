<script module lang="ts">
  /** When the last yes was said. The next card takes its place under the finger, and a second press is no yes to it. */
  let said = 0;
</script>

<script lang="ts">
  // A prepared step: what it is, why now, the thing itself to look at and
  // change, and one yes. Whoever says no can say why; the agent learns from it.
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack, type Snippet } from "svelte";
  import { call, Fault as Broken } from "./api.ts";
  import Avatar from "./Avatar.svelte";
  import { lookOf, type Proposal } from "./cards.svelte.ts";
  import { draft } from "./draft.ts";
  import Fault from "./Fault.svelte";
  import { forCard } from "./later.svelte.ts";
  import { here, team, type Colleague } from "./me.svelte.ts";
  import Menu from "./Menu.svelte";
  import Prose from "./Prose.svelte";
  import { Doing, tell } from "./say.svelte.ts";
  import { begin, shown } from "./shown.ts";
  import { talk } from "./talk.svelte.ts";
  import { ahead, day, daysTo, first, onDay, say, t, time, utc, when } from "./words.ts";

  let { p, lead, again }: { p: Proposal; lead?: Snippet; again?: () => void } = $props();
  const look = $derived(lookOf(p));
  // What the person changed and nobody heard of yet outlives the page.
  const kept = `card/${untrack(() => p.id)}`;
  let patch = $state.raw<Record<string, any>>(draft.get(kept) ?? {});
  const change = (x: Record<string, any>) => draft.set(kept, (patch = { ...patch, ...x }));
  const input = $derived({ ...p.input, ...patch });
  const over = $derived(p.state !== "open" && p.state !== "failed");
  // What is not complete yet can be agreed to neither now nor for later.
  const ready = $derived(look.ready?.(input) !== false);
  // What a standing order found: there to read and to ask on about, nothing is carried out.
  const report = $derived(p.kind === "report");
  const before = $derived(over ? undefined : look.first?.(input, p));
  const doing = new Doing();
  let tall = $state(44);
  // A line of news on a phone stands above the bar (Toasts.svelte).
  $effect(() => document.documentElement.style.setProperty("--bar", `${tall}px`));
  $effect(() => {
    if (over) draft.set(kept, undefined);
  });
  /** It is decided: says so, by the card's name, and the page looks again. */
  const settle = (text: string, o: { undo?: boolean; act?: number }) => {
    more = "";
    draft.set(kept, undefined);
    tell(text, { ...o, about: p.title });
    again?.();
  };
  // What stands in place of the buttons while one says more: why not, who else, when.
  let more = $state<"" | "no" | "hand" | "time">(""), reason = $state(""), colleagues = $state.raw<Colleague[]>([]);
  const me = $derived(here.me?.person.sub ?? "");
  const theirs = $derived(p.for && p.for !== me ? (here.team?.find((c) => c.sub === p.for)?.name ?? "") : "");
  $effect(() => {
    if (p.for && p.for !== me) void team().catch(() => {});
  });

  let fresh = $state(Date.now() - said < 1500);
  $effect(() => {
    const seen = setTimeout(() => (fresh = false), 1000);
    return () => clearTimeout(seen);
  });
  const yes = async (at?: string) => {
    if (fresh) return;
    await doing.do(async () => {
      // The card may be gone from the page before the answer is here: what follows goes by how it looked.
      const { by, did, lasting, then } = look;
      if (by && !at) {
        const r = await forCard(p.id, () => by(input, p));
        if (r === undefined) return void ((more = ""), draft.set(kept, undefined)); // it waits for a network, and that was said
        settle(did ? say(did) : t("Erledigt.", "Done."), { undo: !lasting });
        return then?.(r);
      }
      const r = await call<{ result?: unknown }>("acceptProposal", { id: p.id, at, changes: Object.keys(patch).length ? patch : undefined });
      settle(at ? t(`Abgemacht: ${when(at)}.`, `Agreed: ${when(at)}.`) : did ? say(did) : t("Erledigt.", "Done."), { undo: !lasting });
      if (!at) then?.(r?.result);
    }, true);
    said = Date.now();
  };
  const times = () => {
    const monday = [1, 2, 3, 4, 5, 6, 7].find((n) => new Date(ahead(n, 12)).getUTCDay() === 1)!;
    return [...new Set([1, monday])].map((n) => ({ label: when(ahead(n, 8)).replace(/^./, (c) => c.toUpperCase()), press: () => void yes(ahead(n, 8)) }));
  };
  const later = (days: number) =>
    doing.do(async () => {
      const until = ahead(days, 7);
      await call("postponeProposal", { id: p.id, until });
      tell(t(`Kommt ${onDay(until)} wieder.`, `Comes back ${onDay(until)}.`), { undo: true, about: p.title });
      again?.();
    });
  // Not yet after all: it is on the desk again.
  const back = () => doing.do(async () => (await call("postponeProposal", { id: p.id, until: new Date().toISOString() }), again?.()));
  const hand = (to: string, name = "") =>
    doing.do(async () => {
      await call("handProposal", { id: p.id, to });
      more = "";
      tell(to === "me" ? t("Liegt jetzt bei dir.", "It is yours now.") : name ? t(`Liegt jetzt bei ${name}.`, `${name} has it now.`) : t("Nimmt sich jetzt, wer zuerst kommt.", "Whoever comes first takes it now."), { undo: true, about: p.title });
      again?.();
    });
  const choose = () => doing.do(async () => ((colleagues = (await team()).filter((c) => c.sub !== (p.for || me))), (more = "hand")));
  const decline = () =>
    doing.do(async () => {
      await call("declineProposal", { id: p.id, reason: reason.trim() || undefined });
      settle(reason.trim() ? t("Gut, das merke ich mir.", "All right, I will keep that in mind.") : t("Gut, dann nicht.", "All right, then not."), { undo: true });
    });
  const ask = () => (p.talk ? (talk.focus++, void talk.show(p.talk)) : talk.begin({ ref: `proposal/${p.id}`, label: p.title, ask: t("Was möchtest du wissen?", "What would you like to know?") }));
  const retry = () =>
    doing.do(async () => {
      await call("runRoutine", { id: Number(p.ref?.split("/")[1]) });
      tell(t("Ich mache mich gleich daran.", "I am on it."));
      again?.();
    }, true);
  const settled = $derived(
    p.state === "done"
      ? report ? t("Gelesen", "Read") : t("Erledigt", "Done")
      : p.state === "no"
        ? t("Abgelehnt", "Declined")
        : p.state === "later"
          ? t(`Kommt ${onDay(p.until ?? "")} wieder`, `Comes back ${onDay(p.until ?? "")}`)
          : p.state === "timed"
            ? t(`Geht ${onDay(p.until ?? "")} um ${time(p.until ?? "")} los`, `Starts ${onDay(p.until ?? "")} at ${time(p.until ?? "")}`)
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
      <div>
        <h2>{p.title}</h2>
        {#if report && input.when}<p class="from"><a href="/settings#routines">{input.when.replace(/^./, (c: string) => c.toUpperCase())}</a>{t(`, Stand ${day(p.at)}`, `, as of ${day(p.at)}`)}</p>{:else if p.state === "open" && daysTo(p.at) < 0}<p class="from">{t(`Vorbereitet ${onDay(p.at)}`, `Prepared ${onDay(p.at)}`)}</p>{/if}
      </div>
    </div>
    {#if over}<span class="tag"><Icon name={p.state === "done" ? "check" : p.state === "later" || p.state === "timed" ? "clock" : "x"} size={12} />{settled}</span>
    {:else if theirs}<span class="tag">{t(`Liegt bei ${first(theirs)}`, `With ${first(theirs)}`)}</span>{/if}
  </header>
  {#if p.why}<div class="why" class:report><Prose text={p.why} /></div>{/if}
  {#if look.card}
    <!-- One card that breaks takes nothing else on the page with it. -->
    <svelte:boundary onerror={(e) => console.error("card", p.kind, e)}>
      <look.card {p} {input} {change} done={over} />
      {#snippet failed()}{#each plain as [k, v] (k)}{#if /\s/.test(String(v))}<p class="said">{v}</p>{/if}{/each}{/snippet}
    </svelte:boundary>
  {:else if plain.length && !report}
    <dl>{#each plain as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
  {/if}
  <!-- Beside the buttons it is about: what matters first is the thing itself. -->
  {#if p.without && !over}<p class="without">{t("Wenn nicht: ", "If not: ")}{p.without}</p>{/if}
  {#if doing.fault}<div class="broke" tabindex="-1" use:shown><Fault fault={doing.fault} small /></div>{:else if went}<Fault fault={went} small />{/if}
  {#if p.state === "timed"}
    <div class="acts">
      <button class="b" disabled={doing.now} onclick={() => yes()}>{t("Doch gleich", "Do it now")}</button>
      <button class="b q" disabled={doing.now} onclick={back}>{t("Doch noch nicht", "Not yet after all")}</button>
    </div>
  {:else if report && !over}
    <div class="acts">
      {#if input.failed}
        <button class="b p l" disabled={doing.now} onclick={retry}>{t("Noch einmal versuchen", "Try once more")}</button>
        <button class="b l" disabled={doing.now} aria-disabled={fresh} onclick={() => yes()}>{say(look.yes!)}</button>
      {:else}
        <button class="b p l" disabled={doing.now} aria-disabled={fresh} onclick={() => yes()}>{say(look.yes!)}</button>
        <button class="b l" onclick={ask}><Icon name="chat" size={14} />{t("Nachfragen", "Ask about it")}</button>
      {/if}
    </div>
  {:else if !over && look.acts !== "none"}
    <!-- Whatever is asked stands where the buttons were, also while the card is longer than the window. -->
    <div class="veil" aria-hidden="true" style:--bar="{tall}px"><i></i></div>
    {#if more === "no"}
      <form class="no bar" bind:offsetHeight={tall} onsubmit={(e) => (e.preventDefault(), decline())}>
        <input class="in" bind:value={reason} use:begin placeholder={t("Warum nicht?", "Why not?")} aria-label={t("Warum nicht?", "Why not?")} onkeydown={(e) => e.key === "Escape" && ((more = ""), e.stopPropagation())} />
        <button class="b" disabled={doing.now}>{t("Weg damit", "Drop it")}</button>
        <button type="button" class="b q round" aria-label={t("Zurück", "Back")} onclick={() => (more = "")}><Icon name="x" size={14} /></button>
      </form>
    {:else if more === "time"}
      <form class="no at bar" bind:offsetHeight={tall} onsubmit={(e) => (e.preventDefault(), void yes(utc(new FormData(e.currentTarget).get("at") as string)))}>
        <input class="in" type="datetime-local" name="at" required use:begin aria-label={t("Wann?", "When?")} onkeydown={(e) => e.key === "Escape" && ((more = ""), e.stopPropagation())} />
        <button class="b p" disabled={doing.now}>{t("Zu dieser Zeit", "At this time")}</button>
        <button type="button" class="b q" onclick={() => (more = "")}>{t("Zurück", "Back")}</button>
      </form>
    {:else if more === "hand"}
      <div class="hand bar" bind:offsetHeight={tall} use:begin role="group" aria-label={t("Weitergeben an", "Hand on to")}>
        {#each colleagues as c (c.sub)}
          <button class="b" disabled={doing.now} onclick={() => hand(c.sub, first(c.name))}><Avatar name={c.name} size={20} />{c.name}</button>
        {/each}
        {#if p.for}<button class="b" disabled={doing.now} onclick={() => hand("")}>{t("Wer zuerst kommt", "Whoever comes first")}</button>{/if}
        <button class="b q" onclick={() => (more = "")}>{t("Zurück", "Back")}</button>
      </div>
    {:else}
      <div class="acts bar" class:tight={(before?.label ?? (look.yes ? say(look.yes) : "")).length > 12} bind:offsetHeight={tall}>
        <span class="yes" class:two={look.later && ready && !before}>
          {#if before?.href}<a class="b p l" href={before.href} onclick={() => before.press?.(yes)}>{#if before.icon}<Icon name={before.icon} size={16} />{/if}{before.label}</a>
          {:else if before}<button class="b p l" disabled={doing.now || !ready} aria-disabled={fresh} onclick={() => fresh || before.press?.(yes)}>{before.label}</button>
          {:else}<button class="b p l" disabled={doing.now || !ready} aria-disabled={fresh} onclick={() => yes()}>{look.yes ? say(look.yes) : t("Ja, machen", "Yes, do it")}</button>{/if}
          {#if look.later && ready && !before}<Menu label={t("Später machen", "Do it later")} class="b p l at" items={[...times(), { label: t("Andere Zeit", "Another time"), press: () => (more = "time") }]}><Icon name="caret" size={12} /></Menu>{/if}
        </span>
        {#if before?.or}<button class="b l" onclick={before.or.press}>{#if before.or.icon}<Icon name={before.or.icon} size={14} />{/if}{before.or.label}</button>{/if}
        {#if !look.fixed}<button class="b l" aria-label={t("Ändern lassen", "Have it changed")} onclick={() => talk.begin({ ref: `proposal/${p.id}`, label: p.title })}><Icon name="ai" size={14} /><span class="long">{t("Ändern lassen", "Have it changed")}</span><span class="short">{t("Ändern", "Change")}</span></button>{/if}
        {#if look.acts !== "yes"}<Menu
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
        >{/if}
      </div>
    {/if}
  {/if}
</article>

<style>
  article.p {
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
  h2 {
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
  .said {
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .report {
    color: var(--ink);
    line-height: 1.6;
  }
  .from {
    margin-top: 2px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .from a:hover {
    color: var(--ink);
  }
  .without {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .over {
    opacity: 0.72;
  }
  .no {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .no .in {
    flex: 1 1 180px;
    min-width: 0;
  }
  .no .b {
    flex: none;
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
  .broke {
    scroll-margin: 90px 0 calc(var(--dock, 92px) + 76px);
    outline: 0;
  }
  .bar {
    position: sticky;
    z-index: 2;
    bottom: calc(var(--dock, 92px) + var(--away, 0px)); /* Talk.svelte, Away.svelte */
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
    height: calc(var(--bar, 44px) + 20px + var(--dock, 92px) + var(--away, 0px));
    margin-bottom: calc(-1 * var(--dock, 92px) - var(--away, 0px));
    background: linear-gradient(var(--shade, var(--surface)), var(--shade, var(--surface))), var(--under, var(--bg-page));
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
  @media (max-width: 30em) {
    .no.at .in {
      flex-basis: 100%;
    }
    .long {
      display: none;
    }
    .short {
      display: contents;
    }
    .tight .short {
      display: none;
    }
  }
  @media (max-width: 45em) {
    /* A long yes has a line of its own, the rest goes below. */
    .bar {
      gap: 6px;
    }
    .yes,
    .yes > .b {
      max-width: 100%;
    }
    .yes > .b {
      height: auto;
      min-height: 44px;
      white-space: normal;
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
