import { copyFileSync } from "node:fs";
import path from "node:path";
import { defineConfig, mergeConfig } from "vite";

import page from "./vite.download.config";

const pages = path.resolve(import.meta.dirname, "pages");

// The download page in the demo, after the demo itself (vite.demo.config.ts). It is the website's 404 page too: what a
// demo's link opens in a browser without the demo.
export default mergeConfig(
  page,
  defineConfig({
    base: "/kipitshare/demo/d/",
    build: { outDir: "../pages/demo/d" },
    plugins: [{ name: "404", closeBundle: () => copyFileSync(path.join(pages, "demo/d/index.html"), path.join(pages, "404.html")) }],
  }),
);
