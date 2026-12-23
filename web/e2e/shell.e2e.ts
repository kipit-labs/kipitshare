import { expect, home, mainNav, navTo, test } from "./fixtures";

// From 768px a sidebar (icons only until 1024px); on phones a tab bar with Library, Shares and Activity, the other
// pages under More. Each page names the tab and takes the focus to its heading.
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
    await navTo(page, name);
    await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeFocused();
    await expect(page.getByText(empty)).toBeVisible();
    await expect(page).toHaveTitle(`${name} · kipitshare`);
    if (!phone) await expect(mainNav(page).getByRole("link", { name, exact: true })).toHaveAttribute("aria-current", "page");
  }
  await navTo(page, "Account");
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await navTo(page, "Library");
  await expect(home(page)).toBeFocused();
});

// Back and forward are page changes like a click on a link. A page load leaves the focus where it is; a dialog keeps it
// and gives it back to what opened it.
test("back and forward move the focus and the tab's name, a dialog keeps its own", async ({ page, account: _ }) => {
  await page.goto("/tokens");
  const tokens = page.getByRole("heading", { name: "API tokens", level: 1 });
  await expect(tokens).toBeVisible();
  await expect(tokens).not.toBeFocused();
  await navTo(page, "Activity");
  await expect(page.getByRole("heading", { name: "Activity", level: 1 })).toBeFocused();
  await page.goBack();
  await expect(tokens).toBeFocused();
  await expect(page).toHaveTitle("API tokens · kipitshare");

  await page.getByRole("button", { name: "New token" }).click();
  await expect(page.getByRole("dialog").getByRole("textbox")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "New token" })).toBeFocused();

  await page.goForward();
  await expect(page.getByRole("heading", { name: "Activity", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Activity · kipitshare");
});

// The admin's pages are behind a check of the second factor: the focus waits for their heading.
test("the admin's page takes the focus and names the tab", async ({ admin }) => {
  await admin.goto("/");
  await navTo(admin, "Members and invites");
  await expect(admin.getByRole("heading", { name: "People", level: 1 })).toBeFocused();
  await expect(admin).toHaveTitle("Members and invites · kipitshare");
  await admin.getByRole("link", { name: "Invite someone" }).click();
  await expect(admin).toHaveURL("/admin/invites");
  await expect(admin.getByRole("heading", { name: "People" })).toBeHidden();
  await expect(admin.getByRole("heading", { level: 1 })).toBeFocused();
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
  await expect(page).toHaveTitle("Bibliothèque · kipitshare");
  await page.getByRole("navigation", { name: "Principal" }).getByRole("link", { name: "Partages", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Partages", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Partages · kipitshare");
});

// The sidebar, on phones the More panel, says which release runs and who is signed in, whose menu signs out.
test("the sidebar shows the version and the user's menu", async ({ page, account, phone }) => {
  await page.goto("/");
  if (phone) await mainNav(page).getByRole("button", { name: "More" }).click();
  await expect(page.getByText(/^v\d+\.\d+\.\d+$/)).toBeVisible();
  const user = page.getByRole("button", { name: /, account menu$/ });
  await expect(user).toContainText(account.email);
  await user.click();
  await page.getByRole("menuitem", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
  await expect(page).toHaveTitle("kipitshare");
});
