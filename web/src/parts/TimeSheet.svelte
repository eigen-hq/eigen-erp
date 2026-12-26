<script lang="ts">
  // Time worked, as quickly as writing it on a slip.
  import { Doing, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, hours, minutes, reads, today, type Out } from "../lib.ts";
  import Switch from "./Switch.svelte";
  type Worked = Out<"getProject">["worked"][number];
  let { project, activities, people, w, onclose }: { project: number; activities: string[]; /** Who booked here before. */ people: string[]; w?: Worked; onclose: () => void } = $props();
  const long = (min: number) => String(Math.round((min / 60) * 100) / 100).replace(".", t(",", "."));
  // svelte-ignore state_referenced_locally
  const f = $state({ took: w ? long(w.minutes) : "", day: w?.day ?? today(), person: w?.person ?? "", activity: w?.activity ?? "", note: w?.note ?? "", free: w ? !w.billable : false });
  // svelte-ignore state_referenced_locally
  const said = w ? undefined : new Said(f, reads("time", `project/${project}`), { show: { took: long } });
  const min = $derived(minutes(f.took));
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (said && !(await said.ready(form))) return;
      await api.bookTime({ id: w?.id, project, day: f.day, minutes: min, person: f.person.trim() || undefined, activity: f.activity || undefined, note: f.note.trim() || undefined, free: f.free || undefined });
      onclose();
    }, true);
  const drop = () => doing.do(async () => (await api.deleteTime({ id: w!.id }), onclose(), tell(t("Die Zeit ist gelöscht.", "The time is deleted."), { undo: true })), true);
  const id = $props.id();
</script>

<Sheet title={w ? t("Zeit ändern", "Change the time") : t("Zeit eintragen", "Book time")} {onclose}>
  <form id="time" class="stack" novalidate={!!said} onsubmit={(e) => (e.preventDefault(), void save(e.currentTarget))}>
    {#if said}<Say {said} hint={activities.length ? t(`3,5 Stunden gestern ${activities[0]}, Unterschränke gesetzt`, `3.5 hours yesterday, ${activities[0]}, fitted the base units`) : t("3,5 Stunden gestern, Unterschränke gesetzt", "3.5 hours yesterday, fitted the base units")} />{/if}
    <div class="fields">
      <label class="field"><span>{t("Wie lange", "How long")}</span><input bind:value={f.took} inputmode="decimal" placeholder="7:30" required /></label>
      <label class="field"><span>{t("Am", "On")}</span><input type="date" bind:value={f.day} max={today()} required /></label>
      {#if activities.length}<div class="field all"><span>{t("Was", "What")}</span><div class="seg" role="radiogroup" aria-label={t("Was", "What")}>{#each activities as a (a)}<button type="button" role="radio" aria-checked={f.activity === a} onclick={() => (f.activity = f.activity === a ? "" : a)}>{a}</button>{/each}</div></div>{/if}
      <label class="field"><span>{t("Notiz", "Note")}</span><input bind:value={f.note} /></label>
      <label class="field"><span>{t("Wer", "Who")}</span><input bind:value={f.person} list={id} placeholder={t("Du selbst", "Yourself")} /></label>
    </div>
    <datalist {id}>{#each people as p (p)}<option value={p}></option>{/each}</datalist>
    <Switch on={f.free} change={(x) => (f.free = x)} label={t("Nicht berechnen", "Do not bill it")} hint={t("Zum Beispiel aus Kulanz.", "As a favour, for example.")} />
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p" form="time" disabled={doing.now}>{min ? t(`${hours(min)} eintragen`, `Book ${hours(min)}`) : t("Eintragen", "Book")}</button>{#if w}<button class="b bad" disabled={doing.now} onclick={drop}>{t("Löschen", "Delete")}</button>{/if}{/snippet}
</Sheet>
