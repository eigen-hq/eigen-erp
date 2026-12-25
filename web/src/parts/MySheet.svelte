<script lang="ts">
  // What somebody paid and has no receipt for, such as a parking meter.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact, today, type In } from "../lib.ts";
  import MyFields from "./MyFields.svelte";
  let { saved, onclose }: { saved: () => Promise<void>; onclose: () => void } = $props();
  type Said = In<"changeMine">["change"];
  let v = $state<Said>({ date: today() });
  const ready = $derived(!!v.gross && !!v.date && !!v.text?.trim());
  const doing = new Doing();
  const save = (e: SubmitEvent) => {
    e.preventDefault();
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
    <MyFields {v} only={["gross", "date", "text"]} put={(c) => (v = { ...v, ...c })} />
    <p class="mute small">{t("Wer die Bücher führt, sieht es sich vorher an. Hast du doch noch einen Beleg, gib lieber ein Foto davon ab.", "Somebody who keeps the books looks at it first. If you do have a receipt, better hand in a photo of it.")}</p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p l" form={id} disabled={doing.now || !ready}>{v.gross ? t(`${exact(v.gross)} eintragen`, `Enter ${exact(v.gross)}`) : t("Eintragen", "Enter")}</button><button class="b l" onclick={onclose}>{t("Zurück", "Back")}</button>{/snippet}
</Sheet>
