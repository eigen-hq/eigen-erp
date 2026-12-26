<script lang="ts">
  // Drop it here, or pick it, or take a photo. The rest goes by itself.
  import { Doing, go, t, tell, upload } from "@cell/app";
  import { onMount } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { handIn, readable } from "../hand.ts";
  let { title, text = "", project, slim = false, file, give }: { title: string; text?: string; project?: number; slim?: boolean; /** One that is uploaded already, such as in the line below. */ file?: number; /** Takes them in some other way, and answers what to say about it. */ give?: (files: number[]) => Promise<string | undefined> } = $props();
  let over = $state(false), pick = $state<HTMLInputElement>(), now = $state(0);
  const doing = new Doing();
  const take = (list: FileList | null | undefined) => takeIn([...(list ?? [])]);
  const takeIn = (files: (File | number)[]) =>
    doing.do(async () => {
      if (!files.length) return;
      now = files.length;
      try {
        const ids = await Promise.all(files.map(async (f) => (typeof f === "number" ? f : (await upload(f)).id)));
        if (give) {
          const says = await give(ids);
          if (says) tell(says);
          return;
        }
        await handIn(ids, project);
      } finally {
        now = 0;
        if (pick) pick.value = "";
      }
    });
  onMount(() => void (file && takeIn([file]).then(() => go(location.pathname, true))));
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="drop"
  class:over
  class:slim
  ondragenter={(e) => e.dataTransfer?.types.includes("Files") && (over = true)}
  ondragleave={(e) => !(e.currentTarget as Node).contains(e.relatedTarget as Node) && (over = false)}
  ondragover={(e) => e.preventDefault()}
  ondrop={(e) => {
    e.preventDefault();
    e.stopPropagation();
    over = false;
    // The line's own welcome for files closes with the drag.
    dispatchEvent(new DragEvent("dragleave"));
    void take(e.dataTransfer?.files);
  }}
>
  <button onclick={() => pick?.click()} disabled={doing.now}>
    {#if now}<Mascot mood="think" size={slim ? 36 : 48} />{:else}<span class="ic"><Icon name="clip" size={slim ? 18 : 22} /></span>{/if}
    <span><b>{now ? t(now === 1 ? "Ich sehe es mir an …" : `Ich sehe mir ${now} Dateien an …`, now === 1 ? "Having a look …" : `Looking at ${now} files …`) : title}</b>{#if text && !now}<small>{text}</small>{/if}</span>
  </button>
  <input bind:this={pick} type="file" multiple accept={give ? "image/*,application/pdf,.xml" : readable} hidden onchange={(e) => take(e.currentTarget.files)} />
</div>

<style>
  .drop {
    border: 1.5px dashed var(--hl3);
    border-radius: var(--r-card);
    transition:
      background var(--d1) var(--ease),
      border-color var(--d1) var(--ease);
  }
  .drop:hover,
  .over {
    border-color: var(--ink);
    background: var(--tint-ink);
  }
  .over {
    border-style: solid;
  }
  button {
    display: flex;
    align-items: center;
    gap: 18px;
    width: 100%;
    padding: 28px;
    border: 0;
    border-radius: inherit;
    background: none;
    text-align: left;
  }
  .slim button {
    gap: 14px;
    padding: 14px 18px;
  }
  .ic {
    display: grid;
    place-items: center;
    flex: none;
    width: 48px;
    height: 48px;
    border-radius: 14px;
    background: var(--field);
  }
  .slim .ic {
    width: 36px;
    height: 36px;
    border-radius: 10px;
  }
  b {
    display: block;
    font-size: var(--t-lead);
  }
  .slim b {
    font-size: var(--t-body);
  }
  small {
    display: block;
    max-width: 60ch;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
</style>
