import type { Locator, Page, Route } from "@playwright/test";

import { expect, navTo, openSettings, test } from "./fixtures";

// Pictures come from kipitid, which the suite's fake provider isn't: the API's answers are given one here.
const jpeg = Buffer.from(
  "/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAAMCAgICAgMCAgIDAwMDBAYEBAQEBAgGBgUGCQgKCgkICQkKDA8MCgsOCwkJDRENDg8QEBEQCgwSExIQEw8QEBD/yQALCAABAAEBAREA/8wABgAQEAX/2gAIAQEAAD8A0s8g/9k=",
  "base64",
);
const withPicture = (json: object) => ({ ...json, picture: "v1" });

async function change(page: Page, path: string, to: (json: never) => unknown) {
  await page.route(path, async (route: Route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: to((await res.json()) as never) });
  });
}

/** The pictures shown in el: those that loaded, not the generated avatars. */
const shown = (el: Locator) =>
  el.locator('img[src^="/api/social/people/"]').evaluateAll((imgs) => imgs.filter((i) => (i as HTMLImageElement).naturalWidth > 0 && i.checkVisibility()).length);

test("pictures show on the account page and in the admins' people", async ({ admin, phone }) => {
  await admin.route("**/api/social/people/*/picture?v=v1", (route) => route.fulfill({ contentType: "image/jpeg", body: jpeg }));
  await change(admin, "**/api/auth/state", (s: { user: object }) => ({ ...s, user: withPicture(s.user) }));
  await change(admin, "**/api/admin/users", (us: object[]) => us.map(withPicture));
  await admin.goto("/");
  await openSettings(admin);
  await expect.poll(() => shown(admin.getByRole("main"))).toBe(1);
  if (!phone) await expect.poll(() => shown(admin.getByRole("button", { name: /Admin/ }))).toBe(1); // the sidebar's
  await navTo(admin, "People");
  await expect(admin.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  await expect.poll(() => shown(admin.getByRole("main"))).toBeGreaterThan(0);
});

test("a picture that can't be had leaves the generated avatar", async ({ page, account: _ }) => {
  await change(page, "**/api/auth/state", (s: { user: object }) => ({ ...s, user: withPicture(s.user) }));
  const refused = page.waitForResponse(/\/picture\?v=v1$/);
  await page.goto("/settings");
  expect((await refused).status()).toBe(404); // the server's own answer without kipitid
  await expect(page.getByRole("main").getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await expect.poll(() => shown(page.getByRole("main"))).toBe(0);
});

test("the generated avatar is drawn from the id at kipitid, not the one here", async ({ page, account }) => {
  const face = page.getByRole("main").getByText(account.name, { exact: true }).first().locator("../..").locator("svg");
  const faceOf = async (ids: object) => {
    await page.unroute("**/api/auth/state");
    await change(page, "**/api/auth/state", (s: { user: object }) => ({ ...s, user: { ...s.user, ...ids } }));
    await page.goto("/settings");
    return face.innerHTML();
  };
  const elsewhere = await faceOf({ avatarId: "sub-ana" });
  expect(await faceOf({ id: "another", avatarId: "sub-ana" })).toBe(elsewhere);
  expect(await faceOf({})).not.toBe(elsewhere);
});
