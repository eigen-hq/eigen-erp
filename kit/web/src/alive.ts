// What makes every page feel alive, as in the console: a card rises and plays
// its pictures once it is in sight, and light follows the pointer over it.
// The person's liveliness and the system's reduced motion turn it off.
import { theme } from "@cell/ui/theme";

const still = matchMedia("(prefers-reduced-motion: reduce)");
export const moves = () => theme.level > 0 && !still.matches;

const CARD = ".card, .play";
export function alive(root: HTMLElement) {
  const sight = new IntersectionObserver((seen) => {
    for (const e of seen) {
      if (!e.isIntersecting) continue;
      (e.target as HTMLElement).dataset.seen = "";
      sight.unobserve(e.target);
    }
  });
  const find = (n: Element) => {
    if (n.matches(CARD)) sight.observe(n);
    for (const c of n.querySelectorAll(CARD)) sight.observe(c);
  };
  find(root);
  const grown = new MutationObserver((ms) => ms.forEach((m) => m.addedNodes.forEach((n) => n instanceof Element && find(n))));
  grown.observe(root, { childList: true, subtree: true });
  const light = (e: PointerEvent) => {
    if (e.pointerType === "touch" || theme.level === 0) return;
    const card = (e.target as Element).closest<HTMLElement>(".card");
    if (!card) return;
    const r = card.getBoundingClientRect(), g = root.getBoundingClientRect();
    card.style.setProperty("--mx", `${Math.round(e.clientX - r.left)}px`);
    card.style.setProperty("--my", `${Math.round(e.clientY - r.top)}px`);
    card.style.setProperty("--gp", theme.cool((e.clientX - g.left) / (g.width || 1)).soft);
  };
  root.addEventListener("pointermove", light, { passive: true });
  return { destroy: () => (sight.disconnect(), grown.disconnect(), root.removeEventListener("pointermove", light)) };
}
