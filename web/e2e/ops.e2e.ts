import { request, type Page } from "@playwright/test";

import { adminAPI, expect, mainNav, navTo, test } from "./fixtures";

/** A row on desktops, a card on phones. */
const item = (page: Page, phone: boolean, text: string | RegExp) => page.getByRole(phone ? "listitem" : "row").filter({ hasText: text });

// The admin makes a token for a script: it is shown once; the script uploads with it but can't reach the tokens; the
// list shows it used; revoked, it is refused.
test("an API token is shown once, works for a script, and is revoked", async ({ admin, baseURL }, info) => {
  const name = `converter-${info.project.name}-${info.repeatEachIndex}-${Date.now()}`;
  await admin.goto("/");
  await navTo(admin, "API tokens");
  await admin.getByRole("button", { name: "New token" }).click();
  const dialog = admin.getByRole("dialog", { name: "New token" });
  await dialog.getByLabel("Name").fill(name);
  await dialog.getByRole("button", { name: "Create token" }).click();
  const made = admin.getByRole("dialog", { name: "Token created" });
  const secret = (await made.getByText(/^ks_[\w-]{43}$/).textContent())!;
  await made.getByRole("button", { name: "Done" }).click();
  await expect(made).toBeHidden();
  const token = admin.getByRole("listitem").filter({ hasText: name });
  await expect(token).toContainText("Never");
  await expect(admin.getByText(secret)).toHaveCount(0);

  const bot = await request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${secret}` } });
  expect((await bot.post(`/api/v1/files?name=${name}.mp4`, { data: Buffer.alloc(10, 1) })).status()).toBe(201);
  const refused = await bot.get("/api/v1/tokens");
  expect(refused.status()).toBe(403);
  expect((await refused.json()).code).toBe("token_forbidden");
  await admin.reload();
  await expect(token).toContainText("Last used: ");
  await expect(token).not.toContainText("Never");

  await token.getByRole("button", { name: `Revoke ${name}` }).click();
  await admin.getByRole("alertdialog").getByRole("button", { name: "Revoke" }).click();
  await expect(token).toBeHidden();
  expect((await bot.get("/api/v1/files")).status()).toBe(401);
  await bot.dispose();
});

// A recipient downloads a share; the activity log lists the download with their address.
test("the activity log shows a download", async ({ admin, baseURL, phone }, info) => {
  const name = `report-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.pdf`;
  const api = await adminAPI(baseURL);
  const file = await (await api.post(`/api/v1/files?name=${name}`, { data: Buffer.alloc(100, 2) })).json();
  const share = await (await api.post("/api/v1/shares", { data: { fileId: file.id, expiresIn: 86400 } })).json();
  await api.dispose();
  const ip = `10.9.${info.repeatEachIndex}.${phone ? 1 : 2}`;
  const recipient = await request.newContext({ baseURL, extraHTTPHeaders: { "X-Real-IP": ip } });
  expect((await recipient.post(`/d/${share.id}/unlock`)).status()).toBe(204);
  expect((await recipient.get(`/d/${share.id}/file`)).status()).toBe(200);
  await recipient.dispose();

  await admin.goto("/");
  // Phones show the counts as an icon and a number, named for screen readers.
  if (phone) await expect(item(admin, phone, name)).toContainText(/1 share.*1 download/);
  await navTo(admin, "Activity");
  await expect(admin.getByRole("heading", { name: "Activity", level: 1 })).toBeVisible();
  await expect(item(admin, phone, `${name} downloaded`)).toContainText(ip);
  await expect(item(admin, phone, `${name} uploaded`)).toBeVisible();
});

// The nav flags locked shares, and the sidebar says what the instance holds (a status made up for the test: locking
// a share takes 20 wrong passwords, past the rate limits). Then the real one.
test("the nav flags locked shares and shows the status", async ({ admin, phone }) => {
  await admin.route("**/api/v1/status", (route) =>
    route.fulfill({ json: { activeShares: 4, shares: 3, files: 12, bytes: 41.2e9, lockedShares: 2, free: 812e9, version: "1.2.3" } }),
  );
  await admin.goto("/");
  await expect(mainNav(admin).getByRole("link", { name: /^Shares.*\(2 locked\)$/ })).toBeVisible();
  if (phone) await mainNav(admin).getByRole("button", { name: "More" }).click();
  const status = admin.getByRole("status").filter({ hasText: "active shares" });
  await expect(status).toContainText("3 active shares 12 files");
  await expect(status).toContainText("41.2 GB used, 812 GB free");
  if (phone) await admin.keyboard.press("Escape");

  await admin.unroute("**/api/v1/status");
  await admin.reload();
  await expect(mainNav(admin).getByRole("link", { name: "Shares", exact: true })).toBeVisible();
  if (phone) await mainNav(admin).getByRole("button", { name: "More" }).click();
  await expect(admin.getByRole("status").filter({ hasText: / active shares?\s\d+ files?/ })).toBeVisible();
  await expect(admin.getByText(/^v\d+\.\d+\.\d+$/)).toBeVisible();
});
