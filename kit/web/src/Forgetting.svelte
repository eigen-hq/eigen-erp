<script lang="ts">
  // What deleting somebody does: what goes for good, what stays, why and until when, and the answer they
  // get. It is the inside of the sheet a person opens (Forget) and of the card an AI laid (ForgetCard).
  import Icon from "@cell/ui/Icon.svelte";
  import { call } from "./api.ts";
  import { data } from "./data.svelte.ts";
  import Fault from "./Fault.svelte";
  import type { Choice, Look } from "./person.ts";
  import { day, num, t } from "./words.ts";

  let { ref, input, change, onlook }: { ref: string; input: Choice; change: (x: Choice) => void; onlook?: (l: Look) => void } = $props();
  const keep = $derived(input.keep ?? []);
  const look = data(async () => {
    const l = await call<Look>("lookAtForgetting", { ref, keep });
    onlook?.(l);
    return l;
  });
  const v = $derived(look.value);
  const turn = (id: string) => change({ keep: keep.includes(id) ? keep.filter((k) => k !== id) : [...keep, id] });

  let copied = $state(false), text = $state<HTMLElement>();
  async function copy() {
    try {
      await navigator.clipboard.writeText(v!.letter!.text);
      copied = true;
      setTimeout(() => (copied = false), 2400);
    } catch {
      getSelection()?.selectAllChildren(text!); // the browser does not let us: it is there to be taken by hand
    }
  }
</script>

{#if look.fault && !v}<Fault fault={look.fault} again={look.fault.code === "away" ? look.again : undefined} small />
{:else if !v}<div class="wait" style:height="240px"></div>
{:else}
  <div class="f">
    {#if v.first.length}
      <div class="first"><b>{t("Besser vorher", "Better do this first")}</b>{#each v.first as x (x)}<p>{x}</p>{/each}</div>
    {/if}
    <section>
      <h3>{t("Für immer gelöscht wird", "This is deleted for good")}</h3>
      <ul>{#each v.goes as p, i (i)}<li><span>{p.what}</span>{#if p.count}<span class="n">{num(p.count)}</span>{/if}</li>{/each}</ul>
    </section>
    {#if v.loose.length}
      <section>
        <h3>{t("Braucht ihr davon noch etwas?", "Do you still need any of these?")}</h3>
        <p class="t2">{t("Behalten dürft ihr nur, was ihr für einen Anspruch braucht. Alles andere geht mit.", "You may only keep what you need for a claim. Everything else goes too.")}</p>
        <ul>
          {#each v.loose as l (l.id)}
            <li><span>{l.title}{#if l.made}<small>{day(l.made)}</small>{/if}</span><button class="sw" role="switch" aria-checked={keep.includes(l.id)} aria-label={t(`${l.title} behalten`, `Keep ${l.title}`)} title={t("Behalten", "Keep")} onclick={() => turn(l.id)}></button></li>
          {/each}
        </ul>
      </section>
    {/if}
    {#if v.stays.length}
      <section>
        <h3>{t("Das bleibt", "This stays")}</h3>
        <ul>{#each v.stays as p, i (i)}<li><span>{p.what}{#if p.count}<i>{num(p.count)}</i>{/if}</span>{#if p.until}<span class="n">{t(`bis ${day(p.until)}`, `until ${day(p.until)}`)}</span>{/if}{#if p.why}<small>{p.why}</small>{/if}</li>{/each}</ul>
        {#if v.stays.some((p) => p.until)}<p class="t2">{t("Wo ein Tag steht, geht es danach von selbst.", "Where there is a day, it goes by itself after that.")}</p>{/if}
      </section>
    {/if}
    {#if v.letter}
      <section>
        <h3>{t("Eine Antwort", "An answer")}</h3>
        {#if v.mail}
          <div class="tell">
            <span>{t(`Schick sie an ${v.mail}`, `Send it to ${v.mail}`)}<small>{t("Wer darum bittet, muss binnen eines Monats hören, was gelöscht ist und was nicht.", "Whoever asks has to hear within a month what is deleted and what is not.")}</small></span>
            <button class="sw" role="switch" aria-checked={!!input.tell} aria-label={t("Antwort schicken", "Send an answer")} onclick={() => change({ tell: !input.tell })}></button>
          </div>
        {:else}
          <p class="t2">{t("Von hier aus kann ich sie nicht schicken. Kopier den Text und schick ihn selbst, binnen eines Monats muss er ankommen.", "I cannot send it from here. Copy the text and send it yourself, it has to arrive within a month.")}</p>
        {/if}
        <details>
          <summary>{t("Ansehen", "Read it")}</summary>
          <div class="letter"><b>{v.letter.subject}</b><p bind:this={text}>{v.letter.text}</p></div>
          <button class="b sm" onclick={copy}><Icon name={copied ? "check" : "copy"} size={14} />{copied ? t("Kopiert", "Copied") : t("Text kopieren", "Copy the text")}</button>
        </details>
      </section>
    {/if}
  </div>
{/if}

<style>
  .f {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s5);
  }
  section {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
  }
  h3 {
    font-size: var(--t-body);
    font-weight: 600;
  }
  p {
    line-height: 1.5;
    text-wrap: pretty;
  }
  .t2 {
    font-size: var(--t-sm);
  }
  .first {
    display: grid;
    gap: 2px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  li,
  .tell {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 2px 16px;
    padding: 9px 0;
    line-height: 1.4;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  li > span:first-child,
  .tell > span {
    flex: 1 1 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    margin-top: 2px;
    color: var(--mute);
    font-size: var(--t-sm);
    text-wrap: pretty;
  }
  li > small {
    flex: 0 0 100%;
    margin: 0;
  }
  .n,
  i {
    color: var(--mute);
    font-style: normal;
    font-variant-numeric: tabular-nums;
  }
  .n {
    flex: none;
  }
  i {
    margin-left: 8px;
  }
  summary {
    width: fit-content;
    color: var(--t2);
    cursor: pointer;
  }
  .letter {
    display: grid;
    gap: 10px;
    margin: 10px 0;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  .letter p {
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
</style>
