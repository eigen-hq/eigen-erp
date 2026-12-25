/** Svelte action: what takes the place of the button that asked for it has the keyboard, once the menu that was in is closed. */
export function begin(el: HTMLElement) {
  setTimeout(() => (el.matches("input, button") ? el : el.querySelector<HTMLElement>("input, button"))?.focus({ preventScroll: true }), 50);
}
/** Svelte action: what just went wrong comes into sight and has the keyboard, wherever the button for it was. */
export function shown(el: HTMLElement) {
  el.scrollIntoView({ block: "nearest" });
  el.focus({ preventScroll: true });
}
