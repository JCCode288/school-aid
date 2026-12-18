import { expect, test } from "@playwright/test";
import { staff } from "./accounts";

test("proposals can be accepted or rejected in bulk before sending", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/petugas");
  await page.locator("#login").fill(staff.login);
  await page.locator("#password").fill(staff.password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await page.getByRole("link", { name: "Periksa" }).first().waitFor();
  await page.goto("/hasil");
  const selectAll = page.getByRole("checkbox", { name: "Pilih semua yang tampil" });
  await selectAll.waitFor();

  const rows = await page.locator("tbody tr").filter({ has: page.getByRole("checkbox") }).count();
  expect(rows).toBeGreaterThan(1);

  await selectAll.click();
  await expect(page.getByText(`${rows} dipilih`)).toBeVisible();
  await page.getByRole("button", { name: "Terima yang dipilih" }).click();
  await expect(page.getByText(`${rows} diterima, 0 tidak diterima. Periksa lalu kirim.`)).toBeVisible();
  await expect(page.getByText("dipilih", { exact: false }).filter({ hasText: /^\d+ dipilih$/ })).toHaveCount(0);

  await page.getByRole("checkbox", { name: /^Pilih / }).nth(1).click();
  await page.getByRole("button", { name: "Tolak yang dipilih" }).click();
  await expect(page.getByText(`${rows - 1} diterima, 1 tidak diterima. Periksa lalu kirim.`)).toBeVisible();

  await page.screenshot({ path: "test-results/screens/bulk-results.png", fullPage: true });
  await expect(page.getByRole("button", { name: "Usulkan ke penyetuju" })).toBeDisabled();
});
