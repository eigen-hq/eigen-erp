<script lang="ts">
  // On or off, with what it means beside it.
  let { on, change, label, hint = "", disabled = false }: { on: boolean; change: (on: boolean) => void; label: string; hint?: string; disabled?: boolean } = $props();
  const id = $props.id();
</script>

<div class="line">
  <label for={id}>{label}{#if hint}<small>{hint}</small>{/if}</label>
  <button type="button" class="sw" {id} role="switch" aria-checked={on} aria-label={label} {disabled} onclick={() => change(!on)}></button>
</div>

<style>
  .line {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 20px;
    min-height: 44px;
    padding: 5px 0;
  }
  label {
    cursor: pointer;
  }
  small {
    display: block;
    max-width: 62ch;
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
</style>
