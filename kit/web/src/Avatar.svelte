<script lang="ts">
  // Someone or some company, by their letters: a person is round, a company
  // has corners. The shade comes from the name, so it is the same everywhere.
  import { initials } from "./words.ts";
  let { name, size = 32, company = false }: { name: string; size?: number; company?: boolean } = $props();
  const tone = $derived([...name].reduce((a, c) => (a * 31 + c.charCodeAt(0)) % 5, 7) * 4 + 10);
</script>

<span class="a" class:company style:--sz="{size}px" style:--tone="{tone}%" data-i={company ? initials(name)[0] : initials(name)} aria-hidden="true"></span>

<style>
  .a {
    flex: none;
    display: grid;
    place-items: center;
    width: var(--sz);
    height: var(--sz);
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) var(--tone), var(--surface));
    color: var(--ink);
    font-size: calc(var(--sz) * 0.36);
    font-weight: 600;
    letter-spacing: 0;
    line-height: 1;
  }
  .company {
    border-radius: 28%;
    font-size: calc(var(--sz) * 0.44);
  }
</style>
