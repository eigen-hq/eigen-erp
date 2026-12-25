// The page works without this. It only spares a step: the sum follows the ticks, the button stays in
// reach on a long paper, and what a banking app wants can be copied with one tap.
const form = document.getElementById("yes"), say = document.getElementById("say");
let turn = 0;
const sum = async () => {
  const mine = ++turn, q = new URLSearchParams(new FormData(form));
  q.delete("do");
  const r = await fetch(location.pathname + "/sum?" + q);
  if (!r.ok || mine !== turn) return;
  const { sums, total, notes } = await r.json();
  document.querySelector("[data-sums]").replaceChildren(
    ...sums.map((s) => {
      const tr = document.createElement("tr");
      for (const x of [s.label, s.value]) tr.appendChild(document.createElement("td")).textContent = x;
      return tr;
    }),
  );
  document.querySelector("[data-notes]").replaceChildren(
    ...(notes ?? []).map((n) => Object.assign(document.createElement("p"), { className: "note", textContent: n })),
  );
  for (const el of document.querySelectorAll("[data-total]")) el.textContent = total.value;
  say.textContent = total.label + " " + total.value;
};
if (form) {
  document.addEventListener("change", (e) => e.target.name === "with" && sum().catch(() => {}));
  if (document.querySelector("[name=with]:checked")) sum().catch(() => {});
  const bar = document.querySelector(".bar");
  new IntersectionObserver(([e]) => bar.classList.toggle("on", !e.isIntersecting)).observe(document.querySelector(".now .go"));
}
if (navigator.clipboard)
  for (const b of document.querySelectorAll("[data-copy]")) {
    b.hidden = false;
    b.addEventListener("click", async () => {
      await navigator.clipboard.writeText(b.dataset.copy);
      b.classList.add("done");
      say.textContent = document.documentElement.lang === "de" ? "Kopiert" : "Copied";
      setTimeout(() => (b.classList.remove("done"), (say.textContent = "")), 1600);
    });
  }
