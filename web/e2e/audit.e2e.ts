import { MAIL_APP, SETUP_TOKEN } from "../playwright.config";
import { ADMIN, expect, navTo, PASSWORD, test } from "./fixtures";

// The admin opens the audit log from the nav, sees a failed sign-in, and filters by its email: the filters are
// in the address. A table where there is room, a list by day on phones, never wider than the screen.
test("the admin reads and filters the audit log", async ({ admin, page, account, phone }) => {
  const failed = await page.request.post("/api/auth/login", { data: { email: account.email, password: "not the password" } });
  expect(failed.status()).toBe(401);
  await admin.goto("/");
  await navTo(admin, "Audit log");
  await expect(admin.getByRole("heading", { name: "Audit log", level: 1 })).toBeFocused();
  for (const width of phone ? [390] : [1024, 1440]) {
    await admin.setViewportSize({ width, height: 844 });
    await expect(admin.getByText(account.email).filter({ visible: true }).first()).toBeVisible();
    const [scroll, inner] = await admin.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `at ${inner}px`).toBeLessThanOrEqual(inner);
  }

  await admin.goto(`/admin/audit?email=${encodeURIComponent(account.email)}`);
  await expect(admin.getByText("Failed sign-in").filter({ visible: true }).first()).toBeVisible();
  await expect(admin.getByText("Admin created")).toHaveCount(0);
});

// KIPITSHARE_ADMIN_MFA=false, on the second server: its admin has no second factor and reaches the admin pages,
// in French as their account says.
test("an admin without a second factor gets in where the server allows it", async ({ page, phone }) => {
  // Made by whichever test comes first.
  const setup = await page.request.post(`${MAIL_APP}/api/auth/setup`, {
    data: { setupToken: SETUP_TOKEN, email: ADMIN, name: "Admin", password: PASSWORD },
  });
  expect([201, 400]).toContain(setup.status());
  await page.context().clearCookies();
  const signIn = await page.request.post(`${MAIL_APP}/api/auth/login`, { data: { email: ADMIN, password: PASSWORD } });
  expect(signIn.status()).toBe(200);
  expect((await page.request.patch(`${MAIL_APP}/api/me`, { data: { language: "fr" } })).ok()).toBe(true);
  await page.goto(`${MAIL_APP}/admin`);
  await expect(page.getByRole("heading", { name: "Personnes", level: 1 })).toBeVisible();
  if (phone) await page.getByRole("button", { name: "Plus", exact: true }).click();
  const fold = page.getByRole("button", { name: "Admin", exact: true, expanded: false });
  if (await fold.count()) await fold.click();
  await page.getByRole("link", { name: "Journal d'audit" }).filter({ visible: true }).click();
  await expect(page.getByRole("heading", { name: "Journal d'audit", level: 1 })).toBeFocused();
  await expect(page.getByText("Admin créé").filter({ visible: true })).toBeVisible();
});
