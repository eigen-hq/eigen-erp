<script lang="ts">
  // One thing as it is and as it would be.
  import { t } from "@cell/app";
  let { label, from, to }: { label: string; from: string; to: string } = $props();
</script>

<dl aria-label={label}>
  <dt>{label}</dt>
  {#if from}<dd class="old"><small>{t("Bisher", "So far")}</small>{from}</dd>{/if}
  <dd class="new"><small>{t("Neu", "New")}</small>{to}</dd>
</dl>

<style>
  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
    gap: 8px;
  }
  dt {
    grid-column: 1 / -1;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  dd {
    display: grid;
    gap: 4px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    overflow-wrap: anywhere;
    white-space: pre-line;
    font-variant-numeric: tabular-nums;
  }
  .old {
    color: var(--t2);
  }
  .new {
    font-weight: 600;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 400;
  }
</style>
