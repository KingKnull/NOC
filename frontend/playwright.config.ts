import { defineConfig, devices } from "@playwright/test";

const port = Number(process.env.NOC_UI_PORT || 9258);
const production = process.env.NOC_UI_PRODUCTION === "1";
const isolated = Boolean(process.env.NOC_UI_PORT) || production || Boolean(process.env.CI);
const externalURL = process.env.NOC_UI_BASE_URL;
const baseURL = externalURL || `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: "./e2e",
  outputDir: process.env.NOC_UI_OUTPUT_DIR || "../artifacts/playwright",
  timeout: 30_000,
  expect: { timeout: 5_000 },
  fullyParallel: true,
  workers: process.env.CI ? 2 : undefined,
  reporter: process.env.CI ? "line" : "list",
  use: {
    baseURL,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: process.env.NOC_UI_VIDEO === "off" ? "off" : "retain-on-failure",
    launchOptions: process.env.NOC_CHROME_BIN ? { executablePath: process.env.NOC_CHROME_BIN } : {},
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "firefox", use: { ...devices["Desktop Firefox"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
  ],
  webServer: externalURL
    ? undefined
    : {
        command: production
          ? `./node_modules/.bin/vite preview --host 127.0.0.1 --port ${port}`
          : `npm run dev -- --host 127.0.0.1 --port ${port}`,
        url: baseURL,
        reuseExistingServer: !isolated,
        timeout: 30_000,
      },
});
