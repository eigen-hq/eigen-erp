<script lang="ts">
  // Text one types where it stands. While someone writes, nothing that
  // arrives from the server moves their words.
  let { value, change, label, placeholder = "", class: cls = "", enter }: { value: string | undefined; change: (s: string) => void; label: string; placeholder?: string; class?: string; /** Enter does this instead of a new line. */ enter?: () => void } = $props();
  let text = $state(""), on = $state(false);
  $effect(() => {
    const v = value ?? "";
    if (!on) text = v;
  });
</script>

<textarea class={cls} rows="1" aria-label={label} {placeholder} bind:value={text} oninput={() => change(text)} onfocus={() => (on = true)} onblur={() => (on = false)} onkeydown={(e) => enter && e.key === "Enter" && !e.shiftKey && !e.isComposing && (e.preventDefault(), enter())}></textarea>

<style>
  textarea {
    display: block;
    width: 100%;
    resize: none;
    overflow: hidden;
    field-sizing: content;
    line-height: inherit;
  }
</style>
