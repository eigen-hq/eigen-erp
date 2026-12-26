<script lang="ts">
  // A trip for the company: where, when and how far. What comes back for it
  // is worked out while one types.
  import { at, data, Doing, go, lang, num, Said, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, countries, exact, plus, reads, today, type Expense, type In, type Out, type Own } from "../lib.ts";
  import Num from "./Num.svelte";
  import Switch from "./Switch.svelte";
  import Who from "./Who.svelte";
  let { e, own, mine = !!own, saved, onclose }: { /** A trip that is entered already. */ e?: Expense; /** The same of who is here, as they see it. */ own?: Own; /** It is their own: who it was and for which project is not asked. */ mine?: boolean; saved?: (e?: Expense) => void; onclose: () => void } = $props();

  type Trip = In<"createTrip">;
  type Meals = NonNullable<Trip["meals"]>[number];
  // svelte-ignore state_referenced_locally
  const old: Trip = e?.trip?.trip ?? own?.trip ?? {}, was = !!(e ?? own);
  const f = $state({
    where: old.where ?? "", purpose: old.purpose ?? "", from: old.from || today(), until: old.until || old.from || today(), leave: old.leave ?? "", back: old.back ?? "",
    vehicle: (old.vehicle || (old.from ? "other" : "car")) as string, km: (old.km || undefined) as number | undefined, name: old.name ?? "", project: old.project ?? 0,
  });
  const said = was ? undefined : new Said(f, reads("trip"));
  let meals = $state.raw<Meals[]>(old.meals ?? []);
  let country = $state(old.country || "DE"), whole = $state<number | undefined>(old.whole || undefined), part = $state<number | undefined>(old.part || undefined);
  let known = $state(old.person ? { name: old.name ?? "", id: old.person } : undefined), owner = $state<boolean | undefined>(old.owner ?? undefined);
  const person = $derived(known && known.name === f.name ? known.id : 0);
  // svelte-ignore state_referenced_locally
  const projects = data(async () => (mine ? undefined : api.listProjects({ state: "open" })), ["project"]);

  const left = (d: string) => {
    if (d && (f.until < d || f.until === f.from)) f.until = d;
    f.from = d;
  };
  const input = $derived<Trip>({
    where: f.where.trim(), purpose: f.purpose.trim(), from: f.from, until: f.until, leave: f.leave, back: f.back, awake: false,
    vehicle: f.vehicle as Trip["vehicle"], km: f.vehicle === "other" ? 0 : (f.km ?? 0), meals,
    country: country === "DE" ? "" : country, whole: country === "DE" ? 0 : (whole ?? 0), part: country === "DE" ? 0 : (part ?? 0),
    ...(mine ? {} : { ...(person ? { person } : f.name ? { name: f.name } : {}), ...(owner === undefined ? {} : { owner }), project: f.project }),
  });

  let view = $state.raw<Pick<Out<"previewTrip">, "lines" | "total"> & Partial<Out<"previewTrip">>>(), n = 0;
  $effect(() => {
    const ask = input;
    const turn = ++n;
    const timer = setTimeout(async () => {
      try {
        const v = mine ? await api.previewMyTrip({ ...ask, id: own?.id }) : await api.previewTrip({ ...ask, expense: e?.id });
        if (turn === n) view = v;
      } catch {
        // While one is still typing nothing has to add up.
      }
    }, 180);
    return () => clearTimeout(timer);
  });

  const days = $derived.by(() => {
    const out: string[] = [];
    for (let d = f.from; d && d <= f.until && out.length < 31; d = plus(d, 1)) out.push(d);
    return out;
  });
  const dayName = (d: string) => new Date(d + "T12:00:00").toLocaleDateString(lang === "de" ? "de-DE" : "en-GB", { weekday: "long", day: "numeric", month: "short" });
  const three: ["breakfast" | "lunch" | "dinner", string][] = [["breakfast", t("Frühstück", "Breakfast")], ["lunch", t("Mittag", "Lunch")], ["dinner", t("Abend", "Dinner")]];
  const has = (d: string, m: "breakfast" | "lunch" | "dinner") => !!meals.find((x) => x.day === d)?.[m];
  const flip = (d: string, m: "breakfast" | "lunch" | "dinner") => (meals = [...meals.filter((x) => x.day !== d), { ...meals.find((x) => x.day === d), day: d, [m]: !has(d, m) }]);
  const eaten = $derived(meals.filter((m) => days.includes(m.day ?? "")).reduce((s, m) => s + three.filter((x) => m[x[0]]).length, 0));

  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (said && !(await said.ready(form))) return;
      if (mine) {
        const x = await api.saveMyTrip({ id: own?.id, change: input });
        saved?.();
        tell(own ? t("Neu ausgerechnet.", "Worked out again.") : t(`Eingetragen. Du bekommst ${exact(x.gross ?? 0)} zurück, sobald jemand darauf geschaut hat.`, `Entered. You get ${exact(x.gross ?? 0)} back as soon as somebody has looked at it.`), { undo: true });
      } else if (e) {
        // Who it was goes along only when it changed: it decides on more than the name.
        const { person: p, name: who, ...rest } = input;
        const x = await api.updateTrip({ id: e.id, change: { ...rest, project: rest.project as number | undefined, ...(p !== old.person ? (p ? { person: p } : { name: who }) : {}) } });
        saved?.(x);
        tell(t("Neu ausgerechnet.", "Worked out again."), { undo: true });
      } else {
        const x = await api.createTrip(input);
        tell(t(`Eingetragen. ${x.payer} bekommt ${exact(x.gross)} zurück.`, `Entered. ${x.payer} gets ${exact(x.gross)} back.`), { undo: true });
        if (at.path.startsWith("/expenses")) await go("/expenses/" + x.id);
      }
      onclose();
    }, true);
  const id = $props.id();
</script>

<Sheet title={was ? t("Reise ändern", "Change the trip") : t("Fahrt oder Reise", "A drive or a trip")} {onclose}>
  <form {id} class="stack" novalidate={!!said} onsubmit={(x) => (x.preventDefault(), void save(x.currentTarget))}>
    {#if said}<Say {said} hint={t("Gestern mit dem eigenen Auto zu Weber nach Bonn, 64 km, von 8 bis 17 Uhr", "Yesterday with my own car to Weber in Bonn, 64 km, 8 am to 5 pm")} />{/if}
    <div class="two">
      <label class="field"><span>{t("Wohin", "Where to")}</span><input bind:value={f.where} placeholder={t("Bonn", "Bonn")} required /></label>
      <label class="field"><span>{t("Bei wem, wofür", "With whom, what for")}</span><input bind:value={f.purpose} placeholder={t("Weber, Besprechung", "Weber, a meeting")} required /></label>
      <div class="field"><span id="{id}-a">{t("Los", "Left")}</span><div class="when"><input type="date" value={f.from} aria-labelledby="{id}-a" onchange={(x) => left(x.currentTarget.value)} required /><input type="time" bind:value={f.leave} aria-label={t("Los um", "Left at")} /></div></div>
      <div class="field"><span id="{id}-b">{t("Wieder da", "Back")}</span><div class="when"><input type="date" bind:value={f.until} min={f.from} aria-labelledby="{id}-b" required /><input type="time" bind:value={f.back} aria-label={t("Wieder da um", "Back at")} /></div></div>
    </div>
    <div class="field">
      <span>{t("Womit", "How")}</span>
      <div class="seg" role="radiogroup" aria-label={t("Womit", "How")}>
        {#each [["car", t("Eigenes Auto", "Own car")], ["motorcycle", t("Motorrad", "Motorcycle")], ["other", t("Anders", "Other")]] as const as v (v[0])}<button type="button" role="radio" aria-checked={f.vehicle === v[0]} onclick={() => (f.vehicle = v[0])}>{v[1]}</button>{/each}
      </div>
    </div>
    {#if f.vehicle !== "other"}<div class="field short"><span>{t("Kilometer, hin und zurück", "Kilometres, there and back")}</span><Num value={f.km} digits={1} change={(v) => (f.km = v && v > 0 ? v : undefined)} label={t("Kilometer, hin und zurück", "Kilometres, there and back")} placeholder="64" /></div>{/if}
    {#if !mine}<div class="two">
      <div class="field"><span>{t("Wer", "Who")}</span><Who class="in" kind="staff" label={t("Wer", "Who")} placeholder={t("Du selbst", "Yourself")} value={f.name} picked={person} pick={async (c) => { const name = c.partner ? (await api.getPartner({ id: c.partner })).partner.name : (c.customer?.name ?? ""); known = c.partner ? { name, id: c.partner } : undefined; owner = undefined; f.name = name; }} /></div>
      {#if projects.value?.projects.length}<label class="field"><span>{t("Für ein Projekt", "For a project")}</span><select bind:value={f.project}><option value={0}>{t("Keins", "None")}</option>{#each projects.value.projects as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>{/if}
    </div>{/if}
    <details open={eaten > 0}>
      <summary><Icon name="caret" size={12} />{t("Essen, das schon bezahlt war", "Meals that were paid for")}{#if eaten}<span class="mute">{num(eaten)}</span>{/if}</summary>
      <div class="more">
        <p class="mute small">{t("Von der Firma, vom Gastgeber oder mit dem Hotel. Dafür gibt es dann weniger.", "By the company, the host or with the hotel. That much less comes back.")}</p>
        {#each days as d (d)}
          <div class="day"><span>{dayName(d)}</span><div class="chips" role="group" aria-label={dayName(d)}>{#each three as m (m[0])}<button type="button" class="b sm" class:p={has(d, m[0])} aria-pressed={has(d, m[0])} onclick={() => flip(d, m[0])}>{m[1]}</button>{/each}</div></div>
        {/each}
      </div>
    </details>
    <details open={country !== "DE"}>
      <summary><Icon name="caret" size={12} />{t("Im Ausland", "Abroad")}</summary>
      <div class="more">
        <label class="field short"><span>{t("Land", "Country")}</span><select bind:value={country}>{#each countries as c (c[0])}<option value={c[0]}>{c[1]}</option>{/each}</select></label>
        {#if country !== "DE"}
          <p class="mute small">{t("Fürs Essen hat jedes Land einen eigenen Satz, und den kenne ich nicht. Er steht in der Liste „Reisekosten“ des Bundesfinanzministeriums.", "Every country has a rate of its own for meals, which I do not know. It is in the travel expenses list of the German ministry of finance.")}</p>
          <div class="two">
            <div class="field"><span>{t("Für einen ganzen Tag", "For a whole day")}</span><Num money value={whole} change={(v) => (whole = v)} label={t("Für einen ganzen Tag", "For a whole day")} /></div>
            <div class="field"><span>{t("An- und Abreise", "Leaving and coming back")}</span><Num money value={part} change={(v) => (part = v)} label={t("An- und Abreise", "Leaving and coming back")} /></div>
          </div>
        {/if}
      </div>
    </details>
    {#if view?.trip?.owner != null}<Switch on={owner ?? view.trip.owner} change={(x) => (owner = x)} label={t("Gehört die Firma dieser Person?", "Does this person own the company?")} hint={t("Die Steuerberatung bucht das dann anders.", "The tax advisor books it differently then.")} />{/if}
    {#if view?.lines.length}
      <ul class="lines" aria-label={t("Das gibt es zurück", "What comes back")}>
        {#each view.lines as l, i (i)}<li><span>{l.title}<small>{l.text}</small></span>{#if l.sum}<small class="how">{l.sum}</small>{/if}<b>{l.is}</b></li>{/each}
      </ul>
    {/if}
    <p class="mute small">{t("Fahrkarten, Hotel und Parken gibst du als Belege ab.", "Hand in tickets, hotel and parking as receipts.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form={id} disabled={doing.now}>{view?.total ? t(`${exact(view.total)} ${was ? "speichern" : "eintragen"}`, `${was ? "Save" : "Enter"} ${exact(view.total)}`) : was ? t("Speichern", "Save") : t("Eintragen", "Enter")}</button><button class="b l" onclick={onclose}>{t("Zurück", "Back")}</button>{/snippet}
</Sheet>

<style>
  .two {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px 12px;
  }
  .when {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
  }
  .when input {
    min-width: 0;
  }
  .short {
    max-width: 50%;
    padding-right: 6px;
  }
  summary {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 32px;
    color: var(--t2);
    font-weight: 500;
    cursor: pointer;
    list-style: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary :global(svg) {
    rotate: -90deg;
    transition: rotate var(--d2) var(--ease);
  }
  details[open] > summary :global(svg) {
    rotate: 0deg;
  }
  .more {
    display: grid;
    gap: 12px;
    padding-top: 4px;
  }
  .day {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px 12px;
    font-size: var(--t-sm);
  }
  .chips {
    display: flex;
    gap: 6px;
  }
  .lines {
    padding: 6px 16px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .lines li {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 9px 0;
  }
  .lines li + li {
    border-top: 1px solid var(--hl);
  }
  .lines span {
    flex: 1;
    min-width: 0;
  }
  .lines small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .lines .how,
  .lines b {
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .lines b {
    min-width: 62px;
    text-align: right;
    font-weight: 500;
  }
</style>
