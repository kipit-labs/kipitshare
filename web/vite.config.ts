import { readFileSync } from "node:fs";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The admin app. The download page has its own bundle: vite.download.config.ts.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  define: {
    __APP_VERSION__: JSON.stringify(readFileSync(path.resolve(import.meta.dirname, "../VERSION"), "utf8").trim()),
  },
  resolve: {
    alias: { "@": path.resolve(import.meta.dirname, "./src") },
  },
  build: { outDir: "dist/admin", emptyOutDir: true },
  server: {
    // Keep the browser's Host: the API refuses mutations whose Origin differs.
    proxy: { "/api": { target: "http://localhost:8080", changeOrigin: false } },
  },
});
