// How the app gets onto a home screen. The browser offers it once, early, so
// this listens from the start.
import { theme } from "@cell/ui/theme";

type Offer = Event & { prompt(): Promise<{ outcome: "accepted" | "dismissed" }> };

const touch = navigator.maxTouchPoints > 1;
const phone = /iPhone|iPad/.test(navigator.userAgent) || (/Macintosh/.test(navigator.userAgent) && touch) ? "apple" : /Android/.test(navigator.userAgent) ? "android" : undefined;
/** Opened from the home screen, so there is nothing to say. */
export const there = matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true;

export const install = $state<{ offer?: Offer; phone?: "apple" | "android" }>({ phone });
addEventListener("beforeinstallprompt", (e) => {
  e.preventDefault();
  install.offer = e as Offer;
});
addEventListener("appinstalled", () => (install.offer = undefined));
// What the phone shows while the app opens is as light or dark as the page.
if (!theme.dark) document.querySelector("link[rel=manifest]")?.setAttribute("href", "/manifest.webmanifest?tone=paper");
