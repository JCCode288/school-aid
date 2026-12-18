import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { staff, student } from "./accounts";

async function signIn(page: Page, path: string, who: { login: string; password: string }) {
  await page.goto(path);
  await page.locator("#login").fill(who.login);
  await page.locator("#password").fill(who.password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
}

async function seriousViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
  return violations.filter((v) => v.impact === "serious" || v.impact === "critical").map((v) => `${v.id}: ${v.nodes.length} element(s)`);
}

test("applicant sign-in page has no serious accessibility problems", async ({ page }) => {
  await page.goto("/");
  await expect(page.locator("#login")).toBeVisible();
  expect(await seriousViolations(page)).toEqual([]);
});

test("applicant home has no serious accessibility problems", async ({ page }) => {
  await signIn(page, "/", student);
  await expect(page.getByRole("button", { name: /Mulai|Lanjutkan/ })).toBeVisible();
  expect(await seriousViolations(page)).toEqual([]);
});

test("assessor queue has no serious accessibility problems", async ({ page }) => {
  await signIn(page, "/petugas", staff);
  await expect(page.getByRole("link", { name: "Periksa" }).first()).toBeVisible();
  expect(await seriousViolations(page)).toEqual([]);
});