import { readFileSync } from "node:fs";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The admin app, and the homepage's template (scripts/prerender.mjs fills it in). The download page has its own bundle:
// vite.download.config.ts.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  define: {
    __APP_VERSION__: JSON.stringify(readFileSync(path.resolve(import.meta.dirname, "../VERSION"), "utf8").trim()),
  },
  resolve: {
    alias: { "@": path.resolve(import.meta.dirname, "./src") },
  },
  build: {
    outDir: "dist/admin",
    emptyOutDir: true,
    // Every browser the app supports preloads modules by itself; the polyfill would be the homepage's only script.
    modulePreload: { polyfill: false },
    rollupOptions: { input: ["index.html", "home.html"] },
  },
  server: {
    // Keep the browser's Host: the API refuses mutations whose Origin differs.
    // /mcp and /.well-known: AI agents.
    proxy: Object.fromEntries(["/api", "/mcp", "/.well-known"].map((p) => [p, { target: "http://localhost:8080", changeOrigin: false }])),
  },
});
