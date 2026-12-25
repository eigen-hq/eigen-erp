<script lang="ts">
  // A customer said something on their page: who and when, what they chose or
  // wrote, and what is ready because of it.
  import { data, day, Doing, go, t, tell, time, type CardProps } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact } from "../lib.ts";
  import Asked from "../parts/Asked.svelte";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { p, input, change, done }: CardProps = $props();
  const d = data(() => api.getDocument({ id: input.document, page: true }), ["document", "reply"]);
  const r = $derived(d.value?.replies.find((x) => x.id === input.reply));
  const extra = $derived((r?.chosen ?? []).map((n) => d.value?.doc.lines[n - 1]?.title).filter(Boolean));
  const doing = new Doing();
  const anew = () =>
    doing.do(async () => {
      const id = (await api.copyDocument({ id: input.document })).id;
      tell(t("Der neue Entwurf liegt bereit.", "The new draft is ready."), { undo: true });
      await go("/income/" + id);
    });
</script>

{#if d.value && r}
  <Side href="/income/{input.document}" label={t("Ganz ansehen", "See it all")}>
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
        <label class="field"><span>{t("Deine Antwort", "Your answer")}</span><textarea rows="3" disabled={done} value={input.text ?? ""} oninput={(e) => change({ text: e.currentTarget.value })}></textarea></label>
        <p class="mute small">{t("Gruß, Unterschrift und die Frage setze ich dazu.", "I add the greeting, the signature and their question.")}{#if r.sentTo}{" "}{t(`Geht an ${r.sentTo}.`, `Goes to ${r.sentTo}.`)}{/if}</p>
        {#if !r.sentTo && !done}<label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? ""} onchange={(e) => change({ to: e.currentTarget.value })} /></label>{/if}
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
</style>
