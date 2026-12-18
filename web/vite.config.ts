import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

const api = process.env.AID_API ?? "http://localhost:8090";

export default defineConfig({
  plugins: [react()],
  server: { port: 5173, proxy: { "/api": api, "/tiles": api } },
  build: { chunkSizeWarningLimit: 900 },
  test: { environment: "jsdom", globals: true, setupFiles: ["./src/test-setup.ts"] },
});