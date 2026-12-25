<script lang="ts">
  // A customer said something, on their page or by mail: who and when, what
  // they chose or wrote, and what is ready because of it.
  import { data, day, Doing, go, t, tell, time, type CardProps } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact } from "../lib.ts";
  import Asked from "../parts/Asked.svelte";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { p, input, change, done }: CardProps = $props();
  const id = $derived<number>(input.document ?? input.id);
  const d = data(() => api.getDocument({ id, page: true }), ["document", "reply"]);
  const r = $derived(d.value?.replies.find((x) => x.id === input.reply));
  const extra = $derived((r?.chosen ?? []).map((n) => d.value?.doc.lines[n - 1]?.title).filter(Boolean));
  // A yes by mail to a quote that leaves something to choose: what do they take?
  const choice = $derived(p.kind === "saidYes" ? (d.value?.doc.lines ?? []).map((l, i) => ({ ...l, no: i + 1 })).filter((l) => l.optional) : []);
  const pick = (no: number, on: boolean) => change({ chosen: [...((input.chosen as number[]) ?? []).filter((n) => n !== no), ...(on ? [no] : [])].sort((a, b) => a - b) });
  const doing = new Doing();
  const anew = () =>
    doing.do(async () => {
      const draft = (await api.copyDocument({ id })).id;
      tell(t("Der neue Entwurf liegt bereit.", "The new draft is ready."), { undo: true });
      await go("/income/" + draft);
    });
</script>

{#if d.value && r}
  <Side after href="/income/{id}" label={t("Ganz ansehen", "See it all")}>
    {#snippet picture()}<Paper page={d.value!.page!} mini fold />{/snippet}
    {#if p.kind === "accepted"}
      <dl>
        <dt>{t("Angenommen", "Accepted")}</dt>
        <dd>{day(r.at)}, {time(r.at)}{#if r.name}<br />{t("durch", "by")} {r.name}{/if}</dd>
        {#if extra.length}<dt>{t("Auf Wunsch dabei", "They also want")}</dt><dd>{extra.join(", ")}</dd>{/if}
        <dt>{t("Zusammen", "In total")}</dt>
        <dd><b>{exact(r.gross ?? 0)}</b></dd>
      </dl>
      {#if input.draft}<a class="b" href="/income/{input.draft}"><Icon name="files" size={14} />{t("Entwurf der Rechnung", "Draft of the invoice")}</a>{/if}
      {#if input.project}<a class="b" href="/projects/{input.project}"><Icon name="todo" size={14} />{t("Zum Projekt", "To the project")}</a>{/if}
    {:else}
      <Asked reply={r} />
      {#if p.kind === "declined" && !done}
        <button class="b" disabled={doing.now} onclick={anew}><Icon name="files" size={14} />{t("Neues Angebot daraus machen", "Make a new quote from it")}</button>
      {:else if p.kind === "question"}
        <label class="field"><span>{t("Deine Antwort", "Your answer")}</span><textarea rows={input.text ? 6 : 3} disabled={done} value={input.text ?? ""} oninput={(e) => change({ text: e.currentTarget.value })}></textarea></label>
        <p class="mute small">{r.kind === "mail" ? t("Anrede, Gruß und die Mail darunter setze ich dazu.", "I add the greeting, the goodbye and their mail below.") : t("Anrede, Gruß und die Frage setze ich dazu.", "I add the greeting, the goodbye and their question.")}{#if r.sentTo}{" "}{t(`Geht an ${input.to || r.sentTo}.`, `Goes to ${input.to || r.sentTo}.`)}{/if}</p>
        {#if !r.sentTo && !done}<label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? ""} onchange={(e) => change({ to: e.currentTarget.value })} /></label>{/if}
      {:else if p.kind === "pays"}
        <label class="field when"><span>{t("Keine Erinnerung bis", "No reminder until")}</span><input type="date" value={input.until} disabled={done} onchange={(e) => e.currentTarget.value && change({ until: e.currentTarget.value })} /></label>
      {:else if choice.length}
        <fieldset disabled={done}>
          <legend>{t("Was nehmen sie dazu?", "What else do they take?")}</legend>
          {#each choice as l (l.no)}<label class="opt"><input type="checkbox" checked={!!input.chosen?.includes(l.no)} onchange={(e) => pick(l.no, e.currentTarget.checked)} /><span>{l.title}</span><b>{exact(Math.round((l.qty ?? 1) * (l.price ?? 0) * (100 - (l.discount ?? 0))) / 100)}</b></label>{/each}
        </fieldset>
      {/if}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}

<style>
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px 20px;
    align-items: baseline;
  }
  dt {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  dd {
    overflow-wrap: anywhere;
  }
  .b {
    justify-self: start;
  }
  .when {
    justify-self: start;
  }
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0 0 4px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .opt {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    min-height: 40px;
    cursor: pointer;
  }
  .opt input {
    width: 18px;
    height: 18px;
    accent-color: var(--ink);
  }
  .opt b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
</style>
