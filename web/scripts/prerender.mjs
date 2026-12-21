// Writes the homepages after the builds: dist/admin/home.html, the template Vite built, filled in for each of
// entry-server's pages. web/home.go serves them and fills in {{APP_URL}}.
import { readFile, rm, writeFile } from "node:fs/promises";

const { pages } = await import("../dist-ssr/entry-server.js");
const dist = new URL("../dist/admin/", import.meta.url);
const template = await readFile(new URL("home.html", dist), "utf8");

for (const { file, body, ...head } of pages()) {
  let html = template;
  for (const [key, text] of [...Object.entries(head).map(([k, v]) => [`{{${k}}}`, v]), ["<!--home-->", body]]) {
    if (!html.includes(key)) throw new Error(`home.html has no ${key}`);
    html = html.replaceAll(key, () => text);
  }
  await writeFile(new URL(file, dist), html);
}
await rm(new URL("home.html", dist));
await rm(new URL("../dist-ssr", import.meta.url), { recursive: true });
