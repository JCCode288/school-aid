import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "e2e",
  testMatch: "*.e2e.ts",
  fullyParallel: false,
  workers: 1,
  reporter: "list",
  use: { baseURL: process.env.E2E_BASE_URL ?? "http://localhost:8091", trace: "retain-on-failure" },
  projects: [{ name: "phone", use: { browserName: "chromium", viewport: { width: 390, height: 844 } } }],
});