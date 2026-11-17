import { defineConfig, devices } from "@playwright/test";
const attempt = process.env.ATLAS_UX_ATTEMPT || "final";
export default defineConfig({
  testDir: "./e2e", outputDir: `../artifacts/operator-ux-20261117/browser/${attempt}`,
  timeout: 30_000, expect: { timeout: 5_000 }, fullyParallel: true, workers: 2,
  reporter: [["line"], ["json", { outputFile: `../artifacts/operator-ux-20261117/browser-${attempt}.json` }]],
  use: { colorScheme: "dark", baseURL: "http://127.0.0.1:9264", trace: "retain-on-failure", screenshot: "only-on-failure", launchOptions: { executablePath: "/usr/bin/google-chrome" } },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: { command: "node node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 9264 --strictPort", url: "http://127.0.0.1:9264", reuseExistingServer: false, timeout: 30_000 },
});
