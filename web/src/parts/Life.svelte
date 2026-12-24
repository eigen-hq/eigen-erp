<script lang="ts" module>
  export type Step = { label: string; sub?: string; state: "done" | "now" | "warn" | "next" };
</script>

<script lang="ts">
  // The way a paper goes, as a line one follows with the eye.
  import Icon from "@cell/ui/Icon.svelte";
  let { steps }: { steps: Step[] } = $props();
</script>

<ol class="play">
  {#each steps as s, i (i)}
    <li class={s.state} aria-current={s.state === "now" || s.state === "warn" ? "step" : undefined} style:--i={i}>
      <i>{#if s.state === "done"}<Icon name="check" size={12} />{/if}</i>
      <span>{s.label}{#if s.sub}<small>{s.sub}</small>{/if}</span>
    </li>
  {/each}
</ol>

<style>
  ol {
    display: grid;
    gap: 0;
  }
  li {
    position: relative;
    display: grid;
    grid-template-columns: 22px 1fr;
    gap: 12px;
    min-height: 44px;
    color: var(--mute);
  }
  li:last-child {
    min-height: 0;
  }
  li:not(:last-child)::before {
    content: "";
    position: absolute;
    top: 24px;
    bottom: -2px;
    left: 10px;
    width: 2px;
    border-radius: 2px;
    background: var(--field);
  }
  li.done:not(:last-child)::before {
    background: var(--ok);
    transform-origin: top;
    animation: growy 0.4s var(--ease) backwards;
    animation-delay: calc(var(--i) * 140ms);
  }
  i {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--field);
    color: var(--white);
  }
  .done i {
    background: var(--ok);
    animation: pop 0.35s var(--ease) backwards;
    animation-delay: calc(var(--i) * 140ms);
  }
  .now i,
  .warn i {
    background: none;
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .now i::after,
  .warn i::after {
    content: "";
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ink);
  }
  .warn i {
    box-shadow: inset 0 0 0 2px var(--warn);
  }
  .warn i::after {
    background: var(--warn);
  }
  .done,
  .now,
  .warn {
    color: var(--ink);
  }
  span {
    padding-top: 1px;
    font-weight: 500;
  }
  small {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
    font-weight: 400;
  }
</style>
