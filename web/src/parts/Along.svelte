<script lang="ts">
  // What goes along with a paper: files a person adds, and the list of the hours it bills.
  import { Doing, fileURL, t, upload } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, type Doc } from "../lib.ts";
  let { d, change }: { d: Doc; change: (c: { with?: number[]; sheet?: string }) => void } = $props();
  const files = $derived((d.doc.with ?? []).filter((e) => !e.made));
  let pick = $state<HTMLInputElement>(), over = $state(false);
  const doing = new Doing(), more = new Doing();
  const add = (list: FileList | null | undefined) =>
    doing.do(async () => {
      if (!list?.length) return;
      try {
        const up = await Promise.all([...list].map(upload));
        // Saved here and not with the next key: what does not fit is said right away.
        await api.updateDocument({ id: d.id, change: { with: [...files.map((e) => e.file), ...up.map((f) => f.id)] } });
      } finally {
        if (pick) pick.value = "";
      }
    }, true);
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="along"
  class:over
  ondragenter={(e) => e.dataTransfer?.types.includes("Files") && (over = true)}
  ondragleave={(e) => !(e.currentTarget as Node).contains(e.relatedTarget as Node) && (over = false)}
  ondragover={(e) => e.preventDefault()}
  ondrop={(e) => {
    e.preventDefault();
    e.stopPropagation();
    over = false;
    dispatchEvent(new DragEvent("dragleave")); // the line's own welcome for files closes with the drag
    void add(e.dataTransfer?.files);
  }}
>
  {#if d.more?.length}
    <p class="ct">{t("Noch nicht weiterberechnet", "Not billed on yet")}</p>
    <ul>{#each d.more.slice(0, 4) as c (c.id)}<li><a class="cut" href="/expenses/{c.id}">{c.text}</a><b>{exact(c.sum)}</b></li>{/each}{#if d.more.length > 4}<li class="mute">{t(`und ${d.more.length - 4} weitere`, `and ${d.more.length - 4} more`)}</li>{/if}</ul>
    <button class="b sm" disabled={more.now} onclick={() => more.do(() => api.addCosts({ id: d.id }))}><Icon name="plus" size={12} />{t("Mit auf die Rechnung", "Put on the invoice")}</button>
    {#if more.fault}<Fault fault={more.fault} small />{/if}
    <hr />
  {/if}
  <p class="ct">{t("Geht mit", "Goes along")}</p>
  {#if d.hours}
    <div class="hours">
      <span>{t("Stundennachweis", "Timesheet")}<a class="lk" href="/api/hours/{d.id}" target="_blank" rel="noopener">{t("Ansehen", "See it")}</a></span>
      <div class="seg" role="radiogroup" aria-label={t("Stundennachweis", "Timesheet")}>
        {#each [["", t("Nein", "No")], ["days", t("Ja", "Yes")], ["names", t("Mit Namen", "With names")]] as x (x[0])}<button type="button" role="radio" aria-checked={(d.doc.sheet ?? "") === x[0]} onclick={() => change({ sheet: x[0] })}>{x[1]}</button>{/each}
      </div>
    </div>
  {/if}
  {#each files as f (f.file)}
    <div class="file">
      <a class="cut" href={fileURL(f.file)} target="_blank" rel="noopener">{f.name}</a>
      <button class="b q round sm" aria-label={t(`${f.name} doch nicht mitschicken`, `Leave out ${f.name}`)} onclick={() => change({ with: files.filter((x) => x !== f).map((x) => x.file) })}><Icon name="x" size={12} /></button>
    </div>
  {/each}
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  <button class="b sm" disabled={doing.now} onclick={() => pick?.click()}><Icon name="plus" size={12} />{t("Datei anhängen", "Attach a file")}</button>
  <input bind:this={pick} type="file" multiple accept=".pdf,.png,.jpg,.jpeg,.csv,.xlsx,.ods" hidden onchange={(e) => add(e.currentTarget.files)} />
</div>

<style>
  .along {
    display: grid;
    gap: 10px;
    border-radius: var(--r-md);
    outline: 2px dashed transparent;
    outline-offset: 8px;
    transition: outline-color var(--d2) var(--ease);
  }
  .along.over {
    outline-color: var(--hl3);
  }
  .ct {
    margin: 0;
  }
  ul {
    display: grid;
    gap: 6px;
  }
  li {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--t-sm);
  }
  li b {
    font-weight: 500;
    white-space: nowrap;
  }
  hr {
    height: 1px;
    margin: 6px 0;
    border: 0;
    background: var(--hl);
  }
  .hours,
  .hours > span {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 12px;
  }
  .hours > span {
    flex: 1 1 100%;
  }
  .file {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    min-height: 32px;
  }
  .file .b {
    color: var(--mute);
  }
  .b.sm:not(.round) {
    justify-self: start;
  }
</style>
