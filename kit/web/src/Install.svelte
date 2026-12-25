<script lang="ts">
  // In the settings: how the app gets onto the home screen, and what that is
  // good for. Nothing where it is there already or the browser cannot do it.
  import Icon from "@cell/ui/Icon.svelte";
  import { here } from "./me.svelte.ts";
  import { install, there } from "./install.svelte.ts";
  import { t } from "./words.ts";

  const name = $derived(here.me?.title ?? "");
  const add = async () => {
    const offer = install.offer!;
    install.offer = undefined; // it counts once
    await offer.prompt();
  };
  /** It has the page to itself, whose headline says it already. */
  let { alone = false }: { alone?: boolean } = $props();
</script>

{#if !there && (install.offer || install.phone)}
  <section class="card" id="install">
    <h2 class={alone ? "vh" : "ct"}><Icon name="phone" />{install.phone ? t("Auf deinem Startbildschirm", "On your home screen") : t("Als eigenes Programm", "As a program of its own")}</h2>
    <p class="t2">{install.phone ? t(`Dann ist ${name} einen Tipp entfernt und geht auch ohne Netz auf.`, `Then ${name} is one tap away and opens without a connection too.`) : t(`Dann hat ${name} ein eigenes Fenster und geht auch ohne Netz auf.`, `Then ${name} has a window of its own and opens without a connection too.`)}</p>
    {#if install.offer}
      <button class="b p" onclick={add}>{install.phone ? t("Zum Startbildschirm hinzufügen", "Add to the home screen") : t("Hinzufügen", "Add it")}</button>
    {:else}
      <ol>
        {#if install.phone === "apple"}
          <li>{t("Tippe im Browser auf Teilen, das Quadrat mit dem Pfeil nach oben.", "Tap Share in the browser, the square with the arrow pointing up.")}</li>
          <li>{t("Wähle „Zum Home-Bildschirm“.", "Choose “Add to Home Screen”.")}</li>
        {:else}
          <li>{t("Öffne das Menü deines Browsers.", "Open the menu of your browser.")}</li>
          <li>{t("Wähle „Zum Startbildschirm hinzufügen“.", "Choose “Add to Home screen”.")}</li>
        {/if}
      </ol>
    {/if}
  </section>
{/if}

<style>
  p {
    max-width: 60ch;
    margin-bottom: 14px;
  }
  ol {
    display: grid;
    gap: 10px;
    counter-reset: step;
  }
  li {
    display: flex;
    gap: 12px;
    line-height: 24px;
    counter-increment: step;
  }
  li::before {
    content: counter(step);
    flex: none;
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--field);
    font-size: var(--t-cap);
    font-weight: 600;
  }
</style>
