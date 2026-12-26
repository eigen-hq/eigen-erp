<script lang="ts">
  // The paper about how papers are handled (Verfahrensdokumentation): it writes
  // itself, and says what the company has to settle on its own.
  import { data, Doing, fileURL, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, fullDay, may } from "../lib.ts";
  const read = data(() => api.getHowto(), ["howto", "setting", "account"]);
  const v = $derived(read.value), newest = $derived(v?.versions[0]);
  const doing = new Doing();
  const write = () => doing.do(async () => (await api.writeHowto(), read.again()), true);
  const news = (l: string[]) => (l.length ? t("Neu: ", "New: ") + l.join(", ") : t("Die erste Fassung", "The first version"));
</script>

<section class="card">
  <p class="ct"><Icon name="book" size={16} />{t("Wie ihr mit Belegen umgeht", "How you handle papers")}<span class="end mute">{t("Verfahrensdokumentation", "Verfahrensdokumentation")}</span></p>
  {#if read.fault && !v}<Fault fault={read.fault} again={read.again} small />
  {:else if !v}<div class="wait" style:height="120px"></div>
  {:else}
    <p class="t2 small">{v.means}</p>
    {#if newest}
      <div class="rows"><a class="row" href={fileURL(newest.file.id)} target="_blank" rel="noopener"><Icon name="files" size={16} /><span class="mid">{t(`Fassung ${newest.version} vom ${fullDay(newest.day)}`, `Version ${newest.version} of ${fullDay(newest.day)}`)}<small>{news(newest.changed)}</small></span><Icon name="arrow" size={14} /></a></div>
      {#if v.changed?.length}<p class="small">{t(`Seitdem ist anders: ${v.changed.join(", ")}. Morgen früh schreibe ich eine neue Fassung.`, `Different since then: ${v.changed.join(", ")}. Tomorrow morning I write a new version.`)}</p>{#if may.change}<div class="acts"><button class="b" disabled={doing.now} onclick={write}>{t("Jetzt gleich schreiben", "Write it now")}</button></div>{/if}{/if}
    {:else if !may.change}<p class="small">{t("Sie ist noch nicht geschrieben.", "It is not written yet.")}</p>
    {:else if v.missing}<div class="acts"><span class="small">{t("Dafür fehlen noch Name und Anschrift eurer Firma.", "Your company's name and address are still missing for it.")}</span><a class="b p" href="/settings/letter">{t("Eintragen", "Enter them")}</a></div>
    {:else}<div class="acts"><button class="b p" disabled={doing.now} onclick={write}>{doing.now ? t("Ich schreibe …", "Writing …") : t("Schreib sie auf", "Write it down")}</button></div>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    <details><summary>{t("Was ihr selbst regeln müsst", "What you have to settle yourselves")}</summary><ul>{#each v.yours as x (x.title)}<li><b>{x.title}</b><span class="t2">{x.text}</span></li>{/each}</ul></details>
    {#if v.versions.length > 1}<details><summary>{t("Ältere Fassungen", "Older versions")}</summary><div class="rows old">{#each v.versions.slice(1) as x (x.version)}<a class="row" href={fileURL(x.file.id)} target="_blank" rel="noopener"><span class="mid">{t(`Fassung ${x.version} vom ${fullDay(x.day)}`, `Version ${x.version} of ${fullDay(x.day)}`)}<small>{news(x.changed)}</small></span></a>{/each}</div></details>{/if}
  {/if}
</section>

<style>
  .card {
    display: grid;
    gap: 14px;
  }
  .ct {
    margin: 0;
  }
  .end {
    font-weight: 400;
  }
  .small {
    line-height: 1.55;
  }
  small {
    display: block;
    color: var(--mute);
  }
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  ul {
    display: grid;
    gap: 12px;
    margin-top: 12px;
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  li b {
    display: block;
    font-weight: 600;
  }
  .old {
    margin-top: 6px;
  }
  @container (max-width: 30rem) {
    .end {
      display: none;
    }
  }
</style>
