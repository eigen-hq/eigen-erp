<script lang="ts">
  // What went out about a paper, word for word, and whether it arrived.
  import { day, t, time } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Doc } from "../lib.ts";
  let { mails, name }: { mails: Doc["mails"]; /** The paper itself: "Invoice". */ name: string } = $props();
  const what: Record<string, string> = {
    reminder: t("Erinnerung", "Reminder"),
    ask: t("Nachfrage", "Question"),
    order: t("Auftragsbestätigung", "Order confirmation"),
    answer: t("Antwort", "Answer"),
    received: t("Eingangsbestätigung", "Confirmation"),
  };
  const back: Record<string, string> = { gone: t("Adresse gibt es nicht", "no such address"), full: t("Postfach voll", "mailbox full"), refused: t("abgelehnt", "refused") };
</script>

{#each mails.toReversed() as m (m.id)}
  <details>
    <summary><Icon name="mail" size={16} /><span>{what[m.kind] ?? name}<small>{day(m.at)}, {time(m.at)}, {t("an", "to")} {m.to}</small>{#if m.back}<small class="back">{t("Kam nicht an", "Did not arrive")}: {back[m.back]}{#if m.soon}. {t("Ich versuche es morgen noch einmal.", "I try again tomorrow.")}{/if}</small>{/if}</span></summary>
    <div><b>{m.subject}</b><p>{m.text}</p></div>
  </details>
{/each}

<style>
  summary {
    display: flex;
    gap: 12px;
    align-items: flex-start;
    padding: 8px 0;
    cursor: pointer;
    list-style: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary :global(svg) {
    flex: none;
    margin-top: 3px;
    color: var(--mute);
  }
  span {
    min-width: 0;
  }
  small {
    display: block;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .back {
    color: var(--warn);
  }
  div {
    display: grid;
    gap: 8px;
    margin: 4px 0 12px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    font-size: var(--t-sm);
  }
  div b {
    font-weight: 600;
  }
  p {
    line-height: 1.55;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
</style>
