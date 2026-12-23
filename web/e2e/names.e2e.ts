import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import type { Locator, Page } from "@playwright/test";

import { adminAPI, expect, test } from "./fixtures";

/** What is wider than its box: the page, or anything that scrolls or cuts without an ellipsis. */
const tooWide = (page: Page) =>
  page.evaluate(() =>
    [document.documentElement, ...document.querySelectorAll<HTMLElement>("body *:not(input)")]
      .filter((el) => {
        const { overflowX, textOverflow } = getComputedStyle(el);
        const cuts = el === document.documentElement || (overflowX !== "visible" && textOverflow !== "ellipsis");
        return cuts && el.clientWidth > 1 && el.scrollWidth > el.clientWidth + 1; // sr-only text is 1px wide
      })
      .map((el) => `${el.tagName} ${el.className}: ${el.scrollWidth} > ${el.clientWidth}`),
  );

/** el's text, inside el, and el inside the screen. */
async function expectFits(el: Locator, what: string) {
  await expect(el).toBeVisible();
  // The dialogs and lists slide or zoom in: polled until they settle.
  await expect
    .poll(() => el.evaluate((e) => e.scrollWidth <= e.clientWidth + 1 && e.getBoundingClientRect().left >= 0 && e.getBoundingClientRect().right <= innerWidth), what)
    .toBe(true);
}

const spaced = "The whole concert of the summer with every encore and the talk after it recorded from the third row, both evenings";
const unspaced = spaced.replaceAll(/\W+/g, "_");

// Long names, with spaces and without, never make a page scroll sideways: the lists cut them before the extension, whole
// on hover; the New share dialog, the activity and the download page wrap them.
test("long file names fit the screen", async ({ admin, page, baseURL, phone }, info) => {
  test.setTimeout(60_000); // the scanner lists a dropped file once it held still for 10 s
  if (!phone) await admin.setViewportSize({ width: 1024, height: 768 }); // the narrowest with tables
  const folder = `${info.project.name}-${info.repeatEachIndex}-${Date.now()} ${unspaced}`;
  const names = [`${spaced}.mkv`, `${unspaced}.mkv`];
  const dir = join("e2e-data", "library", folder);
  await mkdir(dir, { recursive: true });
  for (const name of names) await writeFile(join(dir, name), "a");
  const api = await adminAPI(baseURL);
  const dropped = async (): Promise<{ id: string; path: string }[]> =>
    (await (await api.get("/api/v1/files")).json()).filter((f: { path: string }) => f.path.startsWith(`${folder}/`));
  await expect.poll(async () => (await dropped()).length, { timeout: 40_000 }).toBe(2);
  const links: string[] = [];
  for (const what of [...(await dropped()).map((f) => ({ fileId: f.id })), { folder }]) {
    const res = await api.post("/api/v1/shares", { data: { ...what, expiresIn: 86_400 } });
    expect(res.ok(), "share").toBeTruthy();
    links.push(new URL((await res.json()).url).pathname);
  }
  await api.dispose();
  const entry = (name: string) => admin.getByRole(phone ? "listitem" : "row").filter({ hasText: name }).first();

  /** The open dialog titled title fits, its title too; closes it. */
  const dialogFits = async (title: string) => {
    const dialog = admin.getByRole("dialog", { name: title }).or(admin.getByRole("alertdialog", { name: title }));
    await expectFits(dialog, title);
    await expectFits(dialog.getByRole("heading", { name: title }), title);
    await admin.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  };

  await admin.goto("/");
  await expect(entry(folder)).toBeVisible();
  expect(await tooWide(admin), "library").toEqual([]);
  // an upload's row
  const uploaded = `${info.project.name}-${info.repeatEachIndex}-${Date.now()}_${unspaced}.mkv`;
  await admin.getByLabel("Upload", { exact: true }).setInputFiles({ name: uploaded, mimeType: "video/x-matroska", buffer: Buffer.from("a") });
  const uploading = admin.getByRole("region", { name: "Uploading" }); // the admin's from the other project too
  await expect(uploading.getByRole("button", { name: `Hide ${uploaded}` })).toBeVisible(); // it is done
  await expect(uploading.getByTitle(uploaded, { exact: true }).getByText(".mkv", { exact: true })).toBeInViewport({ ratio: 1 });
  expect(await tooWide(admin), "upload").toEqual([]);

  await admin.getByRole("link", { name: folder }).click();
  for (const name of names) {
    await expect(entry(name).getByTitle(name, { exact: true })).toBeVisible();
    await expect(entry(name).getByText(".mkv", { exact: true })).toBeInViewport({ ratio: 1 });
  }
  expect(await tooWide(admin), "folder").toEqual([]);
  for (const name of names) {
    await entry(name).getByRole("button", { name: `Share ${folder}/${name}` }).click();
    await expect(admin.getByRole("dialog").getByText(`${folder}/${name}`)).toBeVisible();
    expect(await tooWide(admin), "new share").toEqual([]);
    await admin.keyboard.press("Escape");
    await expect(admin.getByRole("dialog")).toBeHidden();
  }
  await admin.getByRole("searchbox", { name: "Filter by name" }).fill("concert");
  await expect(entry(names[0])).toBeVisible();
  expect(await tooWide(admin), "filter").toEqual([]);

  await entry(names[1]).getByRole("button", { name: `Delete ${folder}/${names[1]}` }).click();
  await dialogFits(`Delete ${folder}/${names[1]}?`);

  await admin.goto("/shares");
  for (const name of [folder, ...names]) await expect(entry(name)).toBeVisible();
  expect(await tooWide(admin), "shares").toEqual([]);
  for (const [button, title] of [
    [`Recap of ${names[1]}`, `${names[1]}: recap`],
    [`Edit ${names[1]}`, `Edit ${names[1]}`],
    [`Revoke ${names[1]}`, `Revoke ${names[1]}?`],
  ]) {
    await entry(names[1]).getByRole("button", { name: button }).click();
    await dialogFits(title);
  }

  // the folder select: its open list, then the folder picked
  await admin.getByRole("button", { name: "New share" }).first().click();
  await admin.getByRole("radio", { name: "A folder" }).click();
  const select = admin.getByRole("combobox", { name: "Folder" });
  await select.click();
  const option = admin.getByRole("option", { name: folder });
  await expectFits(option, "folder select, open");
  await option.click();
  await expect(select).toContainText(folder);
  await expectFits(select, "folder select, picked");
  expect(await tooWide(admin), "folder select").toEqual([]);

  await admin.goto("/activity");
  await expect(entry(names[0])).toBeVisible();
  expect(await tooWide(admin), "activity").toEqual([]);

  for (const link of links) {
    await page.goto(link);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    expect(await tooWide(page), "download page").toEqual([]);
  }
  // the last one is the folder's: its files show once opened
  await page.getByRole("button", { name: "Open" }).click();
  await expect(page.getByRole("list", { name: "Files" }).getByRole("listitem")).toHaveCount(2);
  expect(await tooWide(page), "download page, files").toEqual([]);
});
