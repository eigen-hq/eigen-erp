<script lang="ts">
  // The one field a form begins with: say it in a sentence, typed or spoken, and the fields below fill in.
  // Enter reads it to the end and leads to the button. The line below keeps its height, so nothing moves.
  import { tick } from "svelte";
  import { typed } from "./voice.ts";
  import type { Said } from "./said.svelte.ts";
  import Tell from "./Tell.svelte";
  import { t } from "./words.ts";

  let { said, hint, label = t("Sag es in einem Satz", "Say it in a sentence"), kind, focus = true }: { said: Said<any>; /** A sentence somebody would say here. */ hint: string; label?: string; kind?: string; focus?: boolean } = $props();
  let box = $state<HTMLElement>();
  async function enter() {
    if (!said.words.trim()) return;
    await said.done();
    await tick();
    const form = box?.closest("form");
    [...(form?.elements ?? [])].find((e): e is HTMLButtonElement => e instanceof HTMLButtonElement && e.type === "submit")?.focus();
  }
  const line = $derived(
    said.reading ? t("Ich lese mit …", "Reading along …")
    : !said.words.trim() ? (said.assumed ? t("Ich fülle das Formular daraus. Was markiert ist, nehme ich sonst an.", "I fill in the form from it. What is marked I assume otherwise.") : t("Ich fülle das Formular daraus.", "I fill in the form from it."))
    : said.alone && !said.read ? t("Daraus lese ich gerade nichts heraus. Füll es bitte unten aus.", "I cannot read this just now. Please fill it in below.")
    : said.alone ? t("Das Einfache habe ich gelesen. Fehlt etwas, ergänz es unten.", "I read the simple parts. If something is missing, add it below.")
    : said.assumed && said.reason ? t(`So habe ich es verstanden. Eins habe ich angenommen: ${said.reason}.`, `This is how I understood it. One thing I assumed: ${said.reason}.`)
    : said.assumed ? t("So habe ich es verstanden. Was markiert ist, habe ich angenommen.", "This is how I understood it. What is marked I assumed.")
    : said.read ? t("So habe ich es verstanden.", "This is how I understood it.")
    : t("Ich höre zu.", "I am listening."),
  );
</script>

<div class="say" bind:this={box}>
  <Tell {label} {hint} {kind} focus={focus && typed()} quiet value={said.words} set={(w) => said.say(w)} onenter={enter} />
  <p aria-live="polite">{line}</p>
</div>

<style>
  .say {
    display: grid;
    gap: 6px;
  }
  /* It scrolls instead of growing: what lies below stays where it is. */
  .say :global(textarea) {
    height: 66px;
    min-height: 0;
    resize: none;
    field-sizing: fixed;
  }
  p {
    min-height: 2.9em;
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
</style>
