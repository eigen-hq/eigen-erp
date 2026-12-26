<script module lang="ts">
  /** Something on a card is on its way to the paper: the yes waits for it, or the old one would go out. */
  const way = $state({ n: 0 });
  export const settled = () => way.n === 0;
</script>

<script lang="ts">
  // What nobody said about a paper and was assumed, there to be put right before the one yes.
  import { asFault, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { untrack } from "svelte";
  import { api, exact, type Doc, type In } from "../lib.ts";
  let { d }: { d: Doc } = $props();
  // What was assumed at first stays here to be changed, and changed back, until the paper is out.
  const { asked, sum, vague } = untrack(() => ({ asked: d.guessed ?? [], sum: d.said ?? d.net, vague: d.assumed?.includes("vague") ? d.doc.lines[0]?.title : "" }));
  const has = (...x: string[]) => x.some((k) => asked.includes(k));
  const title = $derived(d.doc.lines[0]?.title ?? "");
  const inIt = $derived(d.net !== sum);
  // One after the other: who types what for and presses at once means both.
  let fault = $state.raw<ReturnType<typeof asFault>>(), under: Promise<unknown> = Promise.resolve();
  type Change = In<"updateDocument">["change"];
  const put = (change: Change | (() => Promise<Change>)) => {
    way.n++;
    under = under.then(async () => {
      try {
        await api.updateDocument({ id: d.id, change: typeof change === "function" ? await change() : change });
        fault = undefined;
      } catch (e) {
        fault = asFault(e);
      } finally {
        way.n--;
      }
    });
  };
  // The lines go as a whole, so they are read when it is their turn: the price may have just changed.
  const name = (at: HTMLInputElement) => {
    const said = at.value.trim() || vague;
    if (!said) at.value = title; // something has to stand there
    else if (said !== title) put(async () => ({ lines: (await api.getDocument({ id: d.id })).doc.lines.map((l, i) => (i ? l : { ...l, title: said })) }));
  };
  const id = $props.id();
</script>

{#if asked.length}
  <div class="assumed" role="group" aria-labelledby="{id}-h">
    <p id="{id}-h">{d.assumed?.length ? t("Das habe ich angenommen. Stimmt es nicht, ändere es hier.", "This is what I assumed. If it is not right, change it here.") : t("So hast du es gesagt. Hier kannst du es noch ändern.", "This is how you said it. You can still change it here.")}</p>
    {#if has("what", "vague")}
      <label class="field"><span>{t("Wofür", "What for")}</span><input value={title === vague ? "" : title} placeholder={vague || t("Was du gemacht hast", "What you did")} autocomplete="off" aria-describedby={title === vague ? `${id}-w` : undefined}
          onchange={(e) => name(e.currentTarget)} /></label>
      {#if title === vague}<small id="{id}-w">{t("Auf eine Rechnung gehört, was du gemacht hast. Ein paar Worte reichen.", "An invoice has to say what you did. A few words are enough.")}</small>{/if}
    {/if}
    {#if has("when")}<label class="field"><span>{t("Gemacht am", "Done on")}</span><input type="date" value={d.doc.from} onchange={(e) => e.currentTarget.value && put({ from: e.currentTarget.value, to: "" })} /></label>{/if}
    {#if has("net", "gross")}
      <div class="field"><span id="{id}-t">{t(`Umsatzsteuer zu den ${exact(sum)}`, `VAT on the ${exact(sum)}`)}</span>
        <div class="seg" role="radiogroup" aria-labelledby="{id}-t">
          <button type="button" role="radio" aria-checked={!inIt} onclick={() => inIt && put({ sum, sumIs: "net" })}>{t("kommt dazu", "goes on top")}</button>
          <button type="button" role="radio" aria-checked={inIt} onclick={() => inIt || put({ sum, sumIs: "gross" })}>{t("ist drin", "is included")}</button>
        </div>
      </div>
      <small aria-live="polite">{d.kind === "quote" ? t(`Zu zahlen wären ${exact(d.gross)}.`, `They would pay ${exact(d.gross)}.`) : t(`Zu zahlen sind ${exact(d.gross)}.`, `They pay ${exact(d.gross)}.`)}{#if inIt && d.gross !== sum}{" "}{t("Mit der Steuer geht es nicht genau auf.", "With the tax it does not come out even.")}{/if}</small>
    {/if}
    {#if fault}<Fault {fault} small />{/if}
  </div>
{/if}

<style>
  .assumed {
    display: grid;
    gap: 12px;
    padding: 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--hl3);
  }
  .seg {
    justify-self: start;
  }
  small {
    margin-top: -6px;
    color: var(--t2);
  }
</style>
