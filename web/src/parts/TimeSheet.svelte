<script lang="ts">
  // Time worked, as quickly as writing it on a slip.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, hours, minutes, today, type Out } from "../lib.ts";
  import Switch from "./Switch.svelte";
  type Worked = Out<"getProject">["worked"][number];
  let { project, activities, people, w, onclose }: { project: number; activities: string[]; /** Who booked here before. */ people: string[]; w?: Worked; onclose: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let day = $state(w?.day ?? today()), took = $state(w ? String(Math.round((w.minutes / 60) * 100) / 100).replace(".", t(",", ".")) : ""), person = $state(w?.person ?? ""), activity = $state(w?.activity ?? ""), note = $state(w?.note ?? ""), free = $state(w ? !w.billable : false);
  const min = $derived(minutes(took));
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      await api.bookTime({ id: w?.id, project, day, minutes: min, person: person.trim() || undefined, activity: activity || undefined, note: note.trim() || undefined, free: free || undefined });
      onclose();
    }, true);
  const drop = () => doing.do(async () => (await api.deleteTime({ id: w!.id }), onclose(), tell(t("Die Zeit ist gelöscht.", "The time is deleted."), { undo: true })), true);
  const id = $props.id();
</script>

<Sheet title={w ? t("Zeit ändern", "Change the time") : t("Zeit eintragen", "Book time")} {onclose}>
  <form id="time" class="stack" onsubmit={(e) => (e.preventDefault(), void save())}>
    <div class="two">
      <label class="field"><span>{t("Wie lange", "How long")}</span><input bind:value={took} inputmode="decimal" placeholder="7:30" required /></label>
      <label class="field"><span>{t("Am", "On")}</span><input type="date" bind:value={day} max={today()} required /></label>
    </div>
    {#if activities.length}<div class="field"><span>{t("Was", "What")}</span><div class="seg" role="radiogroup" aria-label={t("Was", "What")}>{#each activities as a (a)}<button type="button" role="radio" aria-checked={activity === a} onclick={() => (activity = activity === a ? "" : a)}>{a}</button>{/each}</div></div>{/if}
    <label class="field"><span>{t("Notiz", "Note")}</span><input bind:value={note} placeholder={t("Unterschränke gesetzt", "Fitted the base units")} /></label>
    <label class="field"><span>{t("Wer", "Who")}</span><input bind:value={person} list={id} placeholder={t("Du selbst", "Yourself")} /></label>
    <datalist {id}>{#each people as p (p)}<option value={p}></option>{/each}</datalist>
    <Switch on={free} change={(x) => (free = x)} label={t("Nicht berechnen", "Do not bill it")} hint={t("Zum Beispiel aus Kulanz.", "As a favour, for example.")} />
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p" form="time" disabled={doing.now || !min}>{min ? t(`${hours(min)} eintragen`, `Book ${hours(min)}`) : t("Eintragen", "Book")}</button>{#if w}<button class="b bad" disabled={doing.now} onclick={drop}>{t("Löschen", "Delete")}</button>{/if}{/snippet}
</Sheet>

<style>
  .two {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }
</style>
