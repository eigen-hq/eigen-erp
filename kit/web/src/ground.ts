/** What a logo stands on: its own ground to the edge, or a plate it shows up on. */
export function ground(i: HTMLImageElement): { full: boolean; plate: string } {
  const n = 24, c = new OffscreenCanvas(n, n).getContext("2d", { willReadFrequently: true });
  if (!c) return { full: false, plate: "#fff" };
  c.drawImage(i, 0, 0, n, n);
  const p = c.getImageData(0, 0, n, n).data, edge = [0, 0, 0, 0];
  let ink = 0, light = 0;
  for (let y = 0; y < n; y++)
    for (let x = 0; x < n; x++) {
      const [r, g, b, a] = p.subarray((y * n + x) * 4) as unknown as [number, number, number, number];
      if (a > 40) ink++, (light += (0.21 * r + 0.72 * g + 0.07 * b) / 255);
      if ((!x || !y || x === n - 1 || y === n - 1) && a > 220) edge[0]! += r, edge[1]! += g, edge[2]! += b, edge[3]!++;
    }
  const [r, g, b, of] = edge as [number, number, number, number];
  if (of > 2.4 * n) return { full: true, plate: `rgb(${r / of} ${g / of} ${b / of})` }; // rounded corners take its colour
  return { full: false, plate: ink && light / ink > 0.86 ? "#1d1e21" : "#fff" };
}
