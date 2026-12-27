<script lang="ts">
  // A month as a folder: papers look out of it, and it is closed once the
  // tax advisor has it.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
  let { name, papers, state, missing = 0, late = 0, big = false }: { name: string; papers: number; state: string; missing?: number; late?: number; big?: boolean } = $props();
  const sheets = $derived(Math.min(5, Math.ceil(papers / 3)));
  const says = $derived(state === "handed" && late ? t("etwas kam nach", "something came later") : state === "handed" ? t("übergeben", "handed over") : state === "ready" ? t("vollständig", "complete") : state === "running" ? t("läuft noch", "still running") : missing ? t(missing === 1 ? "eine Sache fehlt" : `${missing} Sachen fehlen`, missing === 1 ? "one thing is missing" : `${missing} things are missing`) : t("es fehlt etwas", "something is missing"));
</script>

<div class="f {state}" class:big>
  <div class="back"></div>
  {#each { length: sheets } as _, i (i)}<div class="sheet" style:--i={i} style:--n={sheets}></div>{/each}
  <div class="front">
    <b>{name}</b>
    <span>{#if (state === "handed" && !late) || state === "ready"}<Icon name="check" size={12} />{:else if state === "gaps"}<i class="dot warn"></i>{/if}{says}</span>
  </div>
</div>

<style>
  .f {
    --c: light-dark(oklch(0.9 0.028 85), oklch(0.36 0.02 85));
    --d: light-dark(oklch(0.85 0.036 85), oklch(0.3 0.02 85));
    position: relative;
    aspect-ratio: 4 / 3;
    perspective: 700px;
    text-align: left;
  }
  .back {
    position: absolute;
    inset: 12% 0 0;
    border-radius: 4px 12px 10px 10px;
    background: var(--d);
  }
  .back::before {
    content: "";
    position: absolute;
    bottom: calc(100% - 1px);
    left: 0;
    width: 42%;
    height: 12px;
    border-radius: 8px 12px 0 0;
    background: var(--d);
  }
  .sheet {
    position: absolute;
    inset: calc(5% + var(--i) * 3%) 7% 20%;
    border-radius: 3px;
    background: light-dark(#fff, #e9e8e5);
    box-shadow: 0 0 0 1px #17181c12;
    rotate: calc((var(--i) - (var(--n) - 1) / 2) * 0.9deg);
    transition: translate var(--d3) var(--ease);
  }
  .front {
    position: absolute;
    inset: 34% 0 0;
    display: grid;
    align-content: end;
    gap: 2px;
    padding: 14px 16px;
    border-radius: 10px;
    background: linear-gradient(light-dark(#ffffff66, #ffffff0f), transparent 60%), var(--c);
    color: light-dark(#2b2721, #f3efe8);
    box-shadow: 0 -1px 0 light-dark(#ffffff99, #ffffff14);
    transform-origin: bottom;
    transition: transform var(--d3) var(--ease);
  }
  .front b {
    font-size: var(--t-lead);
    letter-spacing: var(--tr-s);
  }
  .front span {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    opacity: 0.8;
  }
  .handed .sheet {
    display: none;
  }
  .handed {
    --c: light-dark(oklch(0.93 0.012 85), oklch(0.3 0.008 85));
    --d: light-dark(oklch(0.89 0.016 85), oklch(0.26 0.008 85));
  }
  .running .front {
    transform: rotateX(-14deg);
  }
  :global(a:hover) > .f .front {
    transform: rotateX(-18deg);
  }
  :global(a:hover) > .f .sheet {
    translate: 0 -5%;
  }
  .big .front b {
    font-size: var(--t-title);
  }
</style>
