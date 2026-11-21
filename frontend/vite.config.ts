import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

export default defineConfig({
  plugins: [svelte()],
  server: {
    port: Number(process.env.NOC_UI_PORT || 9258),
    strictPort: true,
    proxy: {
      "/api": { target: process.env.NOC_API_URL || "http://127.0.0.1:8728" },
      "/auth": { target: process.env.NOC_API_URL || "http://127.0.0.1:8728" },
      "/health": { target: process.env.NOC_API_URL || "http://127.0.0.1:8728" },
    },
  },
  build: {
    sourcemap: false,
    target: "es2022",
  },
});
