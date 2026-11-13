import { defineConfig } from "vite";

export default defineConfig({
  esbuild: { jsx: "automatic" },
  server: {
    port: Number(process.env.NOC_UI_PORT || 9258),
    strictPort: true,
    proxy: {
      "/api": { target: process.env.NOC_API_URL || "http://127.0.0.1:8728" },
      "/auth": { target: process.env.NOC_API_URL || "http://127.0.0.1:8728" },
      "/health": { target: process.env.NOC_API_URL || "http://127.0.0.1:8728" },
    },
  },
  build: { sourcemap: false, target: "es2022" },
});
