import { defineConfig } from "@playwright/test";
import base from "./playwright.config";

// Screenshot/trace evidence works with system Chrome without Playwright's
// separately downloaded ffmpeg. The normal suite keeps video recording.
export default defineConfig({
  ...base,
  outputDir: `${process.env.NOC_DASHBOARD_AUDIT_DIR || "../artifacts/dashboard-audit"}/browser`,
  use: { ...base.use, video: "off" },
});
