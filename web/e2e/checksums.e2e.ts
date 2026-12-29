import { createHash } from "node:crypto";
import type { Browser, Page } from "@playwright/test";

import { adminAPI, expect, offline, test, watch } from "./fixtures";

const sha256 = (b: Buffer) => createHash("sha256").update(b).digest("hex");

/** A recipient: a browser of their own, with no account, at the project's size, in locale. */
async function recipient(browser: Browser, baseURL: string | undefined, isMobile: boolean, errors: string[], locale: string): Promise<Page> {
  const context = await browser.newContext({ baseURL, isMobile, locale, viewport: isMobile ? { width: 390, height: 844 } : undefined });
  await offline(context);
  const page = await context.newPage();
  watch(page, errors);
  return page;
}

/** Uploads files and shares them, without a password: the link's path. */
async function share(baseURL: string | undefined, files: Record<string, Buffer>): Promise<string> {
  const api = await adminAPI(baseURL);
  const fileIds: string[] = [];
  for (const [name, data] of Object.entries(files)) {
    const res = await api.post(`/api/v1/files?name=${encodeURIComponent(name)}`, { data });
    expect(res.ok(), "upload").toBeTruthy();
    fileIds.push((await res.json()).id);
  }
  const res = await api.post("/api/v1/shares", { data: { fileIds, expiresIn: 86400 } });
  expect(res.ok(), "share").toBeTruthy();
  const { url } = await res.json();
  await api.dispose();
  return new URL(url).pathname;
}

// Just uploaded, the file has no checksum yet: the page says so, then shows it by itself, with how to check on each system.
test("the recipient of a file gets its checksum once it is ready", async ({ browser, baseURL, phone, errors }, info) => {
  test.setTimeout(60_000); // a file is hashed once it held still for 10 s
  const body = Buffer.from(`film ${info.project.name} ${info.repeatEachIndex} ${Date.now()}`);
  const link = await share(baseURL, { [`sum-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.mkv`]: body });

  const page = await recipient(browser, baseURL, phone, errors, "en-US");
  await page.goto(link);
  await expect(page.getByRole("button", { name: /^Download/ })).toBeVisible();
  await expect(page.getByText("Check that the file arrived whole")).toBeHidden();
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: /^Download/ }).click();
  await download;
  await page.getByText("Check that the file arrived whole").click();
  const sums = page.getByRole("list", { name: "Checksums" });
  await expect(sums).toContainText("Not ready yet");
  await expect(sums).toContainText(sha256(body), { timeout: 40_000 });
  await expect(sums).not.toContainText("Not ready yet");
  await expect(page.getByRole("term").filter({ hasText: /Windows|macOS|Linux/ })).toHaveText(["Windows (PowerShell)", "macOS (Terminal)", "Linux"]);
  await expect(page.getByRole("definition").filter({ hasText: /^(Get-FileHash|sha)/ })).toHaveText([
    "Get-FileHash -LiteralPath",
    "shasum -a 256",
    "sha256sum",
  ]);
  if (!phone) await page.context().grantPermissions(["clipboard-read", "clipboard-write"]); // WebKit knows neither
  await sums.getByRole("button", { name: "Copy the checksum" }).click();
  await expect(sums.getByRole("button", { name: "Copied" })).toBeVisible();
  if (!phone) expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(sha256(body));
  await page.context().close();
});

test("each file of a share has its checksum, in French", async ({ browser, baseURL, phone, errors }, info) => {
  test.setTimeout(60_000);
  const tag = `somme-${info.project.name}-${info.repeatEachIndex}-${Date.now()}`;
  const files = { [`${tag}-a.txt`]: Buffer.from(`a ${tag}`), [`${tag}-b.txt`]: Buffer.from(`b ${tag}`) };
  const page = await recipient(browser, baseURL, phone, errors, "fr-FR");
  await page.goto(await share(baseURL, files));
  await page.getByRole("button", { name: "Ouvrir" }).click();
  await page.getByText("Vérifier que le fichier est arrivé entier").click();
  const sums = page.getByRole("list", { name: "Sommes de contrôle" });
  await expect(sums).toContainText("Pas encore prête");
  for (const [name, body] of Object.entries(files)) {
    const item = sums.getByRole("listitem").filter({ hasText: name });
    await expect(item).toContainText(sha256(body), { timeout: 40_000 });
    await expect(item.getByRole("button", { name: `Copier la somme de contrôle (${name})` })).toBeVisible();
  }
  await expect(page.getByText("ouvrez d'abord le .tar")).toBeVisible();
  await page.context().close();
});
