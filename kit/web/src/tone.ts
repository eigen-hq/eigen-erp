// The console next door keeps the tone a person chose in a cookie for the
// whole cell. Who opens this app for the first time gets it in that tone.
// Imported before the theme, which reads what is stored here.
try {
  const tone = /(?:^|; )cell_tone=(dark|light|system)/.exec(document.cookie)?.[1];
  if (tone && !localStorage.getItem("cell.look")) localStorage.setItem("cell.look", JSON.stringify({ knobs: null, mode: tone }));
} catch {
  // A browser that keeps nothing shows the default.
}
export {};
