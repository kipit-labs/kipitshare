import { mkdir, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import type { Browser, Page } from "@playwright/test";

import { adminAPI, expect, navTo, offline, test, watch } from "./fixtures";

/** A recipient: a browser of their own, with no account, at the project's size. */
async function recipient(browser: Browser, baseURL: string | undefined, isMobile: boolean, errors: string[]): Promise<Page> {
  const context = await browser.newContext({ baseURL, isMobile, viewport: isMobile ? { width: 390, height: 844 } : undefined });
  await offline(context);
  const page = await context.newPage();
  watch(page, errors);
  return page;
}

/** The library paths listed by the server now. */
async function listed(baseURL: string | undefined): Promise<string[]> {
  const api = await adminAPI(baseURL);
  const files: { path: string }[] = await (await api.get("/api/v1/files")).json();
  await api.dispose();
  return files.map((f) => f.path);
}

// The owner copies a folder into the volume (as rsync would) and shares it whole from the Shares page; the recipient
// opens the link, sees the files, takes them all as one .tar, then one alone.
test("a folder copied into the library is shared and downloaded whole or file by file", async ({ admin, browser, baseURL, phone, errors }, info) => {
  test.setTimeout(60_000); // the scanner lists a dropped file once it held still for 10 s
  const folder = `Holidays-${info.project.name}-${info.repeatEachIndex}-${Date.now()}`;
  const files = { "day1/beach.jpg": "a".repeat(1200), "notes.txt": "n".repeat(300) };
  for (const [p, body] of Object.entries(files)) {
    const at = join("e2e-data", "library", folder, p);
    await mkdir(dirname(at), { recursive: true });
    await writeFile(at, body);
  }
  await expect.poll(async () => (await listed(baseURL)).filter((p) => p.startsWith(`${folder}/`)).length, { timeout: 40_000 }).toBe(2);

  await admin.goto("/");
  await navTo(admin, "Shares");
  await admin.getByRole("button", { name: "New share" }).click();
  const dialog = admin.getByRole("dialog", { name: "New share" });
  await dialog.getByRole("radio", { name: "A folder" }).click();
  await dialog.getByRole("combobox", { name: "Folder" }).click();
  await admin.getByRole("option", { name: `${folder} · 2 files` }).click();
  await expect(dialog.getByText("2 files · 2 kB")).toBeVisible();
  await expect(dialog.getByLabel("Display name")).toHaveAttribute("placeholder", folder);
  await expect(dialog.getByRole("checkbox", { name: "Delete the file when the share ends" })).not.toBeChecked();
  await dialog.getByRole("switch", { name: "Ask for a password" }).click();
  await dialog.getByRole("button", { name: "Create share" }).click();
  const created = admin.getByRole("dialog", { name: "Share created" });
  const link = (await created.getByText(/\/d\/[\w-]{22}$/).textContent())!;
  await created.getByRole("button", { name: "Done" }).click();
  await expect(admin.getByRole(phone ? "listitem" : "row").filter({ hasText: folder })).toContainText("2 files");

  const page = await recipient(browser, baseURL, phone, errors);
  await page.goto(new URL(link).pathname);
  const card = page.getByRole("region", { name: folder });
  await expect(card.getByText("Someone shared 2 files with you")).toBeVisible();
  await expect(card.getByRole("term")).toHaveText(["Size", "Files", "Downloads left", "Available until"]);
  await expect(card.getByRole("definition").nth(1)).toHaveText("2");
  await page.getByRole("button", { name: "Open" }).click();
  await expect(page.getByRole("status")).toHaveText("Unlocked on this device");
  const list = page.getByRole("list", { name: "Files" });
  await expect(list.getByRole("link")).toHaveText([/^day1\/beach\.jpg\s*1\.2 kB$/, /^notes\.txt\s*300 byte$/]);
  let download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download all 1.5 kB" }).click();
  expect((await download).suggestedFilename()).toBe(`${folder}.tar`);
  download = page.waitForEvent("download");
  await list.getByRole("link", { name: /notes\.txt/ }).click();
  expect((await download).suggestedFilename()).toBe("notes.txt");
  await page.context().close();
});

// The owner ticks two uploads in the New share dialog; the share lists them as two files.
test("files picked one by one make one share", async ({ admin, baseURL, phone }, info) => {
  const tag = `pick-${info.project.name}-${info.repeatEachIndex}-${Date.now()}`;
  const api = await adminAPI(baseURL);
  for (const name of [`${tag}-a.txt`, `${tag}-b.txt`]) {
    expect((await api.post(`/api/v1/files?name=${name}`, { data: Buffer.alloc(100, 1) })).ok()).toBeTruthy();
  }
  await api.dispose();

  await admin.goto("/");
  await navTo(admin, "Shares");
  await admin.getByRole("button", { name: "New share" }).click();
  const dialog = admin.getByRole("dialog", { name: "New share" });
  await expect(dialog.getByRole("radio", { name: "Files" })).toBeChecked();
  await dialog.getByLabel("Filter files").fill(tag);
  const group = dialog.getByRole("group", { name: "Files" });
  await expect(group.getByRole("checkbox")).toHaveCount(2);
  await group.getByRole("checkbox", { name: `${tag}-b.txt` }).check();
  await group.getByRole("checkbox", { name: `${tag}-a.txt` }).check();
  await expect(dialog.getByText("2 files · 200 B")).toBeVisible();
  await dialog.getByLabel("Display name").fill(tag);
  await dialog.getByRole("button", { name: "Create share" }).click();
  await admin.getByRole("dialog", { name: "Share created" }).getByRole("button", { name: "Done" }).click();
  await expect(admin.getByRole(phone ? "listitem" : "row").filter({ hasText: tag })).toContainText("2 files");
});
