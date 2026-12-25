<script lang="ts">
  // Under a list: how many there are, and the same ones as a table to download.
  import { Doing, download, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import type { In } from "../lib.ts";
  let { count, ask, none = false, more = false }: { count: string; ask: In<"exportList">; none?: boolean; more?: boolean } = $props();
  const doing = new Doing();
</script>

<div class="end">
  <span class="mute">{more ? t(`Die neuesten: ${count}. Ältere zeigt die Suche, in Excel stehen alle.`, `The newest: ${count}. The search shows older ones, Excel has all of them.`) : count}</span>
  {#if !none}<button class="lk" disabled={doing.now} onclick={() => doing.do(() => download("exportList", ask))}>{t("Als Excel herunterladen", "Download as Excel")}</button>{/if}
</div>
{#if doing.fault}<Fault fault={doing.fault} small />{/if}

<style>
  .end {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 4px 20px;
    margin-top: 12px;
    font-size: var(--t-sm);
  }
</style>
