import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The download page, served under /d/ on the public listener: its own small bundle, nothing of the admin app's.
export default defineConfig({
  root: "download",
  base: "/d/",
  plugins: [react(), tailwindcss()],
  build: { outDir: "../dist/download", emptyOutDir: true },
  server: { port: 5174 },
});
