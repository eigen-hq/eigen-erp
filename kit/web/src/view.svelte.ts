// A file opened over the page. view(file) works from anywhere in an app; what
// shows it is View.svelte, once in the frame.
import { above } from "./router.svelte.ts";

export type Seen = { id: number; name: string; mime?: string; size?: number };
export const viewer = $state<{ files: Seen[]; at: number }>({ files: [], at: 0 });

let back: (() => void) | undefined;

/** Shows a file over the page. others are the files it came with, in their order: one goes on to them from there. */
export function view(file: Seen, others: Seen[] = []) {
  viewer.files = others.some((x) => x.id === file.id) ? others : [file, ...others];
  viewer.at = viewer.files.findIndex((x) => x.id === file.id);
  back ??= above(() => ((viewer.files = []), (back = undefined)));
}
export const close = () => back?.();
