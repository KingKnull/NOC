import { defineConfig } from "@playwright/test";
import base from "./playwright.typography.config";
const port = Number(process.env.NOC_TOPOLOGY_TYPE_PORT || 9273);
export default defineConfig(base, {
  testMatch: "dashboard-audit.spec.ts", grep: /(audit|typography) Topology:/,
  outputDir: "../artifacts/playwright-topology-typography",
  use: { ...base.use, baseURL: `http://127.0.0.1:${port}` },
  webServer: { command: `./node_modules/.bin/vite preview --host 127.0.0.1 --port ${port}`, url: `http://127.0.0.1:${port}`, reuseExistingServer: false, timeout: 30_000 },
});
