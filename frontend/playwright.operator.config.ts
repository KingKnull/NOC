import { defineConfig } from "@playwright/test";
import config from "./playwright.config";

// Keep disposable browser fixtures off the locally configured collector port.
export default defineConfig({
  ...config,
  testMatch: /operator-exploration\.spec\.ts/,
  outputDir: "../artifacts/playwright-operator",
  use: { ...config.use, baseURL: "http://127.0.0.1:9263" },
  webServer: {
    command: "npm run dev -- --host 127.0.0.1 --port 9263",
    url: "http://127.0.0.1:9263", reuseExistingServer: false, timeout: 30_000,
  },
});
