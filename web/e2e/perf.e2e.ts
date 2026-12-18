import { readdirSync, readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";
import { expect, test } from "@playwright/test";
import { school, staff } from "./accounts";

const budget = { entryGzipKb: 200, queueApiP95Ms: 300, queueScreenMs: 3000, mapConfigP95Ms: 100 };

const p95 = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.ceil(xs.length * 0.95) - 1];

test("the entry bundle stays inside its size budget", () => {
  const dir = "dist/assets";
  const entry = readdirSync(dir).find((f) => /^index-.*\.js$/.test(f));
  expect(entry, "built entry file in web/dist").toBeTruthy();
  const kb = gzipSync(readFileSync(`${dir}/${entry}`)).length / 1024;
  test.info().annotations.push({ type: "entry bundle gzip", description: `${kb.toFixed(1)} KB (budget ${budget.entryGzipKb})` });
  console.log(`entry bundle gzip: ${kb.toFixed(1)} KB, budget ${budget.entryGzipKb}`);
  expect(kb).toBeLessThan(budget.entryGzipKb);
});

test("the queue and map-config answer inside their time budgets", async ({ request }) => {
  const login = await request.post("/api/auth/login", { data: { school, login: staff.login, password: staff.password } });
  const headers = { Authorization: `Bearer ${((await login.json()) as { access_token: string }).access_token}` };
  const periods = (await (await request.get("/api/periods", { headers })).json()) as { items?: { id: string }[] };
  const period = periods.items?.[0]?.id;
  expect(period).toBeTruthy();

  const time = async (path: string, runs = 20) => {
    const took: number[] = [];
    for (let i = 0; i < runs; i++) {
      const start = performance.now();
      const res = await request.get(path, { headers });
      expect(res.ok(), path).toBeTruthy();
      took.push(performance.now() - start);
    }
    return p95(took);
  };
  const queue = await time(`/api/queue?period=${period}`);
  const config = await time("/api/map-config");
  console.log(`queue p95: ${queue.toFixed(0)} ms (budget ${budget.queueApiP95Ms}); map-config p95: ${config.toFixed(0)} ms (budget ${budget.mapConfigP95Ms})`);
  expect(queue).toBeLessThan(budget.queueApiP95Ms);
  expect(config).toBeLessThan(budget.mapConfigP95Ms);
});

test("the queue screen is usable inside its time budget after sign-in", async ({ page }) => {
  await page.goto("/petugas");
  await page.locator("#login").fill(staff.login);
  await page.locator("#password").fill(staff.password);
  const start = Date.now();
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await page.getByRole("link", { name: "Periksa" }).first().waitFor();
  const took = Date.now() - start;
  console.log(`sign-in to a usable queue: ${took} ms (budget ${budget.queueScreenMs})`);
  expect(took).toBeLessThan(budget.queueScreenMs);
});
