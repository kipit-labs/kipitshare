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
  // the library opens like a folder: its files and its subfolders, a path back up, the browser's back button
  const entry = (text: string) => admin.getByRole(phone ? "listitem" : "row").filter({ hasText: text });
  await admin.getByRole("link", { name: folder }).click();
  await expect(entry("notes.txt")).toBeVisible();
  await expect(entry("beach.jpg")).toBeHidden();
  await admin.getByRole("link", { name: "day1" }).click();
  await expect(entry("beach.jpg")).toBeVisible();
  const path = admin.getByRole("navigation", { name: "Folder path" });
  await expect(path.getByRole("listitem")).toHaveText(["Library", folder, "day1"]);
  await path.getByRole("link", { name: folder }).click();
  await expect(entry("notes.txt")).toBeVisible();
  await admin.goBack();
  await expect(entry("beach.jpg")).toBeVisible();
  // a filter searches the open folder and the ones under it, each file saying where it is
  await path.getByRole("link", { name: "Library" }).click();
  // a folder's row shares it: the dialog opens on that folder, and the page stays where it was
  await entry(folder).getByRole("button", { name: `Share ${folder}` }).click();
  const fromRow = admin.getByRole("dialog", { name: "New share" });
  await expect(fromRow).toContainText(folder);
  await expect(fromRow.getByText("2 files · 2 kB")).toBeVisible();
  await expect(fromRow.getByRole("radio", { name: "A folder" })).toHaveCount(0);
  await admin.keyboard.press("Escape");
  await expect(fromRow).toBeHidden();
  await expect(path).toBeHidden();
  const filter = admin.getByRole("searchbox", { name: "Filter by name" });
  await filter.fill(`${folder}/day1`);
  await expect(entry("beach.jpg")).toContainText(`${folder}/day1/`);
  await filter.fill("");

  // as tiles, still so after a reload: folders open, and a tile's menu shares it
  const views = admin.getByRole("radiogroup", { name: "View" });
  await views.getByRole("radio", { name: "Grid" }).click();
  await admin.reload();
  await expect(views.getByRole("radio", { name: "Grid" })).toBeChecked();
  const actions = admin.getByRole("button", { name: `Actions for ${folder}`, exact: true });
  await actions.click();
  await admin.getByRole("menuitem", { name: "Share" }).click();
  await expect(fromRow.getByText("2 files · 2 kB")).toBeVisible();
  await admin.keyboard.press("Escape");
  await expect(fromRow).toBeHidden();
  await expect(actions).toBeFocused();
  await expect(path).toBeHidden();
  await admin.getByRole("link", { name: folder }).click();
  await expect(path).toBeVisible();
  const tile = admin.getByRole("list", { name: "Files" }).getByRole("listitem");
  await expect(tile).toHaveText(/^TXTnotes300/);
  await admin.getByRole("list", { name: "Folders" }).getByRole("link", { name: "day1" }).click();
  await expect(path).toContainText("day1");
  await expect(tile).toHaveText(/^JPGbeach/);
  await admin.getByRole("button", { name: `Actions for ${folder}/day1/beach.jpg` }).click();
  await admin.getByRole("menuitem", { name: "Delete" }).click();
  await expect(admin.getByRole("alertdialog")).toContainText("beach.jpg");
  await admin.getByRole("button", { name: "Cancel" }).click();
  await views.getByRole("radio", { name: "List" }).click();
  await expect(entry("beach.jpg")).toBeVisible();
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

  // the folder is deleted whole from its row, once confirmed: its files go from the list and the volume
  await navTo(admin, "Library");
  await entry(folder).getByRole("button", { name: `Delete ${folder}` }).click();
  const confirm = admin.getByRole("alertdialog");
  await expect(confirm).toContainText("Its 2 files are removed from the volume, and their shares end.");
  await confirm.getByRole("button", { name: "Delete" }).click();
  await expect(entry(folder)).toBeHidden();
  await expect.poll(async () => (await listed(baseURL)).filter((p) => p.startsWith(`${folder}/`))).toEqual([]);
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
