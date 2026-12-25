<script lang="ts">
  // How the page looks to this person: light or dark, lively or still, and its language.
  import { theme, type Mode } from "@cell/ui/theme";
  import { letters } from "./letters.svelte.ts";
  import { lang, speak, spoke, t } from "./words.ts";
  /** What single letters do in this app, beside the kit's own. */
  let { keys = t("/ führt in die Zeile für Fragen", "/ leads to the line for questions") }: { keys?: string } = $props();
  const modes: [Mode, string][] = [["light", t("Hell", "Light")], ["dark", t("Dunkel", "Dark")], ["system", t("Wie der Computer", "Like the computer")]];
  const levels: [number, string][] = [[0, t("Ruhig", "Calm")], [1, t("Lebendig", "Lively")], [2, t("Kräftig", "Vivid")]];
  // After another language the keyboard is back at the choice.
  const back = (node: HTMLElement) => void (spoke() && node.querySelector<HTMLElement>("[aria-checked=true]")?.focus());
</script>

<div class="l">
  <div><span>{t("Ton", "Tone")}</span><div class="seg" role="radiogroup" aria-label={t("Ton", "Tone")}>{#each modes as [m, l] (m)}<button role="radio" aria-checked={theme.mode === m} onclick={() => theme.setMode(m)}>{l}</button>{/each}</div></div>
  <div><span>{t("Bewegung", "Motion")}</span><div class="seg" role="radiogroup" aria-label={t("Bewegung", "Motion")}>{#each levels as [n, l] (n)}<button role="radio" aria-checked={theme.level === n} onclick={() => theme.setLevel(n)}>{l}</button>{/each}</div></div>
  <div><span>{t("Sprache", "Language")}</span><div class="seg" role="radiogroup" aria-label={t("Sprache", "Language")} use:back><button role="radio" aria-checked={lang === "de"} onclick={() => speak("de")}>Deutsch</button><button role="radio" aria-checked={lang === "en"} onclick={() => speak("en")}>English</button></div></div>
  <div class="keys"><span>{t("Tasten ohne Strg", "Keys without Ctrl")}<small>{keys}</small></span><div class="seg" role="radiogroup" aria-label={t("Tasten ohne Strg", "Keys without Ctrl")}>{#each [[true, t("An", "On")], [false, t("Aus", "Off")]] as const as [on, l] (on)}<button role="radio" aria-checked={letters.on === on} onclick={() => letters.set(on)}>{l}</button>{/each}</div></div>
</div>

<style>
  .l {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  .l > div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
  }
  span {
    font-weight: 500;
  }
  small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 400;
  }
  /* Nothing to press letters on. */
  @media (pointer: coarse) {
    .keys {
      display: none !important;
    }
  }
</style>
