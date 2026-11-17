import { defineConfig } from "@playwright/test";
import base from "./playwright.config";
const port = Number(process.env.NOC_TOPOLOGY_UI_PORT || 9270);
export default defineConfig(base, {
  testMatch: "topology.spec.ts", workers: 2,
  outputDir: "../artifacts/playwright-topology",
  use: { ...base.use, baseURL: `http://127.0.0.1:${port}` },
  webServer: { command: `npm run dev -- --host 127.0.0.1 --port ${port}`, url: `http://127.0.0.1:${port}`, reuseExistingServer: false, timeout: 30_000 },
});
