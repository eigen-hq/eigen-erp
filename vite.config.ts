import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

// The page is built into dist, which the program carries inside itself.
// `npm run dev` shows it with live reload in front of `go run . demo`.
const app = { target: "http://localhost:8080", changeOrigin: false };
export default defineConfig({
  root: "web",
  plugins: [svelte()],
  // The page's own policy allows fonts and pictures only from itself: no data: addresses.
  build: { outDir: "../dist", emptyOutDir: false, assetsInlineLimit: 0 },
  resolve: { preserveSymlinks: false },
  server: { fs: { allow: [".."] }, port: 5230, strictPort: true, proxy: { "/api": app, "/auth": app } },
});
