import { expect, test, type Page } from "@playwright/test";
import { staff, student } from "./accounts";

async function signIn(page: Page, path: string, who: { login: string; password: string }) {
  await page.goto(path);
  await page.locator("#login").fill(who.login);
  await page.locator("#password").fill(who.password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
}

test("assessor signs in, sees the queue and opens a case", async ({ page }) => {
  await signIn(page, "/petugas", staff);
  await expect(page).toHaveURL(/\/antrean/);
  await expect(page.getByRole("heading", { name: "Antrean" })).toBeVisible();
  const open = page.getByRole("link", { name: "Periksa" });
  await expect(open.first()).toBeVisible();
  await open.first().click();
  await expect(page).toHaveURL(/\/kasus\//);
  await expect(page.getByText(/Skor/).first()).toBeVisible();
});

test("assessor menu is reachable and sign-out returns to the login page", async ({ page }) => {
  await signIn(page, "/petugas", staff);
  await page.getByRole("link", { name: "Kunjungan" }).click();
  await expect(page).toHaveURL(/\/kunjungan/);
  await page.getByRole("button", { name: "Keluar", exact: true }).click();
  await expect(page.locator("#login")).toBeVisible();
});

test("applicant signs in and sees the open aid period", async ({ page }) => {
  await signIn(page, "/", student);
  await expect(page.getByText("Bantuan biaya sekolah 2027").first()).toBeVisible();
  await expect(page.getByRole("button", { name: /Mulai|Lanjutkan/ })).toBeVisible();
});

test("wrong password shows an Indonesian message, not a server message", async ({ page }) => {
  await signIn(page, "/petugas", { login: staff.login, password: "salah-salah-salah" });
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(page.getByRole("alert")).not.toContainText(/invalid|unauthorized|error/i);
});

test("an applicant cannot open the backoffice", async ({ page }) => {
  await signIn(page, "/", student);
  await page.goto("/antrean");
  await expect(page.getByRole("heading", { name: "Antrean" })).toHaveCount(0);
});
test("the app shell opens again without a network after one visit", async ({ page, context }) => {
  await page.goto("/");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await context.setOffline(true);
  await page.reload();
  await expect(page.locator("#login")).toBeVisible();
  await context.setOffline(false);
});