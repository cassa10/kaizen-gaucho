import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  // Los tests de sesión comparten cuenta, pero cada login abre su propia familia de refresh.
  // El límite de login (5 por 15 min, por email e IP) cuenta fallos y también intentos en vuelo (ratelimit.go): con 5 logins simultáneos de la misma cuenta se dispara.
  fullyParallel: true,
  use: {
    baseURL: process.env.E2E_BASE_URL ?? "http://localhost:5173",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
