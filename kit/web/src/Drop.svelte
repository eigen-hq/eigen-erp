<script lang="ts">
  // Where someone gives a list: a file dropped anywhere on the page, chosen or pasted, or rows copied
  // from a table. What was found in it is the app's to show.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Snippet } from "svelte";
  import Fault from "./Fault.svelte";
  import { Doing } from "./say.svelte.ts";
  import { t } from "./words.ts";

  type From = { file?: File; files?: File[]; words?: string };
  let {
    title,
    says = "",
    read,
    accept = ".xlsx,.xls,.ods,.csv,.tsv,.txt,.vcf",
    busy = t("Ich lese die Liste", "I am reading the list"),
    rows = t("Oder Zeilen aus einer Tabelle kopieren und hier einfügen", "Or copy rows from a table and paste them here"),
    sample = "",
    many = false,
    children,
  }: {
    /** What to give, such as "Gib mir eure Kundenliste". */
    title: string;
    /** Which files that may be, in one sentence. */
    says?: string;
    /** Reads it. What it throws is shown here. */
    read: (from: From) => Promise<unknown>;
    accept?: string;
    busy?: string;
    /** Above the field for rows; empty: only files. */
    rows?: string;
    /** The names of a few columns with tabs between them, to show in the field. */
    sample?: string;
    /** Takes several files at once: read gets them all in files, the first in file too. */
    many?: boolean;
    /** What someone may want to know before, below it all. */
    children?: Snippet;
  } = $props();

  const doing = new Doing();
  let over = $state(false), pasted = $state(""), last = $state.raw<From>();

  const start = (from: From) => void ((last = from), doing.do(async () => (await read(from), (pasted = "")), true));
  const take = (files?: FileList | null) => files?.[0] && start(many ? { file: files[0], files: [...files] } : { file: files[0] });
  const has = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");
  const typing = (e: Event) => e.target instanceof HTMLElement && (e.target.isContentEditable || ["INPUT", "TEXTAREA"].includes(e.target.tagName));
  /** A file pasted anywhere is the list, and so are rows pasted where nobody is writing. */
  function paste(e: ClipboardEvent) {
    const words = e.clipboardData?.getData("text") ?? "", file = !!e.clipboardData?.files.length, table = !!rows && /[\t\n]/.test(words.trim());
    if (doing.now || (!file && (!table || typing(e)))) return;
    e.stopPropagation();
    e.preventDefault();
    if (table) start({ words }); // a spreadsheet lays a picture of the rows beside them
    else take(e.clipboardData?.files);
  }
</script>

<!-- While this is open, a file dropped anywhere on the page is for it and not for the talk. -->
<svelte:window
  ondragentercapture={(e) => has(e) && (e.stopPropagation(), (over = true))}
  ondragovercapture={(e) => has(e) && (e.stopPropagation(), e.preventDefault())}
  ondragleavecapture={(e) => has(e) && !e.relatedTarget && (over = false)}
  ondropcapture={(e) => has(e) && (e.stopPropagation(), e.preventDefault(), (over = false), take(e.dataTransfer?.files))}
  onpastecapture={paste}
/>

<div class="stack">
  <div class="zone" class:over class:busy={doing.now} aria-busy={doing.now}>
    <Mascot mood={doing.now ? "think" : over ? "wow" : "listen"} size={64} ring />
    <div aria-live="polite">
      <p class="t-title">{doing.now ? busy : over ? t("Einfach loslassen", "Just let go") : title}</p>
      {#if doing.now || says}<p class="says">{doing.now ? t("Das dauert nur einen Moment.", "This only takes a moment.") : says}</p>{/if}
    </div>
    {#if !doing.now}
      <label class="b p l file">
        <Icon name="clip" size={16} />{many ? t("Dateien auswählen", "Choose files") : t("Datei auswählen", "Choose a file")}
        <input type="file" class="vh" {accept} multiple={many} onchange={(e) => (take(e.currentTarget.files), (e.currentTarget.value = ""))} />
      </label>
    {/if}
  </div>
  {#if doing.fault}<Fault fault={doing.fault} small again={doing.fault.code === "away" && last ? () => start(last!) : undefined} />{/if}
  {#if rows}
    <label class="field"><span>{rows}</span><textarea class="rowsin" bind:value={pasted} disabled={doing.now} placeholder={sample} onpaste={() => setTimeout(() => pasted.trim() && start({ words: pasted }))}></textarea></label>
    {#if pasted.trim() && !doing.now}<div class="acts"><button class="b l" onclick={() => start({ words: pasted })}>{t("Diese Zeilen lesen", "Read these rows")}</button></div>{/if}
  {/if}
  {#if children}<div class="small t2">{@render children()}</div>{/if}
</div>

<style>
  .zone {
    display: grid;
    justify-items: center;
    gap: 10px;
    padding: 28px var(--s4);
    border: 2px dashed color-mix(in oklch, var(--ink) 20%, transparent);
    border-radius: var(--r-card);
    text-align: center;
    transition:
      border-color var(--d1) var(--ease),
      background var(--d1) var(--ease);
  }
  .zone.over {
    border-color: var(--ink);
    background: var(--tint-ink);
  }
  .zone.busy {
    border-style: solid;
  }
  .says {
    max-width: 46ch;
    margin: 4px auto 0;
    color: var(--t2);
    line-height: 1.5;
    text-wrap: pretty;
  }
  .file {
    position: relative;
    margin-top: 6px;
    cursor: pointer;
  }
  .file:has(:focus-visible) {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .rowsin {
    min-height: 72px;
    max-height: 200px;
    white-space: pre;
  }
</style>
