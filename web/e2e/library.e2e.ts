import type { Page } from "@playwright/test";

import { expect, home, test } from "./fixtures";

/**
 * Holds the PATCHes numbered in `which` (1 is the first) until released, then drops them as a broken connection
 * would: the test pauses or reloads while one is in flight, whatever the speed of the machine.
 */
async function holdPatches(page: Page, which: number[]) {
  let n = 0;
  const signal = () => {
    let resolve = () => {};
    const promise = new Promise<void>((r) => (resolve = r));
    return { promise, resolve };
  };
  const arrived = which.map(signal);
  const released = which.map(signal);
  await page.route("**/api/v1/uploads/*", async (route) => {
    const i = route.request().method() === "PATCH" ? which.indexOf(++n) : -1;
    if (i < 0) return route.continue();
    arrived[i].resolve();
    await released[i].promise;
    await route.abort("connectionreset").catch(() => {}); // the page may have given up on it already
  });
  return { arrived: (i: number) => arrived[i].promise, release: (i: number) => released[i].resolve() };
}

// The server takes 1 MiB per PATCH here (KIPITSHARE_CHUNK_MAX in playwright.config.ts): this file goes in four.
const file = (name: string) => ({ name, mimeType: "application/octet-stream", buffer: Buffer.alloc(3 * 1024 * 1024 + 5, 7) });

// An upload paused, resumed, cut by a reload, then picked again goes on from where the server stopped, lands in the
// library, and is deleted from there.
test("an upload pauses, resumes after a reload, and lands in the library", async ({ page, account: _, phone }, info) => {
  const name = `holiday-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.bin`;
  const held = await holdPatches(page, [2, 3]);
  await expect(home(page)).toBeVisible();
  const picker = page.getByLabel("Upload", { exact: true });

  await picker.setInputFiles(file(name));
  await held.arrived(0);
  await page.getByRole("button", { name: `Pause ${name}` }).click();
  await expect(page.getByText(/^Paused at 1(\.0)? MB of 3\.1 MB$/)).toBeVisible();
  held.release(0);

  await page.getByRole("button", { name: `Resume ${name}` }).click();
  await held.arrived(1);
  await page.reload();
  held.release(1);
  await expect(page.getByText(/^Stopped at 1(\.0)? MB of 3\.1 MB\. Pick the same file to go on\.$/)).toBeVisible();
  await expect(page.getByRole("button", { name: `Pick ${name} again to go on` })).toBeVisible();

  await picker.setInputFiles(file(name));
  await expect(page.getByText("In the library")).toBeVisible();
  const del = page.getByRole("button", { name: `Delete ${name}` });
  await expect(del).toBeVisible();
  // a table row on desktops, a card on phones
  await expect(page.getByRole(phone ? "listitem" : "row").filter({ hasText: name })).toContainText(phone ? "3.1 MB" : /3\.1 MB.*Upload/);

  // the filter keeps the files whose name holds the text, case aside
  const filter = page.getByRole("searchbox", { name: "Filter by name" });
  await filter.fill(name.toUpperCase());
  await expect(del).toBeVisible();
  await filter.fill(`${name} and more`);
  await expect(page.getByText("No file matches this name.")).toBeVisible();
  await expect(del).toBeHidden();
  await filter.clear();

  await del.click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Delete" }).click();
  await expect(del).toBeHidden();
});

// A file dropped on the page is uploaded as a picked one is. Desktop only: phones don't drag files, and WebKit can't
// read the file entries of a drop made up by a script.
test("files dropped on the page are uploaded", async ({ page, account: _, phone }, info) => {
  test.skip(phone, "no drag and drop on phones");
  const name = `dropped-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.txt`;
  await expect(home(page)).toBeVisible();
  const dt = await page.evaluateHandle((name) => {
    const dt = new DataTransfer();
    dt.items.add(new File(["hello"], name, { type: "text/plain" }));
    return dt;
  }, name);
  await page.dispatchEvent("body", "dragenter", { dataTransfer: dt });
  await expect(page.getByText("Drop to upload to the library")).toBeVisible();
  await page.dispatchEvent("body", "drop", { dataTransfer: dt });
  await expect(page.getByRole("button", { name: `Delete ${name}` })).toBeVisible();
});
