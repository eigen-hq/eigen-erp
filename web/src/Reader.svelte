<script lang="ts">
  // The books for who may look at them and change nothing, such as the tax advisor: the months first, that is
  // what they come for, and all the rest as it is, without a pen.
  import { lazy, pages, t, type Me } from "@cell/app";
  import Frame from "@cell/app/Frame.svelte";
  import Pages from "@cell/app/Pages.svelte";
  import { areas, books, find, on, tabs } from "./books.ts";
  import { name } from "./brand.ts";
  import { monthOf } from "./lib.ts";
  import Months from "./pages/Months.svelte";

  let { me }: { me: Me } = $props();
  pages({ "/": Months, ...books, "/settings*": lazy(() => import("./pages/You.svelte")) });
  const months = { ...areas.find((a) => a.href === "/months")!, href: "/" };
  const all = [months, ...areas.filter((a) => a.href !== "/months")];
  const last = new Date();
  last.setMonth(last.getMonth() - 1, 1);
  const ideas = [
    t(`Was fehlt im ${monthOf(last)} noch?`, `What is still missing in ${monthOf(last)}?`),
    t("Wie hoch ist die Umsatzsteuer für dieses Quartal?", "How much is the VAT of this quarter?"),
    t("Welche Rechnungen sind noch offen?", "Which invoices are still open?"),
  ];
</script>

<Frame title={name} areas={all} tabs={tabs()} on={(a) => on(a) || (a === months && on({ href: "/months" }))} {me} {ideas} {find}>
  <Pages {me} />
</Frame>
