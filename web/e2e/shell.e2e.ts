import { expect, home, mainNav, navTo, test } from "./fixtures";

// From 768px a sidebar (icons only until 1024px); on phones a tab bar with Library, Shares and Activity, the other
// pages under More. Each page names the tab and takes the focus to its heading.
// shortcut: kipitidy's sidebar sheet gives the focus back to More when it closes, after the page took it; the focus is
// checked for pages opened from the sidebar and the tabs only, until kipitidy skips that on a link.
test("the shell leads to every page in both layouts", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveTitle("Library · kipitshare");
  await expect(page.getByRole("button", { name: "Upload", exact: true })).toBeVisible();
  const tabs = mainNav(page).getByRole("link");
  if (phone) {
    await expect(tabs).toHaveText(["Library", "Shares", "Activity"]);
    await expect(mainNav(page).getByRole("button", { name: "More" })).toBeVisible();
  } else {
    await expect(tabs).toHaveText(["Library", "Shares", "Activity", "API tokens", "Account"]);
  }

  for (const [name, heading, empty] of [
    ["Shares", "Shares", "Each share is a link to one file"], // shares are the instance's: other tests' show here
    ["Activity", "Activity", "Downloads, shares ending"], // the activity and the tokens are the instance's too
    ["API tokens", "API tokens", "Tokens let scripts upload files"],
  ]) {
    const sheet = await navTo(page, name);
    await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
    if (!sheet) await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeFocused();
    await expect(page.getByText(empty)).toBeVisible();
    await expect(page).toHaveTitle(`${name} · kipitshare`);
    if (!phone) await expect(mainNav(page).getByRole("link", { name, exact: true })).toHaveAttribute("aria-current", "page");
  }
  const sheet = await navTo(page, "Account");
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  if (!sheet) await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await navTo(page, "Library");
  await expect(home(page)).toBeFocused();
});

// Nothing pushes a page wider than the screen: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  for (const path of ["/", "/shares", "/activity", "/tokens", "/settings"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `${path} is ${scroll}px wide on a ${inner}px screen`).toBeLessThanOrEqual(inner);
  }
});

// The UI speaks the account's language: French, picked on the account page, follows it.
test("the app speaks French", async ({ page, account: _ }) => {
  await page.goto("/settings");
  await page.getByRole("group", { name: "Language" }).getByRole("radio", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Compte", level: 1 })).toBeVisible();
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Bibliothèque", level: 1 })).toBeVisible();
});
