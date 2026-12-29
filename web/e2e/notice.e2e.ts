import type { Browser, Page } from "@playwright/test";

import { MAIL_APP } from "../playwright.config";
import { adminAPI, expect, home, navTo, offline, test, watch } from "./fixtures";
import { address, linkMailedTo, mailTo, signUp } from "./mailbox";

const NOTIFY = "Email me when a download finishes";

/** Downloads the share at link in a fresh browser, without an account, at the project's size. */
async function downloadAt(link: string, browser: Browser, isMobile: boolean, errors: string[]) {
  const context = await browser.newContext({ isMobile, viewport: isMobile ? { width: 390, height: 844 } : undefined });
  await offline(context);
  const page = await context.newPage();
  watch(page, errors);
  await page.goto(link);
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download" }).click();
  await (await download).path();
  await context.close();
}

/** The share's row on desktops, its card on phones. */
const item = (page: Page, phone: boolean, text: string) => page.getByRole(phone ? "listitem" : "row").filter({ hasText: text });

// On a server with mail, the owner ticks the notice of a new share (off by default): once someone downloaded the file,
// an email names it, without its link. The edit dialog shows the choice and turns it off.
test("the owner is emailed when a download finishes", async ({ page, browser, phone, errors }, info) => {
  const email = address();
  await signUp(page, email);
  await page.goto(await linkMailedTo(email));
  await page.getByRole("button", { name: "Confirm and sign in" }).click();
  await expect(home(page)).toBeVisible();
  const name = `notice-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.mkv`;
  const up = await page.request.post(`${MAIL_APP}/api/v1/files?name=${name}`, { data: Buffer.alloc(1500, 7) });
  expect(up.status()).toBe(201);

  await page.reload();
  await page.getByRole("button", { name: `Share ${name}` }).click();
  const dialog = page.getByRole("dialog", { name: "New share" });
  await dialog.getByRole("switch", { name: "Ask for a password" }).click();
  await dialog.getByRole("radio", { name: "3", exact: true }).click();
  const notify = dialog.getByRole("checkbox", { name: NOTIFY });
  await expect(notify).not.toBeChecked();
  await expect(dialog.getByText(`One email for each finished download, to ${email}.`)).toBeVisible();
  await notify.click();
  await dialog.getByRole("button", { name: "Create share" }).click();
  const created = page.getByRole("dialog", { name: "Share created" });
  const link = (await created.getByText(/\/d\/[\w-]{22}$/).textContent())!;
  await created.getByRole("button", { name: "Done" }).click();

  await downloadAt(link, browser, phone, errors);
  await expect.poll(() => mailTo(email)).toContain(name);
  const mail = await mailTo(email);
  expect(mail).toContain(`${MAIL_APP}/shares`);
  expect(mail).not.toContain(new URL(link).pathname);

  await navTo(page, "Shares");
  await item(page, phone, name).getByRole("button", { name: `Edit ${name}` }).click();
  const edit = page.getByRole("dialog", { name: `Edit ${name}` });
  await expect(edit.getByRole("checkbox", { name: NOTIFY })).toBeChecked();
  await edit.getByRole("checkbox", { name: NOTIFY }).click();
  await edit.getByRole("button", { name: "Save" }).click();
  await expect(edit).toBeHidden();
  await item(page, phone, name).getByRole("button", { name: `Edit ${name}` }).click();
  await expect(edit.getByRole("checkbox", { name: NOTIFY })).not.toBeChecked();
});

test("a server without mail doesn't offer it", async ({ admin, baseURL }, info) => {
  const name = `no-mail-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.mkv`;
  const api = await adminAPI(baseURL);
  expect((await api.post(`/api/v1/files?name=${name}`, { data: Buffer.alloc(1500, 7) })).ok()).toBe(true);
  await api.dispose();
  await admin.goto("/");
  await admin.getByRole("button", { name: `Share ${name}` }).click();
  const dialog = admin.getByRole("dialog", { name: "New share" });
  await expect(dialog.getByRole("checkbox", { name: "Delete the file when the share ends" })).toBeVisible();
  await expect(dialog.getByRole("checkbox", { name: NOTIFY })).toHaveCount(0);
});
