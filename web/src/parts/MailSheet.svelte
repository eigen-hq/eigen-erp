<script lang="ts">
  // The mail as it goes out, to read once and to change. Nothing leaves
  // before this button.
  import { Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Snippet } from "svelte";
  import Contacts from "./Contacts.svelte";
  type Mail = { to: string; subject: string; text: string };
  let { title, mail, files, yes, send, onclose, hint = "", partner = 0, children }: { title: string; mail: Mail; files: string[]; yes: string; send: (m: Partial<Mail>) => Promise<unknown>; onclose: () => void; hint?: string; partner?: number; children?: Snippet } = $props();
  // svelte-ignore state_referenced_locally
  let to = $state(mail.to), subject = $state(mail.subject), text = $state(mail.text);
  const doing = new Doing();
  const go = () =>
    doing.do(async () => {
      // What nobody changed stays the usual text.
      await send({ to: to.trim() !== mail.to ? to.trim() : undefined, subject: subject !== mail.subject ? subject : undefined, text: text !== mail.text ? text : undefined });
      onclose();
    }, true);
</script>

<Sheet {title} wide {onclose}>
  <form id="mail" onsubmit={(e) => (e.preventDefault(), void go())}>
    {@render children?.()}
    <label class="mf"><span>{t("An", "To")}</span><input type="email" bind:value={to} placeholder="name@firma.de" required /></label>
    {#if partner && !mail.to}<Contacts {partner} first picked={to} pick={(x) => (to = x)} />{/if}
    <label class="mf"><span>{t("Betreff", "Subject")}</span><input bind:value={subject} required /></label>
    <textarea aria-label={t("Text der Mail", "The mail's text")} bind:value={text}></textarea>
    <div class="files">{#each files as f (f)}<span class="tag"><Icon name="clip" size={12} />{f}</span>{/each}</div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}
    <button class="b p l" form="mail" disabled={doing.now}><Icon name="mail" size={14} />{doing.now ? t("Geht raus …", "Sending …") : yes}</button>
    <button class="b l" onclick={onclose}>{t("Noch nicht", "Not yet")}</button>
    <span class="hint">{t("Die Mail geht damit sofort raus.", "The mail goes out at once.")} {hint}</span>
  {/snippet}
</Sheet>

<style>
  form {
    display: grid;
    gap: 2px;
  }
  .mf {
    display: grid;
    grid-template-columns: 64px minmax(0, 1fr);
    align-items: center;
    border-bottom: 1px solid var(--edge);
  }
  .mf span {
    color: var(--mute);
  }
  .mf input {
    height: 44px;
    border: 0;
    background: none;
    outline: 0;
  }
  .mf:focus-within {
    border-color: var(--ink);
  }
  textarea {
    min-height: 220px;
    padding: 16px 0;
    border: 0;
    border-bottom: 1px solid var(--edge);
    background: none;
    outline: 0;
    resize: none;
    line-height: 1.55;
    field-sizing: content;
  }
  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    padding-bottom: 8px;
  }
  .hint {
    color: var(--mute);
    font-size: var(--t-cap);
  }
</style>
