import { expect, test } from "@playwright/test";

test("muestra la carga inicial mientras espera el JS y la reemplaza por el login", async ({
  page,
}) => {
  // El módulo tiene una URL distinta con Vite dev y con el build de producción.
  const entry = /\/(?:src\/main\.tsx|assets\/index-[^/]+\.js)(?:\?.*)?$/;
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(entry, async (route) => {
    await held;
    await route.continue();
  });

  const loading = page.getByRole("status").filter({ hasText: "Cargando Kaizen Gaucho…" });
  const email = page.getByLabel("Email");
  try {
    await Promise.all([page.waitForRequest(entry), page.goto("/login", { waitUntil: "commit" })]);
    await expect(loading).toBeVisible();
    await expect(email).toHaveCount(0);
  } finally {
    release();
  }

  await expect(email).toBeVisible();
  await expect(loading).toHaveCount(0);
});
