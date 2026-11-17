import { defineConfig } from "@playwright/test";
import base from "./playwright.config";

// This request/lifecycle suite uses a dedicated development listener. It must
// never reuse or stop the operator's existing frontend or backend services.
const port = Number(process.env.NOC_INVENTORY_UI_PORT || 9268);
export default defineConfig(base, {
  testMatch: "inventory-import.spec.ts",
  workers: 2,
  use: { ...base.use, baseURL: `http://127.0.0.1:${port}` },
  webServer: {
    command: `npm run dev -- --host 127.0.0.1 --port ${port}`,
    url: `http://127.0.0.1:${port}`,
    reuseExistingServer: false,
    timeout: 30_000,
  },
});
