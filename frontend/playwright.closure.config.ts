import { defineConfig } from "@playwright/test";
import config from "./playwright.config";
export default defineConfig({
  ...config, testMatch: /incident-closure\.spec\.ts/,
  outputDir: "../artifacts/playwright-closure",
  use: { ...config.use, baseURL: "http://127.0.0.1:9266" },
  webServer: { command: "npm run dev -- --host 127.0.0.1 --port 9266", url: "http://127.0.0.1:9266", reuseExistingServer: false, timeout: 30000 },
});
