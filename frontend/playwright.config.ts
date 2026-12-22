import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  // Los tests de sesión comparten cuenta, pero cada login abre su propia familia de refresh.
  // El límite de login (5 por 15 min, por email e IP) cuenta fallos y también intentos en vuelo (ratelimit.go): con 5 logins simultáneos de la misma cuenta se dispara.
  // Por eso workers fijo en 4: el automático (la mitad de los núcleos, 6 en local) puede dejar 6 logins en vuelo y el 429 corta el login (issue 290).
  // Con 4 workers hay como mucho 4 logins en vuelo y el login fallido de auth.spec.ts suma 1 al IP: ningún login ve 5 entre fallos y en vuelo.
  // Eso vale solo con un login fallido real por ventana de 15 min y por proceso de API: correr `npm run e2e` de nuevo contra la misma API puede dar 429.
  fullyParallel: true,
  workers: 4,
  use: {
    baseURL: process.env.E2E_BASE_URL ?? "http://localhost:5173",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
