<script lang="ts">
  // One field to tell something in: typed, or spoken on the way to the car.
  import Icon from "@cell/ui/Icon.svelte";
  import { untrack } from "svelte";
  import { here } from "./me.svelte.ts";
  import { tell, wrong } from "./say.svelte.ts";
  import { canSpeak, listen, typed, type Listening, type Tape } from "./voice.ts";
  import { t } from "./words.ts";

  let { label, value, set, hint = "", focus = false, quiet = false, kind, onenter, tapes = [], keep }: { label: string; value: string; set: (said: string) => void; hint?: string; focus?: boolean; /** The label is only for those who hear it: what is asked stands right above. */ quiet?: boolean; /** The kind of thing it is about, where that is not what the page shows: person, company. */ kind?: string; /** Enter says that it is told; without it, it begins a new line. */ onenter?: () => void; /** What was spoken where nobody could write it down, and where it goes. */ tapes?: Tape[]; keep?: (tapes: Tape[]) => void } = $props();
  let ear = $state.raw<Listening>(), writing = $state(false), level = $state(0), field = $state<HTMLTextAreaElement>();
  const speech = $derived(canSpeak && !!here.me?.speech);
  $effect(() => {
    if (focus) field?.focus({ preventScroll: true });
  });
  $effect(() => {
    if (!ear) return;
    const now = ear;
    let raf = requestAnimationFrame(function step() {
      level = now.level();
      raf = requestAnimationFrame(step);
    });
    return () => cancelAnimationFrame(raf);
  });
  async function speak() {
    try {
      if (!ear) return void (ear = await listen(kind));
      const now = ear;
      ear = undefined;
      writing = true;
      const said = (await now.stop(keep && ((x) => keep([...tapes, x])))).trim();
      if (said) set([value.trim(), said].filter(Boolean).join(" "));
      if (typed()) field?.focus(); // on a phone the keyboard would cover what was just said
    } catch (e) {
      wrong(e);
    } finally {
      writing = false;
    }
  }
  $effect(() => () => untrack(() => ear)?.cancel());
  const drop = (x: Tape) => {
    const all = tapes;
    keep?.(all.filter((y) => y.id !== x.id));
    tell(t("Die Aufnahme ist weg.", "The recording is gone."), { button: { label: t("Zurückholen", "Bring it back"), press: () => keep?.(all) } });
  };
</script>

<div class="field">
  {#if !quiet}<span aria-hidden="true">{label}</span>{/if}
  <div class="tell" class:ear>
    <textarea bind:this={field} aria-label={label} {value} rows="2" placeholder={ear ? t("Ich höre zu …", "I am listening …") : writing ? t("Ich schreibe es auf …", "I am writing it down …") : hint} oninput={(e) => set(e.currentTarget.value)} onkeydown={(e) => onenter && e.key === "Enter" && !e.shiftKey && !e.isComposing && (e.preventDefault(), onenter())} enterkeyhint={onenter ? "go" : undefined} data-first={focus && typed() ? "" : undefined}></textarea>
    {#if speech}<button type="button" class="b round" class:p={ear} disabled={writing} aria-pressed={!!ear} aria-label={ear ? t("Fertig gesprochen", "Done speaking") : t(`Sprechen: ${label}`, `Speak: ${label}`)} title={ear ? t("Fertig gesprochen", "Done speaking") : t("Sprechen", "Speak")} style:--v={level} onclick={speak}><Icon name={ear ? "check" : "mic"} size={18} /></button>{/if}
  </div>
  {#if tapes.length}
    <div class="tapes">
      {#each tapes as x (x.id)}<span class="tag"><Icon name="mic" size={12} />{t(`Aufnahme, ${x.seconds} Sekunden`, `Recording, ${x.seconds} seconds`)}<button type="button" aria-label={t("Aufnahme entfernen", "Remove the recording")} onclick={() => drop(x)}><Icon name="x" size={12} /></button></span>{/each}
      <small>{t("Ich schreibe sie auf, sobald du Netz hast.", "I write it down as soon as you have a connection.")}</small>
    </div>
  {/if}
</div>

<style>
  .tapes {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  .tapes .tag {
    padding-right: 0;
  }
  .tapes button {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
  }
  small {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .tell {
    position: relative;
  }
  .tell textarea {
    display: block;
    min-height: 76px;
    padding-right: 60px;
  }
  .tell button {
    position: absolute;
    right: 8px;
    bottom: 8px;
    width: 44px;
    height: 44px;
  }
  .ear button {
    box-shadow: 0 0 0 calc(2px + var(--v) * 14px) color-mix(in oklch, var(--g1) 45%, transparent);
  }
</style>
