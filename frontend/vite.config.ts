import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import { searchForWorkspaceRoot } from "vite";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/api": process.env.KAIZEN_API_PROXY ?? "http://localhost:8080",
    },
    fs: {
      // The logo lives in assets/brand, outside frontend/.
      allow: [
        searchForWorkspaceRoot(process.cwd()),
        fileURLToPath(new URL("../assets/brand", import.meta.url)),
      ],
    },
  },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["./src/test/setup.ts"],
  },
});
