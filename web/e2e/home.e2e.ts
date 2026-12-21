import { expect, home, homepageSignIn, openSettings, PASSWORD, test } from "./fixtures";

const title = "Send all 14 GB of it as one link.";

// Signed out, / is the homepage; its links lead to the sign-in page and on to the app, which / then is.
test("a visitor goes from the homepage to the app, and back once signed out", async ({ page, account }) => {
  await openSettings(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();

  await page.goto("/");
  await expect(page.getByRole("heading", { name: title, level: 1 })).toBeVisible();
  // Nobody signs up by themselves on this server.
  await expect(page.getByRole("link", { name: "Create an account" })).toHaveCount(0);
  await homepageSignIn(page).click();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveURL(/:\d+\/$/);
  await page.reload();
  await expect(home(page)).toBeVisible();
});

test("a session that is no good gets the homepage", async ({ page, baseURL }) => {
  await page.context().addCookies([{ name: "kipitshare_session", value: "gone", url: baseURL }]);
  await page.goto("/");
  await expect(page.getByRole("heading", { name: title, level: 1 })).toBeVisible();
});

test("the language picked on the homepage is the sign-in page's too", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Vos 14 Go tiennent dans un lien.", level: 1 })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "fr");
  await page.getByRole("navigation", { name: "Compte" }).getByRole("link", { name: "Se connecter" }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", "fr");
  await expect(page.getByLabel("Mot de passe")).toBeVisible();
});

// Static: no script, nothing the security headers refuse, and no sideways scrolling on the smallest phones.
test("the homepage is a plain page that fits the screen", async ({ page }) => {
  const problems: string[] = [];
  page.on("console", (m) => problems.push(m.text()));
  page.on("request", (r) => r.resourceType() === "script" && problems.push(r.url()));
  await page.setViewportSize({ width: 360, height: 740 });
  await page.goto("/");
  await expect(page.getByRole("heading", { name: title, level: 1 })).toBeVisible();
  expect(problems).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});
