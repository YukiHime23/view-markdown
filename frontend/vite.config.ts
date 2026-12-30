import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: "./",
  build: {
    outDir: "dist",
    emptyOutDir: true,
    rollupOptions: {
      output: {
        manualChunks(id) {
          const normalized = id.replace(/\\/g, "/");
          if (
            normalized.includes("vite/preload-helper") ||
            normalized.includes("commonjsHelpers") ||
            normalized.includes("/node_modules/react/") ||
            normalized.includes("/node_modules/react-dom/") ||
            normalized.includes("/node_modules/scheduler/")
          ) {
            return "vendor-react";
          }
          if (
            normalized.includes("/node_modules/@codemirror/") ||
            normalized.includes("/node_modules/@lezer/")
          ) {
            return "vendor-codemirror";
          }
          if (normalized.includes("/node_modules/katex/")) {
            return "vendor-katex";
          }
          if (normalized.includes("/node_modules/mermaid/")) {
            return "vendor-mermaid";
          }
          return undefined;
        }
      }
    }
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    css: true
  }
});
