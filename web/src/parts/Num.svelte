<script lang="ts" module>
  /** A number as people type it: 1.234,56 or 1234.56 or 12,5. */
  export function read(s: string): number | undefined {
    let x = s.replace(/[\s€%]/g, "");
    if (!x) return undefined;
    if (x.includes(",") && x.includes(".")) x = x.lastIndexOf(",") > x.lastIndexOf(".") ? x.replaceAll(".", "").replace(",", ".") : x.replaceAll(",", "");
    else if (x.includes(",")) x = x.replace(",", ".");
    else if (lang === "de" && /^-?\d{1,3}(\.\d{3})+$/.test(x)) x = x.replaceAll(".", "");
    const n = Number(x);
    return Number.isFinite(n) ? n : undefined;
  }
</script>

<script lang="ts">
  // A field for a number: shows it as money or a quantity, takes whatever is typed.
  import { lang } from "@cell/app";
  let { value, change, label, digits = 2, money = false, placeholder = "", late = false, class: cls = "", id, required = false }: { value: number | undefined; change: (n: number | undefined) => void; label: string; /** Digits behind the comma at most. */ digits?: number; /** Always with cents. */ money?: boolean; placeholder?: string; /** Counts once the field is left, not with every key: where it is saved right away. */ late?: boolean; class?: string; id?: string; required?: boolean } = $props();
  const f = $derived(new Intl.NumberFormat(lang === "de" ? "de-DE" : "en-GB", { minimumFractionDigits: money ? 2 : 0, maximumFractionDigits: digits }));
  let text = $state(""), on = $state(false), bad = $state(false);
  $effect(() => {
    const v = value;
    if (!on) (text = v == null ? "" : f.format(v)), (bad = false);
  });
  function typed() {
    const n = read(text);
    bad = !!text.trim() && n === undefined;
    if (!bad && !late) change(n);
  }
  function done() {
    on = false;
    const n = read(text);
    if (late && !bad && n !== (value ?? undefined)) change(n);
  }
</script>

<input
  {id}
  class="num {cls}"
  class:bad
  inputmode="decimal"
  autocomplete="off"
  aria-label={label}
  aria-invalid={bad}
  {placeholder}
  {required}
  bind:value={text}
  oninput={typed}
  onfocus={(e) => ((on = true), e.currentTarget.select())}
  onblur={done}
  onkeydown={(e) => late && e.key === "Enter" && e.currentTarget.blur()}
/>

<style>
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
</style>
