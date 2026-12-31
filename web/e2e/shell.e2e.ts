import { adminAPI, expect, home, mainNav, navTo, openSettings, test, unfold } from "./fixtures";

// From 768px a sidebar (icons only until 1024px); on phones a tab bar with Library, Shares and Activity, the other
// pages under More. Each page names the tab and takes the focus to its heading.
test("the shell leads to every page in both layouts", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveTitle("Library");
  await expect(page.getByRole("button", { name: "Upload", exact: true })).toBeVisible();
  const tabs = mainNav(page).getByRole("link");
  if (phone) {
    await expect(tabs).toHaveText(["Library", "Shares", "Activity"]);
    await expect(mainNav(page).getByRole("button", { name: "More" })).toBeVisible();
  } else {
    // What sets the app up is folded, until opened.
    await expect(tabs).toHaveText(["Library", "Shares", "Activity"]);
    await unfold(mainNav(page));
    await expect(tabs).toHaveText(["Library", "Shares", "Activity", "API tokens"]);
  }

  for (const name of ["Shares", "Activity", "API tokens"]) {
    await navTo(page, name);
    await expect(page.getByRole("heading", { name, level: 1 })).toBeFocused();
    await expect(page).toHaveTitle(`${name}`);
    if (!phone) await expect(mainNav(page).getByRole("link", { name, exact: true })).toHaveAttribute("aria-current", "page");
  }
  await openSettings(page);
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Account");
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
  await expect(page).toHaveTitle("API tokens");

  await page.getByRole("button", { name: "New token" }).click();
  await expect(page.getByRole("dialog").getByRole("textbox")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "New token" })).toBeFocused();

  await page.goForward();
  await expect(page.getByRole("heading", { name: "Activity", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Activity");
});

// A page opened from a scrolled one shows its top, and so does a folder of the library; back and a reload return to where
// the page was. A low window, so that every page scrolls.
test("a page opens at its top and back returns to where it was", async ({ page, account: _, baseURL, phone }) => {
  await page.setViewportSize({ width: phone ? 390 : 1280, height: 330 });
  const y = () => page.evaluate(() => Math.round(scrollY));
  const scroll = async (to: number) => {
    await expect
      .poll(() => page.evaluate((to) => (scrollTo(0, to), Math.round(scrollY)), to), "the page is long enough")
      .toBe(to);
  };
  await page.goto("/settings");
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await scroll(300);
  await mainNav(page).getByRole("link", { name: "Shares", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Shares", level: 1 })).toBeFocused();
  await expect.poll(y).toBe(0);
  await page.goBack();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await expect.poll(y).toBe(300);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeAttached();
  await expect.poll(y).toBe(300);

  const api = await adminAPI(baseURL); // an empty library has no folders to show
  expect((await api.post(`/api/v1/files?name=scroll-${Date.now()}.txt`, { data: "hello" })).ok(), "upload").toBeTruthy();
  await api.dispose();
  await page.goto("/?in=films/old");
  const folder = page.getByRole("navigation", { name: "Folder path" }).getByRole("link", { name: "films" });
  await expect(folder).toBeVisible();
  await scroll(20);
  await folder.click();
  await expect(page).toHaveURL("/?in=films");
  await expect.poll(y).toBe(0);
});

// The admin's pages are behind a check of the second factor: the focus waits for their heading.
test("the admin's page takes the focus and names the tab", async ({ admin }) => {
  await admin.goto("/");
  await navTo(admin, "People");
  await expect(admin.getByRole("heading", { name: "People", level: 1 })).toBeFocused();
  await expect(admin).toHaveTitle("People");
  await navTo(admin, "Audit log");
  await expect(admin.getByRole("heading", { name: "Audit log", level: 1 })).toBeFocused();
  await expect(admin).toHaveTitle("Audit log");
  await admin.goto("/admin/invites"); // a page of its own once
  await expect(admin).toHaveURL("/admin");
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
  await expect(page).toHaveTitle("Bibliothèque");
  await page.getByRole("navigation", { name: "Principal" }).getByRole("link", { name: "Partages", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Partages", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Partages");
});

// The theme is the device's until one is picked on the account page, and stays picked.
test("the theme picked on the account page stays", async ({ page, account: _ }) => {
  await page.goto("/settings");
  await expect(page.locator("html")).toHaveClass(/light/);
  await page.getByRole("group", { name: "Theme" }).getByRole("radio", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.reload();
  await expect(page.getByRole("group", { name: "Theme" }).getByRole("radio", { name: "Dark" })).toBeChecked();
  await expect(page.locator("html")).toHaveClass(/dark/);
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

// A failure's toast slides in over the page's header: a tap on a button there must reach the button.
test("taps go through a toast on phones", async ({ page, account: _, phone }) => {
  test.skip(!phone, "from md a toast can be hovered to keep it, or swiped away");
  await page.route("**/api/v1/tokens", (route) => (route.request().method() === "POST" ? route.fulfill({ status: 500, json: {} }) : route.continue()));
  await page.goto("/tokens");
  await page.getByRole("button", { name: "New token" }).click();
  await page.getByRole("dialog").getByRole("textbox").fill("backup");
  await page.keyboard.press("Enter");
  const toast = page.getByRole("region", { name: /^Notifications/ }).getByRole("listitem");
  await expect(toast).toBeVisible();
  // An open dialog alone takes the taps.
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.locator("body")).not.toHaveCSS("pointer-events", "none");
  // Its lower edge: on the screen from the start of the slide.
  const hit = await toast.evaluate((el) => {
    const { x, width, bottom } = el.getBoundingClientRect();
    const under = document.elementFromPoint(x + width / 2, bottom - 4);
    return { onScreen: !!under, toast: el.contains(under) };
  });
  expect(hit).toEqual({ onScreen: true, toast: false });
});
