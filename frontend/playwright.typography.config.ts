import { defineConfig } from "@playwright/test";
import base from "./playwright.config";

// Owned fixture server: do not reuse or restart an operating collector console.
export default defineConfig({
  ...base,
  outputDir: "../artifacts/typography-20261116/browser",
  workers: 2,
  use: { ...base.use, baseURL: "http://127.0.0.1:9269", video: "off" },
  webServer: {
    command: process.env.NOC_TYPE_PRODUCTION === "1"
      ? "./node_modules/.bin/vite preview --host 127.0.0.1 --port 9269"
      : "npm run dev -- --host 127.0.0.1 --port 9269",
    url: "http://127.0.0.1:9269", reuseExistingServer: false, timeout: 30_000,
  },
});
