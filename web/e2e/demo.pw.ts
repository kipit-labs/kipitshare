import { readFile, writeFile } from "node:fs/promises";
import { expect, test, type Download, type Page } from "@playwright/test";

let errors: string[];
test.beforeEach(({ context }) => {
  errors = [];
  context.on("weberror", (e) => errors.push(e.error().message));
});
test.afterEach(() => expect(errors, "uncaught errors in the page").toEqual([]));

/** A download's name; the test's WebKit writes a space as an underscore, whatever the page asks. */
const nameOf = (d: Download) => d.suggestedFilename().replaceAll("_", " ");

/** The share's row on desktops, its card on phones. */
const item = (page: Page, name: string) => page.locator("main").locator("tr:visible, li:visible").filter({ hasText: name });

test("opens signed in with files in it, in the language asked for", async ({ page }) => {
  await page.goto("?lang=fr");
  await expect(page.getByText("Démo avec des fichiers inventés.")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("link", { name: /Balade côtière/ }).filter({ visible: true })).toBeVisible();
});

test("shows how far it is while it downloads, and says when it can't start", async ({ page, browserName }) => {
  test.skip(browserName === "webkit", "Playwright can't hold a worker's request in WebKit");
  await page.route("**/server-*.bin", (route) => route.abort());
  await page.goto("?lang=en");
  await expect(page.getByText("The demo couldn't start")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeHidden();
  await page.unroute("**/server-*.bin");
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/server-*.bin", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto("?lang=en");
  await expect(page.getByText("Getting the demo ready…")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeVisible();
  release();
  await expect(page.getByRole("heading", { name: "Library" })).toBeVisible({ timeout: 30_000 });
});

test("says so when the browser never gives it its service worker", async ({ page }) => {
  await page.addInitScript(() => (navigator.serviceWorker.register = () => new Promise(() => {})));
  await page.goto("?lang=en");
  await expect(page.getByText("The demo couldn't start: this browser is stuck")).toBeVisible({ timeout: 25_000 });
});

test("a file uploaded is shared, opened as its recipient would, and downloaded whole", async ({ page }, info) => {
  await page.goto("?lang=en");
  // On the disk, as a visitor's, and in several chunks, no two alike.
  const file = Buffer.alloc(20 << 20, Uint8Array.from({ length: 251 }, (_, i) => i));
  await writeFile(info.outputPath("Été en mer.bin"), file);
  await page.getByLabel("Upload", { exact: true }).and(page.locator("input")).setInputFiles(info.outputPath("Été en mer.bin"), { timeout: 30_000 });
  await page.getByRole("button", { name: "Share Été en mer.bin" }).filter({ visible: true }).click();
  const form = page.getByRole("dialog", { name: "New share" });
  const password = await form.getByLabel("Password", { exact: true }).inputValue();
  await form.getByRole("button", { name: "Create share" }).click();
  await page.getByRole("button", { name: "Open the link as the recipient" }).click();
  const recipient = page.frameLocator("iframe");
  await recipient.getByLabel("Password", { exact: true }).fill(password);
  const download = page.waitForEvent("download");
  await recipient.getByRole("button", { name: /^Download/ }).click();
  expect(nameOf(await download)).toBe("Été en mer.bin");
  expect((await readFile(await (await download).path())).equals(file)).toBe(true);
  // The one download it had is used: the share has ended.
  await page.getByRole("dialog", { name: "What the recipient sees" }).getByRole("button", { name: "Close" }).click();
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("link", { name: "Shares", exact: true }).filter({ visible: true }).click();
  await page.getByRole("radio", { name: /^Ended/ }).click();
  await expect(item(page, "Été en mer.bin")).toContainText("1 of 1");
});

test("a link opens in another tab, a made-up file downloads from it, and it stops working with the demo", async ({ page, context }) => {
  await page.goto("shares");
  await page.goto("shares"); // the first visit's service worker isn't there yet
  await expect(item(page, "Site plans.pdf")).toBeVisible({ timeout: 30_000 });
  await item(page, "Site plans.pdf").getByRole("button", { name: /^Open the link/ }).click();
  const url = (await page.locator("iframe").getAttribute("src"))!;
  const other = await context.newPage();
  await other.goto(url);
  await expect(other.getByText("This is a demo:")).toBeVisible();
  const download = other.waitForEvent("download");
  await other.getByRole("button", { name: /^Download/ }).click();
  expect(nameOf(await download)).toBe("Site plans.pdf");
  const again = other.waitForEvent("download");
  await other.getByRole("link", { name: /^Download/ }).click();
  expect((await readFile(await (await again).path())).subarray(0, 5).toString()).toBe("%PDF-");
  await page.close();
  await other.reload();
  await expect(other.getByRole("heading", { name: "This link doesn't work" })).toBeVisible({ timeout: 15_000 });
  await expect(other.getByRole("link", { name: "Open the demo" })).toBeVisible();
});

test("a file too big for the tab is refused, and says why", async ({ page }) => {
  await page.goto("?lang=en");
  await page.getByLabel("Upload", { exact: true }).and(page.locator("input")).waitFor({ state: "attached", timeout: 30_000 });
  await page.evaluate(() => {
    const files = new DataTransfer();
    const part = new Uint8Array(50e6);
    files.items.add(new File([part, part, part], "film.mkv"));
    const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
    input.files = files.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await expect(page.getByText("Too big for this demo")).toBeVisible();
});

test("the account offers no passkey, and says why", async ({ page }) => {
  await page.goto("settings");
  await expect(page.getByText("Not in the demo: a passkey would stay")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("button", { name: "Add a passkey" })).toBeDisabled();
});
