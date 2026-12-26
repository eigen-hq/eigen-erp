<script lang="ts">
  // Bills that come by themselves: an address suppliers send them to. Set up
  // once, then one quiet line.
  import { data, Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import { holds, roomOf } from "@cell/ui/holds";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "../lib.ts";
  const read = data(() => api.getInbox());
  const v = $derived(read.value);
  let more = $state(false), typed = $state<string>();
  const name = $derived(typed ?? v?.name ?? "");
  const doing = new Doing();
  const open = () =>
    doing.do(async () => {
      read.set(await api.openInbox({ name }));
      more = false;
      typed = undefined;
      tell(t("Fertig. Gib die Adresse deinen Lieferanten, den Rest mache ich.", "Done. Give your suppliers the address, I do the rest."));
    }, true);
  const close = (address: string) => doing.do(async () => read.set(await api.closeInbox({ address })), true);
  const copy = async (a: string) => (await navigator.clipboard.writeText(a), tell(t("Kopiert.", "Copied.")));
</script>

{#if !v && !read.fault && roomOf("expenses/inbox", 0)}<div {@attach holds("expenses/inbox", false)}></div>
{:else if v && (v.addresses.length || v.can)}
  <section class="mailin" {@attach holds("expenses/inbox", true)} aria-label={t("Rechnungen per Mail", "Bills by mail")}>
    <span class="ic"><Icon name="mail" size={18} /></span>
    {#if v.addresses.length && !more}
      <p>{t("Rechnungen an", "Bills sent to")} {#each v.addresses as a, i (a)}{i ? ", " : ""}<button class="lk" title={t("Adresse kopieren", "Copy the address")} onclick={() => copy(a)}>{a}</button>{/each} {t("hole ich von selbst.", "I pick up by myself.")}</p>
      {#if v.can}<Menu label={t("Mehr zu den Adressen", "More about the addresses")} class="b q round" items={[{ label: t("Noch eine Adresse", "Another address"), press: () => void (more = true) }, "-", ...v.addresses.map((a) => ({ label: t(`${a} nicht mehr lesen`, `Stop reading ${a}`), hint: t("Das Postfach bleibt.", "The mailbox stays."), press: () => void close(a), bad: true }))]}><Icon name="dots" size={16} /></Menu>{/if}
    {:else}
      <form onsubmit={(e) => (e.preventDefault(), void open())}>
        <label for="inbox">{t("Rechnungen kommen auch von selbst, wenn Lieferanten sie hierher schicken:", "Bills also come by themselves when suppliers send them here:")}</label>
        <div class="set"><span class="ad"><input id="inbox" value={name} oninput={(e) => (typed = e.currentTarget.value)} autocapitalize="off" spellcheck="false" autocomplete="off" /><span>@{v.domain}</span></span><button class="b" disabled={doing.now || !name.trim()}>{t("Adresse einrichten", "Set up the address")}</button>{#if more}<button type="button" class="b q" onclick={() => (more = false)}>{t("Doch nicht", "Never mind")}</button>{/if}</div>
      </form>
    {/if}
  </section>
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
{/if}

<style>
  .mailin {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 4px 28px;
    color: var(--t2);
  }
  .ic {
    display: grid;
    flex: none;
    width: 48px;
    place-items: center;
    color: var(--mute);
  }
  p,
  form {
    flex: 1;
    min-width: 0;
  }
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 20px;
  }
  label {
    flex: 1 1 280px;
  }
  .set {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .ad {
    display: flex;
    align-items: center;
    height: 36px;
    padding: 0 14px;
    border-radius: 99px;
    background: var(--field);
    box-shadow: inset 0 0 0 1px var(--edge);
    color: var(--mute);
  }
  .ad:focus-within {
    outline: 2px solid var(--focus, currentColor);
  }
  .ad input {
    field-sizing: content;
    min-width: 4em;
    height: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    text-align: right;
    outline: 0;
  }
  @container (max-width: 40rem) {
    .mailin {
      padding: 4px 0;
      gap: 12px;
    }
    .ic {
      display: none;
    }
  }
</style>
