import { expect, navTo, openSettings, PASSWORD, test } from "./fixtures";

// What the dialogs say stays, cmd/kipitshare/journey_gone_test.go proves; here, that they say it, in both languages.
test("deleting an account says what stays, and signs out", async ({ page, account }) => {
  await openSettings(page);
  const main = page.getByRole("main");
  await expect(main.getByText("The files and folders, your shares and the activity stay")).toBeVisible();
  await main.getByRole("radio", { name: "Français" }).click();
  await expect(main.getByText("Les fichiers et les dossiers, vos partages et l'activité restent")).toBeVisible();
  await main.getByRole("button", { name: "Supprimer mon compte" }).click();
  const dialog = page.getByRole("dialog", { name: "Supprimer votre compte ?" });
  await expect(dialog.getByText("les liens que vous avez partagés continuent de fonctionner")).toBeVisible();
  await dialog.getByLabel("Mot de passe").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Supprimer définitivement" }).click();
  await expect(dialog).toBeHidden();
  expect((await page.request.post("/api/auth/login", { data: { email: account.email, password: PASSWORD } })).status()).toBe(401);
});

test("an admin removing someone reads what stays", async ({ admin, account }) => {
  await admin.goto("/");
  await navTo(admin, "Members and invites");
  await admin.getByRole("searchbox", { name: "Search by name or email" }).fill(account.email);
  await admin.getByRole("button", { name: `Actions for ${account.name}` }).filter({ visible: true }).click();
  await admin.getByRole("menuitem", { name: "Delete account" }).click();
  const dialog = admin.getByRole("dialog", { name: `Delete ${account.name}'s account?` });
  await expect(dialog.getByText("their links go on working")).toBeVisible();
});
