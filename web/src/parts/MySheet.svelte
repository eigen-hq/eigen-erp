<script lang="ts">
  // What somebody paid and has no receipt for, such as a parking meter: they say it in one sentence, see what
  // I made of it, and say yes. Whoever would rather fill in fields finds them behind one press.
  import { day, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, inCoin, today, type In } from "../lib.ts";
  import { heard } from "../said.ts";
  import MyFields from "./MyFields.svelte";
  let { saved, onclose }: { saved: () => Promise<void>; onclose: () => void } = $props();
  type Said = In<"changeMine">["change"];
  let line = $state(""), hand = $state<Said>();
  const v = $derived<Said>(hand ?? heard(line, today()));
  const ready = $derived(!!v.gross && !!v.date && !!v.text?.trim());
  const sum = $derived(v.gross ? inCoin(v.gross, v.currency || "EUR") : "");
  const doing = new Doing();
  const save = (e: SubmitEvent) => {
    e.preventDefault();
    if (!ready) return;
    void doing.do(async () => {
      const got = await api.handIn({ ...v, paid: "me" });
      onclose();
      if (!got) return; // no network: it waits on the device
      tell(t("Eingetragen.", "Entered."), { undo: true });
      await saved();
    }, true);
  };
  const id = $props.id();
</script>

<Sheet title={t("Ohne Beleg", "Without a receipt")} {onclose}>
  <form {id} class="stack" onsubmit={save}>
    {#if hand}<MyFields {v} only={["gross", "date", "text"]} put={(c) => (hand = { ...v, ...c })} />
    {:else}
      <label class="field"><span>{t("Was hast du bezahlt, und wofür?", "What did you pay, and what for?")}</span><input bind:value={line} autocomplete="off" enterkeyhint="done" placeholder={t("8,50 für Parken in Bonn", "8.50 for parking in Bonn")} /></label>
      <div class="heard" class:some={line.trim()}>
        <p aria-live="polite">
          {#if !line.trim()}<span class="t2">{t("Ein Satz reicht. War es nicht heute, schreib den Tag dazu.", "One sentence is enough. If it was not today, add the day.")}</span>
          {:else}<b>{sum || t("Wie viel war es?", "How much was it?")}</b> <span>{v.text || t("Wofür war es?", "What was it for?")}</span> <small>{day(v.date!)}</small>{/if}
        </p>
        <button type="button" class="b sm" onclick={() => (hand = { ...v })}>{line.trim() ? t("Ändern", "Change") : t("Einzeln ausfüllen", "Fill in fields")}</button>
      </div>
    {/if}
    <p class="mute small">{t("Wer die Bücher führt, sieht es sich vorher an. Hast du doch noch einen Beleg, gib lieber ein Foto davon ab.", "Somebody who keeps the books looks at it first. If you do have a receipt, better hand in a photo of it.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form={id} disabled={doing.now || !ready}>{sum ? t(`${sum} eintragen`, `Enter ${sum}`) : t("Eintragen", "Enter")}</button><button class="b l" onclick={onclose}>{t("Zurück", "Back")}</button>{/snippet}
</Sheet>

<style>
  .heard {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 56px;
  }
  .some {
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .heard p {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .heard .b {
    flex: none;
  }
  .heard small {
    display: block;
    color: var(--mute);
  }
</style>
