// What the browser's tab says: the page one is on, then the app. The frame
// knows the names of its areas; a page that shows one thing says its name.
let own = $state<string>();
export const named = () => own;

/** In a page's component: titled(() => company?.name). */
export function titled(name: () => string | undefined) {
  $effect(() => {
    own = name();
    return () => (own = undefined);
  });
}
