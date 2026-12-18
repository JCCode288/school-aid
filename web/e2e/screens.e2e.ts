import { mkdirSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { staff, student } from "./accounts";

const shots = "test-results/screens";
mkdirSync(shots, { recursive: true });

async function signIn(page: Page, path: string, who: { login: string; password: string }) {
  await page.goto(path);
  await page.locator("#login").fill(who.login);
  await page.locator("#password").fill(who.password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
}

async function problems(page: Page) {
  return page.evaluate(() => {
    const out: string[] = [];
    const name = (e: Element) => `${e.tagName.toLowerCase()}[${(e.textContent ?? "").trim().replace(/\s+/g, " ").slice(0, 28)}]`;
    const stacked = (e: Element) => {
      const r = e.getBoundingClientRect();
      const s = getComputedStyle(e);
      return r.height > 0 && r.width > 0 && s.display !== "none" && s.display !== "inline" && s.position !== "absolute" && s.position !== "fixed" && s.visibility !== "hidden";
    };
    for (const parent of document.querySelectorAll("main, section, form, fieldset, li, dialog, header, footer")) {
      const kids = [...parent.children].filter(stacked);
      for (let i = 1; i < kids.length; i++) {
        const a = kids[i - 1].getBoundingClientRect();
        const b = kids[i].getBoundingClientRect();
        const overlap = Math.min(a.right, b.right) - Math.max(a.left, b.left);
        const below = b.top >= a.bottom - 1;
        if (below && overlap > Math.min(a.width, b.width) * 0.5 && b.top - a.bottom < 2) out.push(`touching: ${name(kids[i - 1])} / ${name(kids[i])}`);
      }
    }
    const root = document.documentElement;
    if (root.scrollWidth > root.clientWidth + 1) out.push(`page is wider than the screen: ${root.scrollWidth} > ${root.clientWidth}`);
    return out;
  });
}

async function check(page: Page, name: string, found: string[]) {
  await page.waitForTimeout(700);
  await page.screenshot({ path: `${shots}/${name}.png`, fullPage: true });
  for (const p of await problems(page)) found.push(`${name}: ${p}`);
}

const officePages: [string, string][] = [
  ["queue", "/antrean"], ["visits", "/kunjungan"], ["approvals", "/persetujuan"], ["results", "/hasil"],
  ["settings-users", "/pengaturan/pengguna"], ["settings-students", "/pengaturan/siswa"], ["settings-periods", "/pengaturan/periode"],
  ["settings-evidence", "/pengaturan/bukti"], ["settings-questions", "/pengaturan/pertanyaan"], ["settings-workflows", "/pengaturan/penyetuju"],
  ["settings-formulas", "/pengaturan/rumus"], ["settings-consent", "/pengaturan/persetujuan"],
];

for (const [size, viewport] of [["desktop", { width: 1280, height: 900 }], ["phone", { width: 390, height: 844 }]] as const) {
  test(`backoffice screens at ${size} size have no touching blocks`, async ({ page }) => {
    await page.setViewportSize(viewport);
    await signIn(page, "/petugas", staff);
    await page.getByRole("link", { name: "Periksa" }).first().waitFor();
    const found: string[] = [];
    for (const [name, path] of officePages) {
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      await check(page, `${size}-${name}`, found);
    }
    await page.goto("/antrean");
    await page.getByRole("link", { name: "Periksa" }).first().click();
    await page.getByText("Skor").first().waitFor();
    await page.waitForLoadState("networkidle");
    await check(page, `${size}-case`, found);
    expect(found).toEqual([]);
  });
}

test("applicant screens at phone size have no touching blocks", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const found: string[] = [];
  await page.goto("/");
  await check(page, "phone-login", found);
  await signIn(page, "/", student);
  await page.getByRole("button", { name: /Mulai|Lanjutkan/ }).waitFor();
  await check(page, "phone-home", found);
  for (let n = 1; n <= 6; n++) {
    await page.goto(`/isi/${n}`);
    await page.waitForLoadState("networkidle");
    await check(page, `phone-step-${n}`, found);
  }
  expect(found).toEqual([]);
});
