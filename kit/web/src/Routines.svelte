<script lang="ts">
  // What the agent does again and again for the person: each order with when
  // it runs and what came of it. A new one is said in plain words, to the agent.
  import Icon from "@cell/ui/Icon.svelte";
  import { tick } from "svelte";
  import { call } from "./api.ts";
  import { data } from "./data.svelte.ts";
  import Fault from "./Fault.svelte";
  import { here } from "./me.svelte.ts";
  import Menu from "./Menu.svelte";
  import { Doing, tell } from "./say.svelte.ts";
  import { talk } from "./talk.svelte.ts";
  import { day, lang, t, time } from "./words.ts";

  type Routine = { id: number; title: string; task: string; days: number[]; monthDay?: number; time: string; paused: boolean; when: string; next?: string; running: boolean; again?: string; last?: { at: string; how: "said" | "nothing" | "failed"; talk: number; card?: number } };
  let { ideas = [] }: { /** Two or three examples from the app, whole sentences with their time. */ ideas?: string[] } = $props();

  const all = data(() => call<{ routines: Routine[] }>("listRoutines"), ["routine", "proposal"]);
  const list = $derived(all.value?.routines);
  const doing = new Doing(), saving = new Doing();
  const put = (r: Routine) => all.value && all.set({ routines: all.value.routines.map((x) => (x.id === r.id ? r : x)) });

  let wish = $state(""), field = $state<HTMLTextAreaElement>();
  function order() {
    const said = wish.trim();
    if (!said) return;
    wish = "";
    talk.fresh(); // a matter of its own
    talk.about = { ref: "routines", label: t("Fester Auftrag", "Standing order") };
    void talk.say(said);
  }
  const suggest = (idea: string) => ((wish = idea), void tick().then(() => (field?.focus(), field?.setSelectionRange(idea.length, idea.length))));

  const pause = (r: Routine) => doing.do(async () => put(await call<Routine>("updateRoutine", { id: r.id, paused: !r.paused })));
  const now = (r: Routine) => doing.do(async () => put(await call<Routine>("runRoutine", { id: r.id })));
  const drop = (r: Routine) =>
    doing.do(async () => {
      await call("dropRoutine", { id: r.id });
      tell(t(`„${r.title}“ ist gelöscht.`, `“${r.title}” is deleted.`), { undo: true });
      await all.again();
    });

  // One is changed at a time, where it stands.
  let open = $state(0), draft = $state({ title: "", task: "", monthly: false, days: [] as number[], monthDay: 1, time: "" });
  function change(r: Routine) {
    draft = { title: r.title, task: r.task, monthly: !!r.monthDay, days: r.days.length ? [...r.days] : [1, 2, 3, 4, 5, 6, 7], monthDay: r.monthDay || 1, time: r.time };
    saving.fault = undefined;
    open = r.id;
  }
  async function close(id: number) {
    open = 0;
    await tick();
    document.getElementById(`routine-${id}`)?.focus();
  }
  const save = (id: number) =>
    saving.do(async () => {
      put(await call<Routine>("updateRoutine", { id, title: draft.title, task: draft.task, time: draft.time, ...(draft.monthly ? { monthDay: draft.monthDay } : { days: draft.days }) }));
      await close(id);
    }, true);
  const turn = (d: number) => (draft.days = draft.days.includes(d) ? draft.days.filter((x) => x !== d) : [...draft.days, d].sort());

  const week = [1, 2, 3, 4, 5, 6, 7].map((n) => {
    const name = (weekday: "short" | "long") => new Intl.DateTimeFormat(lang, { weekday, timeZone: "UTC" }).format(Date.UTC(2024, 0, n)); // a month that began on a Monday
    return { n, short: name("short"), long: name("long") };
  });
  const big = (s: string) => s.replace(/^./, (c) => c.toUpperCase());
  const results = { said: t("Das habe ich gefunden", "This is what I found"), nothing: t("Es gab nichts Neues", "There was nothing new"), failed: t("Es hat nicht geklappt", "It did not work out") };
</script>

{#if all.fault && !list}<Fault fault={all.fault} again={all.again} small />
{:else if !list}<div class="wait" style:height="96px"></div>
{:else}
  <div class="all">
    {#if list.length}
      <ul>
        {#each list as r (r.id)}
          <li class:off={r.paused}>
            {#if open === r.id}
              <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
              <form class="edit" aria-label={r.title} onsubmit={(e) => (e.preventDefault(), save(r.id))} onkeydown={(e) => e.key === "Escape" && (e.stopPropagation(), close(r.id))}>
                <!-- svelte-ignore a11y_autofocus -->
                <label class="field"><span>{t("Was ich machen soll", "What I am to do")}</span><textarea bind:value={draft.task} required autofocus maxlength="4000"></textarea></label>
                <div class="field">
                  <span>{t("Wann", "When")}</span>
                  <div class="time">
                    <div class="seg" role="radiogroup" aria-label={t("Wie oft", "How often")}>
                      <button type="button" role="radio" aria-checked={!draft.monthly} onclick={() => (draft.monthly = false)}>{t("Jede Woche", "Every week")}</button>
                      <button type="button" role="radio" aria-checked={draft.monthly} onclick={() => (draft.monthly = true)}>{t("Jeden Monat", "Every month")}</button>
                    </div>
                    {#if draft.monthly}
                      <select aria-label={t("Tag im Monat", "Day of the month")} bind:value={draft.monthDay}>
                        {#each Array.from({ length: 31 }, (_, i) => i + 1) as d (d)}<option value={d}>{d === 31 ? t("am letzten Tag", "on the last day") : t(`am ${d}.`, `on day ${d}`)}</option>{/each}
                      </select>
                    {:else}
                      <div class="days" role="group" aria-label={t("Wochentage", "Weekdays")}>
                        {#each week as d (d.n)}<button type="button" aria-pressed={draft.days.includes(d.n)} aria-label={d.long} title={d.long} onclick={() => turn(d.n)}>{d.short}</button>{/each}
                      </div>
                    {/if}
                    <label class="at">{t("um", "at")}<input type="time" required bind:value={draft.time} aria-label={t("Uhrzeit", "Time")} /></label>
                  </div>
                </div>
                <label class="field"><span>{t("Name", "Name")}</span><input bind:value={draft.title} required maxlength="80" /></label>
                {#if saving.fault}<Fault fault={saving.fault} small />{/if}
                <div class="acts">
                  <button class="b p" disabled={saving.now || !draft.task.trim() || (!draft.monthly && !draft.days.length)}>{t("Speichern", "Save")}</button>
                  <button type="button" class="b" onclick={() => close(r.id)}>{t("Abbrechen", "Cancel")}</button>
                </div>
              </form>
            {:else}
              <div class="one">
                <button class="mid" id="routine-{r.id}" title={t("Ändern", "Change")} onclick={() => change(r)}>
                  <b>{r.title}</b>
                  <small>{big(r.when)}{#if r.paused}{t(", gerade angehalten", ", paused for now")}{:else if r.next}{t(`, nächstes Mal ${day(r.next)}`, `, next ${day(r.next)}`)}{/if}</small>
                </button>
                {#if r.running}<small class="agentv now">{t("Ich bin gerade dabei …", "I am at it right now …")}</small>
                {:else if r.again}<small>{t(`Eben hat es nicht geklappt. Um ${time(r.again)} versuche ich es noch einmal.`, `It did not work out just now. I try again at ${time(r.again)}.`)}</small>
                {:else if r.last}<small>{big(day(r.last.at))}: <button class="lk" onclick={() => talk.show(r.last!.talk)}>{results[r.last.how]}</button></small>{/if}
              </div>
              <button class="sw" role="switch" aria-checked={!r.paused} aria-label={r.title} title={r.paused ? t("Wieder aufnehmen", "Resume") : t("Anhalten", "Pause")} onclick={() => pause(r)}></button>
              <button class="b q round" aria-label={t(`Ändern: ${r.title}`, `Change: ${r.title}`)} title={t("Ändern", "Change")} onclick={() => change(r)}><Icon name="write" size={14} /></button>
              <Menu
                label={t(`Mehr zu ${r.title}`, `More about ${r.title}`)}
                items={[...(r.running || !here.me?.model ? [] : [{ label: t("Jetzt gleich machen", "Do it right now"), press: () => void now(r) }, "-" as const]), { label: t("Löschen", "Delete"), press: () => void drop(r), bad: true }]}><Icon name="dots" size={16} /></Menu
              >
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if here.me && !here.me.model}
      <p class="mute small">{t("Sobald ein KI-Modell verbunden ist, nehme ich hier Aufträge an. Jemand aus der Verwaltung verbindet eines in der Console unter KI.", "As soon as an AI model is connected I take orders here. An admin connects one in the console under AI.")}</p>
    {:else}
      <form class="new" onsubmit={(e) => (e.preventDefault(), order())}>
        <label class="field">
          <span>{list.length ? t("Was soll ich noch regelmäßig für dich machen?", "What else should I do for you regularly?") : t("Was soll ich regelmäßig für dich machen?", "What should I do for you regularly?")}</span>
          <span class="say">
            <textarea bind:this={field} bind:value={wish} rows="1" enterkeyhint="send" placeholder={list.length ? "" : t("Sag es in deinen Worten", "Say it in your own words")} onkeydown={(e) => e.key === "Enter" && !e.shiftKey && !e.isComposing && (e.preventDefault(), order())}></textarea>
            <button class="go" aria-label={t("Auftrag geben", "Give the order")} title={t("Auftrag geben", "Give the order")} disabled={!wish.trim()}><Icon name="up" size={16} /></button>
          </span>
        </label>
        {#if !list.length && ideas.length}
          <div class="ideas" role="group" aria-label={t("Zum Beispiel", "For example")}>
            {#each ideas as idea (idea)}<button type="button" onclick={() => suggest(idea)}>{idea}</button>{/each}
          </div>
        {/if}
      </form>
    {/if}
  </div>
{/if}

<style>
  .all {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s5);
  }
  li {
    position: relative;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 0;
  }
  li + li::before {
    content: "";
    position: absolute;
    inset: 0 0 auto;
    height: 1px;
    background: var(--hl);
  }
  li:first-child {
    padding-top: 0;
  }
  li:last-child {
    padding-bottom: 0;
  }
  .one {
    flex: 1;
    display: grid;
    justify-items: start;
    gap: 2px;
    min-width: 0;
  }
  .mid {
    display: grid;
    gap: 2px;
    max-width: 100%;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    text-align: left;
    cursor: pointer;
  }
  .mid:hover b {
    text-decoration: underline;
    text-decoration-color: var(--hl3);
    text-underline-offset: 3px;
  }
  b {
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  small {
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.45;
    text-wrap: pretty;
  }
  .off b {
    color: var(--mute);
  }
  .edit,
  .new {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  .edit {
    flex: 1;
    min-width: 0;
    padding: 4px 0 8px;
  }
  .edit textarea {
    min-height: 64px;
    resize: none;
  }
  .time {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
  }
  .days {
    display: flex;
    gap: 4px;
  }
  .days button {
    width: 36px;
    height: 36px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--field);
    color: var(--t2);
    font-size: var(--t-cap);
    font-weight: 500;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .days button:hover {
    background: var(--tint2);
  }
  .days button[aria-pressed="true"] {
    background: var(--ink);
    color: var(--bg-page);
  }
  .time select,
  .time .at input {
    width: auto;
    min-height: 36px;
    padding: 6px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--field);
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  .at {
    display: flex;
    align-items: center;
    gap: 10px;
    color: var(--t2);
  }
  .say {
    position: relative;
    display: block;
  }
  .say textarea {
    display: block;
    min-height: 48px;
    max-height: 200px;
    padding: 12px 54px 12px 16px;
    border-radius: 24px;
    line-height: 24px;
    resize: none;
  }
  .go {
    position: absolute;
    right: 6px;
    bottom: 6px;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .go:disabled {
    background: transparent;
    color: var(--mute);
    opacity: 1;
  }
  .ideas {
    display: grid;
    justify-items: start;
    gap: 6px;
  }
  .ideas button {
    padding: 9px 16px;
    border: 0;
    border-radius: 18px;
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.4;
    text-align: left;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .ideas button:hover {
    background: var(--tint-ink);
    color: var(--ink);
  }
</style>
