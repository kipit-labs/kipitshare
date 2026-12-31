import type { Browser, Page } from "@playwright/test";

import { adminAPI, expect, navTo, offline, shareMenu, test, watch } from "./fixtures";

/** A file of the library, uploaded the way a script does; its name is the test's own. */
async function upload(baseURL: string | undefined, name: string): Promise<string> {
  const api = await adminAPI(baseURL);
  const res = await api.post(`/api/v1/files?name=${encodeURIComponent(name)}`, { data: Buffer.alloc(1500, 7) });
  expect(res.ok(), "upload").toBeTruthy();
  const { id } = await res.json();
  await api.dispose();
  return id;
}

/** A recipient: a browser of their own, with no account, at the project's size, in locale. */
async function recipient(browser: Browser, baseURL: string | undefined, isMobile: boolean, errors: string[], locale = "en-US"): Promise<Page> {
  const context = await browser.newContext({ baseURL, isMobile, locale, viewport: isMobile ? { width: 390, height: 844 } : undefined });
  await offline(context);
  const page = await context.newPage();
  watch(page, errors);
  return page;
}

/** The share's row on desktops, its card on phones. */
const item = (page: Page, phone: boolean, text: string) => page.getByRole(phone ? "listitem" : "row").filter({ hasText: text });

// The owner shares a file from the library with a password and 3 downloads; the recipient opens the link in a fresh
// browser, gets the password wrong then right, and downloads; the owner sees the count and the recap, then revokes the
// share and the link stops working.
test("a file shared with a password is downloaded, counted and revoked", async ({ admin, browser, baseURL, phone, errors }, info) => {
  const name = `film-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.mkv`;
  await upload(baseURL, name);
  await admin.goto("/");
  await admin.getByRole("button", { name: `Share ${name}` }).click();
  const dialog = admin.getByRole("dialog", { name: "New share" });
  await expect(dialog.getByText(name)).toBeVisible();
  await expect(dialog.getByRole("switch", { name: "Ask for a password" })).toBeChecked();
  const field = dialog.getByLabel("Password", { exact: true });
  const generated = await field.inputValue();
  expect(generated).toMatch(/^[a-z]{4}(-[a-z]{4}){3}$/);
  await dialog.getByRole("radio", { name: "12 characters" }).click();
  await expect(field).toHaveValue(/^[a-km-np-zA-HJ-NP-Z2-9]{12}$/);
  await dialog.getByRole("button", { name: "Generate" }).click();
  const password = await field.inputValue();
  await dialog.getByRole("radio", { name: "3", exact: true }).click();
  await expect(dialog.getByRole("radio", { name: "7 days" })).toBeChecked();
  await expect(dialog.getByRole("checkbox", { name: "Delete the file when the share ends" })).toBeChecked();
  await dialog.getByRole("button", { name: "Create share" }).click();

  const created = admin.getByRole("dialog", { name: "Share created" });
  const link = (await created.getByText(/\/d\/[\w-]{22}$/).textContent())!;
  await expect(created.getByText(password, { exact: true })).toBeVisible();
  await expect(created.getByRole("figure", { name: "“Copy both” copies:" })).toContainText(`${name}, 3 downloads, until `);
  await expect(created.getByRole("figure")).toContainText(`${link} Password: ${password}`);
  await expect(created.getByRole("definition")).toHaveText(["3", /\w/, "Deleted"]);
  await created.getByRole("button", { name: "Done" }).click();
  await expect(created).toBeHidden();

  const page = await recipient(browser, baseURL, phone, errors);
  const res = await page.goto(new URL(link).pathname);
  expect(res?.status()).toBe(200);
  await expect(page.getByRole("heading", { name, level: 1 })).toBeVisible();
  const card = page.getByRole("region", { name });
  await expect(card.getByText("Someone shared a file with you")).toBeVisible();
  await expect(card.getByRole("term")).toHaveText(["Size", "Downloads left", "Available until"]);
  await expect(card.getByRole("definition").first()).toHaveText("1.5 kB");
  await expect(card.getByRole("definition").nth(1)).toHaveText("3");
  await expect(page).toHaveTitle(name);
  const pw = page.getByLabel("Password", { exact: true });
  await pw.fill("not it");
  await page.getByRole("button", { name: "Download" }).click();
  await expect(page.getByRole("alert")).toHaveText("Wrong password.");
  await expect(pw).toHaveAttribute("aria-invalid", "true");
  await page.getByRole("button", { name: "Show password" }).click();
  await expect(pw).toHaveAttribute("type", "text");
  await pw.fill(password);
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download" }).click();
  expect((await download).suggestedFilename()).toBe(name);
  await expect(page.getByRole("status")).toHaveText("Unlocked on this device");
  await expect(page.getByText("If the download stops, tap Download again: it picks up where it stopped. No password needed for the next 6 hours.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Download 1.5 kB" })).toBeVisible();

  await navTo(admin, "Shares");
  await expect(item(admin, phone, name)).toContainText("1 of 3");
  await expect(item(admin, phone, name)).toContainText("Active");
  // The recap: one visit, one download of the file, what it sent.
  await shareMenu(item(admin, phone, name), name, "Recap");
  const recap = admin.getByRole("dialog", { name: `${name}: recap` });
  await expect(recap.getByRole("term")).toHaveText(["Visits", "Downloads", "Sent", "Average speed", "Time sending", "Last download"]);
  await expect(recap.getByRole("definition").first()).toHaveText("1");
  await expect(recap.getByRole("definition").nth(1)).toHaveText("1 of 3");
  await expect(recap.getByRole("definition").nth(2)).toHaveText(/^[\d.]+ kB$/); // what it sent, parts sent again included
  await expect(recap.getByRole("region", { name: "Files" }).getByRole("listitem")).toHaveText([new RegExp(`^${name.replaceAll(".", "\\.")}.* kB1 download$`)]);
  await admin.keyboard.press("Escape");
  await expect(recap).toBeHidden();
  await expect(item(admin, phone, name).getByRole("button", { name: `Actions for ${name}` })).toBeFocused();
  // The owner gets the link and the password back, and the activity log says so.
  await shareMenu(item(admin, phone, name), name, "Show the password");
  const again = admin.getByRole("dialog", { name });
  await expect(again.getByText(password, { exact: true })).toBeVisible();
  await expect(again.getByRole("figure")).toContainText(`${link} Password: ${password}`);
  await again.getByRole("button", { name: "Done" }).click();
  await expect(again).toBeHidden();
  await navTo(admin, "Activity");
  await expect(item(admin, phone, `Password of ${name} seen by `)).toBeVisible();
  await navTo(admin, "Shares");
  await shareMenu(item(admin, phone, name), name, "Revoke");
  await admin.getByRole("alertdialog").getByRole("button", { name: "Revoke" }).click();
  await expect(item(admin, phone, name)).toBeHidden();
  await admin.getByRole("radio", { name: /^Ended/ }).click();
  await expect(item(admin, phone, name)).toContainText("Ended: revoked");
  await item(admin, phone, name).getByRole("button", { name: `Actions for ${name}` }).click();
  await expect(admin.getByRole("menuitem")).toHaveText(["Recap"]);
  await admin.keyboard.press("Escape");

  await page.reload();
  await expect(page.getByRole("heading", { name: "This link doesn't work", level: 1 })).toBeVisible();
  await page.context().close();
});

test.describe("in French", () => {
  // A share without a password, opened by a recipient whose browser speaks French: one tap downloads.
  test("a share without a password downloads in one tap", async ({ browser, baseURL, isMobile, errors }, info) => {
    const name = `rapport-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.pdf`;
    const fileId = await upload(baseURL, name);
    const api = await adminAPI(baseURL);
    const res = await api.post("/api/v1/shares", { data: { fileId, maxDownloads: 1, expiresIn: 86400, displayName: "Le rapport" } });
    expect(res.status()).toBe(201);
    const { url } = await res.json();
    await api.dispose();

    const page = await recipient(browser, baseURL, isMobile, errors, "fr-FR");
    await page.goto(new URL(url).pathname);
    await expect(page.getByRole("heading", { name: "Le rapport", level: 1 })).toBeVisible();
    await expect(page.getByRole("term")).toHaveText(["Taille", "Téléchargements restants", "Disponible jusqu'au"]);
    await expect(page.getByRole("definition").first()).toHaveText(/^1,5\sko$/);
    await expect(page.getByLabel("Mot de passe")).toHaveCount(0);
    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "Télécharger" }).click();
    expect((await download).suggestedFilename()).toBe(name);
    await expect(page.getByRole("link", { name: "Télécharger" })).toBeVisible();
    await page.context().close();
  });
});

// A share ends at its limit while more people need it: the owner edits it, allows 3 downloads, and its link opens
// again for a new recipient; the activity log says who changed it.
test("a share ended at its limit opens again once edited", async ({ admin, browser, baseURL, phone, errors }, info) => {
  const name = `concert-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.mp4`;
  const fileId = await upload(baseURL, name);
  const api = await adminAPI(baseURL);
  const res = await api.post("/api/v1/shares", { data: { fileId, maxDownloads: 1, expiresIn: 86400, deleteFileOnEnd: false } });
  expect(res.status()).toBe(201);
  const { url } = await res.json();
  await api.dispose();

  const first = await recipient(browser, baseURL, phone, errors);
  await first.goto(new URL(url).pathname);
  const download = first.waitForEvent("download");
  await first.getByRole("button", { name: "Download" }).click();
  await (await download).path();
  await first.context().close();

  await admin.goto("/");
  await navTo(admin, "Shares");
  await admin.getByRole("radio", { name: /^Ended/ }).click();
  await expect(item(admin, phone, name)).toContainText("Ended: limit reached");
  await shareMenu(item(admin, phone, name), name, "Edit");
  const dialog = admin.getByRole("dialog", { name: `Edit ${name}` });
  await expect(dialog.getByText("This share has ended.", { exact: false })).toBeVisible();
  await expect(dialog.getByRole("switch", { name: "Limit the downloads" })).toBeChecked();
  const count = dialog.getByLabel("Number of downloads");
  await expect(dialog.getByText("1 download so far")).toBeVisible();
  await count.fill("3");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await admin.getByRole("radio", { name: /^Active/ }).click();
  await expect(item(admin, phone, name)).toContainText("1 of 3");

  const next = await recipient(browser, baseURL, phone, errors);
  expect((await next.goto(new URL(url).pathname))?.status()).toBe(200);
  await expect(next.getByRole("heading", { name, level: 1 })).toBeVisible();
  await next.context().close();

  await navTo(admin, "Activity");
  await expect(item(admin, phone, `${name} changed by `)).toBeVisible();
});
