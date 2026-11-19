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
  build: {
    sourcemap: false,
    target: "es2022",
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (
            id.includes("node_modules/react-dom") ||
            id.includes("node_modules/react/") ||
            id.includes("node_modules/scheduler")
          ) {
            return "react-vendor";
          }
          return undefined;
        },
      },
    },
  },
});
