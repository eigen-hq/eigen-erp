<script lang="ts">
  // The talk above the line: what the person said, what the agent did and
  // found, and the cards that came of it, to decide right there.
  import Icon from "@cell/ui/Icon.svelte";
  import { Fault as Wrong, call, fileURL } from "./api.ts";
  import type { Proposal } from "./cards.svelte.ts";
  import Card from "./Proposal.svelte";
  import Fault from "./Fault.svelte";
  import Prose from "./Prose.svelte";
  import { announce } from "./dialog.ts";
  import { onChange } from "./data.svelte.ts";
  import { talk, type Head, type Step, type Turn } from "./talk.svelte.ts";
  import { view } from "./view.svelte.ts";
  import { ago, t } from "./words.ts";

  let box = $state<HTMLElement>(), past = $state.raw<Head[]>();
  let cards = $state.raw<Record<number, Proposal>>({});
  const want = $derived([...new Set([...talk.turns.flatMap((x) => x.cards ?? []), ...(talk.live?.cards ?? [])])]);

  const fetchCards = async () => {
    if (!want.length) return;
    const all = await Promise.all(want.map((id) => call<Proposal>("getProposal", { id }).catch(() => undefined)));
    cards = Object.fromEntries(all.filter((x) => !!x).map((x) => [x.id, x]));
  };
  $effect(() => {
    void want.length;
    void fetchCards();
  });
  onChange(["proposal"], () => void fetchCards());

  // The end stays in view while the answer grows, unless one reads further up.
  let stick = true;
  $effect(() => {
    void talk.turns.length, talk.live?.text, talk.live?.steps.length, cards;
    if (stick && box) requestAnimationFrame(() => box && (box.scrollTop = box.scrollHeight));
  });
  // Word by word would be read over and over: the answer is said once, when it is there.
  let was = talk.busy;
  $effect(() => {
    const busy = talk.busy, last = talk.turns.at(-1);
    if (busy && !was) announce(t("Ich denke nach.", "Thinking."));
    else if (!busy && was && last?.role === "agent") announce([last.text, last.cards?.length ? t("Dazu gibt es etwas zu entscheiden.", "There is something to decide.") : "", last.fault?.error].filter(Boolean).join(" "));
    was = busy;
  });
  const history = async () => (past = past ? undefined : (await call<{ talks: Head[] }>("listTalks")).talks);
  const kept = (x: Turn) => (x.files ?? []).flatMap((f) => (f.id ? [{ ...f, id: f.id }] : []));
  /** Steps as one line: each thing once, in the order it was done. */
  const did = (s: Step[]) => [...new Set(s.map((x) => x.title))].join(" · ");
</script>

<section class="talk" aria-label={t("Gespräch", "Talk")}>
  <div class="top">
    <button class="b sm" aria-expanded={!!past} onclick={history}><Icon name="clock" size={14} />{t("Frühere", "Earlier")}</button>
    <span class="grow"></span>
    {#if talk.id}<button class="b sm" onclick={() => ((past = undefined), talk.fresh(), talk.focus++)}>{t("Neu anfangen", "Start anew")}</button>{/if}
    <button class="b sm round" aria-label={t("Schließen", "Close")} onclick={() => talk.close()}><Icon name="caret" size={14} /></button>
  </div>
  <div class="body" bind:this={box} onscroll={() => (stick = !!box && box.scrollHeight - box.scrollTop - box.clientHeight < 60)}>
    {#if past}
      <div class="rows past">
        {#each past as h (h.id)}
          <button class="row" onclick={() => ((past = undefined), void talk.show(h.id))}><span class="mid cut">{h.title}</span><small class="mute">{ago(h.lastAt)}</small></button>
        {:else}<p class="mute hint">{t("Noch kein Gespräch.", "No talks yet.")}</p>{/each}
      </div>
    {:else}
      {#if !talk.turns.length && !talk.live && !talk.fault}
        <p class="mute hint">{t("Frag mich etwas, erzähl mir, was war, oder gib mir eine Datei. Ich mache den Rest.", "Ask me something, tell me what happened, or hand me a file. I do the rest.")}</p>
      {/if}
      {#each talk.turns as x (x.id)}
        {#if x.role === "user"}
          <div class="me">
            {#each x.files ?? [] as f, i (i)}
              {#if f.id}
                {@const open = () => view({ ...f, id: f.id! }, kept(x))}
                {#if f.mime.startsWith("image/")}<button class="pic" title={f.name} onclick={open}><img src={fileURL(f.id)} alt={f.name} /></button>{:else}<button class="tag" onclick={open}><Icon name="clip" size={12} /><span class="cut">{f.name}</span></button>{/if}
              {:else}<span class="tag"><Icon name="clip" size={12} />{f.name}</span>{/if}
            {/each}
            {#if x.text}<p>{x.text}</p>{/if}
          </div>
        {:else}
          <div class="ai">
            {#if x.steps?.length}<details><summary>{did(x.steps)}</summary><ol>{#each x.steps as s, i (i)}<li class:no={!s.ok}><Icon name={s.ok ? "check" : "x"} size={12} />{s.title}</li>{/each}</ol></details>{/if}
            {#if x.text}<Prose text={x.text} />{/if}
            {#if x.steps?.some((s) => s.assumed?.length)}<p class="assumed">{t("Angenommen, das hat niemand gesagt: ", "Assumed, nobody said this: ")}{[...new Set(x.steps.flatMap((s) => s.assumed ?? []))].join("; ")}</p>{/if}
            {#each x.cards ?? [] as id (id)}{#if cards[id]}<div class="card ready c"><Card p={cards[id]!} again={fetchCards} /></div>{/if}{/each}
            {#if x.fault}<Fault fault={new Wrong(x.fault)} small again={() => void talk.say(t("Versuch es noch einmal.", "Try again."))} />{/if}
          </div>
        {/if}
      {/each}
      {#if talk.live}
        <div class="ai">
          {#if talk.live.text.trim()}<Prose text={talk.live.text} />{/if}
          {#each talk.live.cards as id (id)}{#if cards[id]}<div class="card ready c"><Card p={cards[id]!} again={fetchCards} /></div>{/if}{/each}
          <p class="agentv now">{talk.live.steps.at(-1)?.title ?? t("Ich denke nach", "Thinking")} …</p>
        </div>
      {/if}
      {#if talk.fault}<Fault fault={talk.fault} small />{/if}
    {/if}
  </div>
</section>

<style>
  .assumed {
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.45;
    overflow-wrap: anywhere;
  }
  .talk {
    display: flex;
    flex-direction: column;
    max-height: min(74dvh, 780px);
    border-radius: 28px;
    background: var(--surface);
    box-shadow: var(--shadow-lg), inset 0 0 0 1px var(--hl);
    animation: sheetin 0.3s var(--ease) both;
    overflow: hidden;
  }
  .top {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 14px 14px 6px;
  }
  .grow {
    flex: 1;
  }
  .round {
    width: var(--h-s);
    padding: 0;
    justify-content: center;
  }
  .body {
    /* The line lies below the talk here, not over it: a card's buttons stay at the very end. */
    --dock: 14px;
    --away: 0px;
    --under: var(--surface);
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
    padding: 10px 22px 24px;
    overflow-y: auto;
    overscroll-behavior: contain;
  }
  .hint {
    padding: 8px 0;
    line-height: 1.5;
    text-wrap: pretty;
  }
  .me {
    justify-self: end;
    display: grid;
    justify-items: end;
    gap: 6px;
    max-width: 84%;
  }
  .me p {
    padding: 10px 16px;
    border-radius: 20px 20px 6px 20px;
    background: var(--field);
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .me button {
    max-width: 100%;
    border: 0;
  }
  .me .tag {
    height: 30px;
  }
  button.tag:hover {
    color: var(--ink);
  }
  .pic {
    padding: 0;
    border-radius: 14px;
    background: none;
  }
  .me img {
    display: block;
    max-width: 220px;
    max-height: 160px;
    border-radius: 14px;
  }
  .ai {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    line-height: 1.55;
  }
  details {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  summary {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: pointer;
    list-style: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  ol {
    display: grid;
    gap: 4px;
    padding: 8px 0 4px;
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .no {
    color: var(--bad-ink);
  }
  .now {
    width: fit-content;
    font-size: var(--t-sm);
  }
  .c {
    margin-top: 4px;
    border-radius: 22px;
  }
  .past {
    margin: 0 -8px;
  }
  @media (max-width: 45em) {
    .talk {
      max-height: calc(100dvh - 150px);
    }
    .body {
      padding: 10px 16px 18px;
    }
  }
</style>
