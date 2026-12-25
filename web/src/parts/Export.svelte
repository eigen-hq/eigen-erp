<script lang="ts">
  // Everything for the tax office in one file: what to put in, how far it is,
  // and the file until it goes by itself.
  import { data, day, Doing, num, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, plural, size } from "../lib.ts";
  import Switch from "./Switch.svelte";
  let { year }: { year: number } = $props();
  const read = data(() => api.getExport(), ["x_export"]);
  const v = $derived(read.value), e = $derived(v?.export);
  const busy = $derived(e?.state === "waiting" || e?.state === "running");
  // svelte-ignore state_referenced_locally
  let first = $state(year), last = $state(year), names = $state(false), again = $state(false);
  const doing = new Doing();
  const start = (x: { first: number; last?: number; names?: boolean }) => doing.do(async () => (await api.startExport(x), (again = false), read.again()), true);
  const drop = () => doing.do(async () => (await api.deleteExport(), read.again()), true);
  const span = (a: number, b: number) => (a === b ? String(a) : t(`${a} bis ${b}`, `${a} to ${b}`));
  const gone = $derived(e?.until ? day(e.until.slice(0, 10)) : "");
</script>

<section class="card">
  <p class="ct"><Icon name="files" size={16} />{t("Alle Daten in einer Datei", "All data in one file")}</p>
  {#if read.fault && !v}<Fault fault={read.fault} again={read.again} small />
  {:else if !v}<div class="wait" style:height="120px"></div>
  {:else if busy && e}
    <p class="says">{t(`Ich packe ${span(e.first, e.last)} zusammen.`, `I am packing ${span(e.first, e.last)}.`)}</p>
    <div class="track" role="progressbar" aria-label={t("Fortschritt", "Progress")} aria-valuemin="0" aria-valuemax={e.total || 1} aria-valuenow={e.done}><i style:--w={e.total ? e.done / e.total : 0.02}></i></div>
    <p class="mute small">{e.total ? t(`${num(e.done)} von ${plural(e.total, ["Papier", "Papieren"], ["paper", "papers"])}. Du kannst die Seite verlassen, ich mache weiter.`, `${num(e.done)} of ${plural(e.total, ["Papier", "Papieren"], ["paper", "papers"])}. You can leave this page, I carry on.`) : t("Zuerst schreibe ich die Tabellen.", "First I write the tables.")}</p>
    <div class="acts"><button class="b" disabled={doing.now} onclick={drop}>{t("Abbrechen", "Stop")}</button></div>
  {:else if e?.state === "ready" && !again}
    <p class="says">{t(`${span(e.first, e.last)} liegt bereit.`, `${span(e.first, e.last)} is ready.`)}</p>
    <p class="t2 small">{e.names ? t("Die Stunden stehen darin mit Namen.", "Hours are in it with names.") : t("Die Stunden stehen darin ohne Namen.", "Hours are in it without names.")} {gone && t(`Am ${gone} lösche ich die Datei von selbst.`, `On ${gone} I delete the file by myself.`)}</p>
    {#if e.lost}<p class="lost small"><Icon name="info" size={14} />{t(`${plural(e.lost, ["Papier fehlt", "Papiere fehlen"], ["", ""])} oder ist nicht mehr, wie es war. In der Datei steht, welche.`, `${plural(e.lost, ["", ""], ["paper is", "papers are"])} missing or not as it was. The file says which.`)}</p>{/if}
    <div class="acts">
      {#if v.may && e.url}<a class="b p" href={new URL(e.url, location.href).pathname} download><Icon name="files" size={14} />{t(`Herunterladen (${size(e.size ?? 0)})`, `Download (${size(e.size ?? 0)})`)}</a>{/if}
      <button class="b" onclick={() => (again = true)}>{t("Neu zusammenstellen", "Put together again")}</button>
      <button class="b q" disabled={doing.now} onclick={drop}>{t("Löschen", "Delete")}</button>
    </div>
  {:else if e?.state === "failed" && !again}
    <Fault small fault={e.why === "full" ? { code: "full", message: t("Auf der Festplatte ist nicht genug Platz.", "There is not enough room on the disk."), detail: t("Die Datei braucht so viel Platz wie alle Papiere darin. An euren Daten hat sich nichts geändert.", "The file needs as much room as all papers in it. Nothing changed in your data."), next: t("Nimm ein einzelnes Jahr, oder gib der App in der Plattform mehr Speicher.", "Take a single year, or give the app more storage in the platform."), raw: "" } : { code: "broken", message: t("Die Datei ist nicht fertig geworden.", "The file was not finished."), detail: t("Beim Zusammenstellen ging etwas schief. An euren Daten hat sich nichts geändert.", "Something went wrong while putting it together. Nothing changed in your data."), next: "", raw: "" }}>
      <button class="b p" disabled={doing.now} onclick={() => start({ first: e.first, last: e.last, names: e.names })}>{t("Noch einmal", "Try again")}</button>
      <button class="b" onclick={() => (again = true)}>{t("Etwas anderes wählen", "Choose something else")}</button>
    </Fault>
  {:else}
    <p class="t2 small">{t("Bei einer Prüfung will das Finanzamt die Daten sehen. Ich packe alles ein: Tabellen, die sich in Excel öffnen und die auch das Prüfprogramm liest, dazu jedes Papier als Datei.", "In an audit the tax office wants to see the data. I pack everything: tables that open in Excel and that the auditor's program reads too, and every paper as a file.")}</p>
    {#if v.may}
      {#if v.years.length > 1}
        <div class="span">
          <label class="field"><span>{t("Von", "From")}</span><select aria-label={t("Von", "From")} bind:value={first} onchange={() => (last = Math.max(first, last))}>{#each v.years as x (x)}<option value={x}>{x}</option>{/each}</select></label>
          <label class="field"><span>{t("Bis", "To")}</span><select aria-label={t("Bis", "To")} bind:value={last} onchange={() => (first = Math.min(first, last))}>{#each v.years as x (x)}<option value={x}>{x}</option>{/each}</select></label>
        </div>
      {/if}
      <Switch on={names} change={(x) => (names = x)} label={t("Stunden mit Namen", "Hours with names")} hint={t("Sonst steht dort „Person 1“. Eine Prüfung braucht die Namen selten.", "Otherwise it says \"Person 1\". An audit rarely needs the names.")} />
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
      <div class="acts"><button class="b p" disabled={doing.now} onclick={() => start({ first, last, names })}>{t(`${span(first, last)} zusammenstellen`, `Put ${span(first, last)} together`)}</button>{#if again}<button class="b q" onclick={() => (again = false)}>{t("Doch nicht", "Never mind")}</button>{/if}</div>
    {:else}<p class="small mute">{t("Weil darin alles steht, kann das nur jemand aus der Verwaltung.", "Because it holds everything, only an admin can do this.")}</p>{/if}
  {/if}
</section>

<style>
  .card {
    display: grid;
    gap: 14px;
  }
  .ct {
    margin: 0;
  }
  .says {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.25;
  }
  .small {
    line-height: 1.55;
  }
  .lost {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .span {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    max-width: 320px;
  }
  .track {
    height: 8px;
    border-radius: 4px;
    background: var(--field);
    overflow: hidden;
  }
  .track i {
    display: block;
    width: calc(var(--w) * 100%);
    height: 100%;
    border-radius: 4px;
    background: var(--vizg);
    transition: width 0.6s var(--ease);
  }
</style>
