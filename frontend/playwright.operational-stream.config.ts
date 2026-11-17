import { defineConfig } from "@playwright/test";
import base from "./playwright.config";
const port = Number(process.env.NOC_OPERATIONAL_STREAM_UI_PORT || 9269);
export default defineConfig(base, {
  // Header refresh/session lifecycle are also used by reviewed inventory.
  testMatch: ["operational-stream.spec.ts", "inventory-import.spec.ts"],
  workers: 2,
  use: { ...base.use, baseURL: `http://127.0.0.1:${port}` },
  webServer: { command: `npm run dev -- --host 127.0.0.1 --port ${port}`, url: `http://127.0.0.1:${port}`, reuseExistingServer: false, timeout: 30_000 },
});
