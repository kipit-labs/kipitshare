import { readFile } from "node:fs/promises";
import type { Page } from "@playwright/test";

import { MAIL_APP, MAILBOX, SETUP_TOKEN } from "../playwright.config";
import { ADMIN, expect, PASSWORD } from "./fixtures";

export const address = () => `e2e-${crypto.randomUUID()}@e2e.test`;

/** The last email to address, "" before one came. Its text is quoted-printable: long lines are cut by "=", and "=" itself
 * is "=3D". */
export const mailTo = (address: string): Promise<string> =>
  readFile(`${MAILBOX}/${address}`, "utf8").then((m) => m.replace(/=\n/g, "").replaceAll("=3D", "="), () => "");

/** The page of the link in the last email to address, once one has come. */
export async function linkMailedTo(address: string): Promise<string> {
  const link = async () => /https?:\/\/\S+/.exec(await mailTo(address))?.[0] ?? "";
  await expect.poll(link, { message: `an email to ${address}` }).not.toBe("");
  const url = new URL(await link());
  return MAIL_APP + url.pathname + url.hash;
}

/** Signs up on MAIL_APP with email: the link mailed to it finishes the account. */
export async function signUp(page: Page, email: string) {
  // Its server's admin, made by whichever project comes first.
  const setup = await page.request.post(`${MAIL_APP}/api/auth/setup`, {
    data: { setupToken: SETUP_TOKEN, email: ADMIN, name: "Admin", password: PASSWORD },
  });
  expect([201, 400]).toContain(setup.status());
  await page.context().clearCookies();
  const res = await page.request.post(`${MAIL_APP}/api/auth/register`, { data: { email, name: "Di", password: PASSWORD } });
  expect(res.status()).toBe(202);
}
