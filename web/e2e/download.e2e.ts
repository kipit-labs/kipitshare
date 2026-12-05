import { expect, test } from "./fixtures";

// A share's link with no share behind it: the one 404 page, the same for every link, in the recipient's language.
// shortcut: no share exists before phase 3, so this is every link; then it covers unknown, ended and locked ones.
test("a link that leads nowhere says so", async ({ page }) => {
  const res = await page.goto("/d/q9XcVb2LmN4pR7sT1uW3yZ");
  expect(res?.status()).toBe(404);
  await expect(page.getByRole("heading", { name: "This link doesn't work", level: 1 })).toBeVisible();
  await expect(page.getByText("Ask the person who sent it for a new link.")).toBeVisible();
  await expect(page).toHaveTitle("This link doesn't work · kipitshare");
  const icon = await page.request.get("/d/icon.svg");
  expect(icon.headers()["content-type"]).toBe("image/svg+xml");

  await page.getByRole("navigation", { name: "Language" }).getByRole("button", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Ce lien ne fonctionne pas", level: 1 })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "fr");
});

test.describe("in French", () => {
  test.use({ locale: "fr-FR" });
  test("the page speaks the browser's language", async ({ page }) => {
    await page.goto("/d/q9XcVb2LmN4pR7sT1uW3yZ");
    await expect(page.getByRole("heading", { name: "Ce lien ne fonctionne pas", level: 1 })).toBeVisible();
  });
});
