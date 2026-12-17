import { expect, test } from "@playwright/test";

const credit = "Creado por jocasforge - Jose Cassano";

test("sin sesión, la home muestra el login con el crédito al pie", async ({ page }) => {
  await page.goto("/");

  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByText("Kaizen Gaucho", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Entrá a tu espacio" })).toBeVisible();
  await expect(page.getByRole("contentinfo")).toContainText(credit);
  await expect(page.getByRole("contentinfo")).not.toContainText("Versión de la API");
});

test("la API informa su versión", async ({ request }) => {
  const health = await request.get("/api/v1/health");
  expect(health.ok()).toBeTruthy();
  const { version } = (await health.json()) as { version: string };
  expect(version).toMatch(/\S/);
});

test("sin sesión, volver desde el 404 lleva al acceso sin navegación privada", async ({ page }) => {
  await page.goto("/ruta-inexistente");
  await expect(page.getByRole("heading", { name: /No encontramos esta página/ })).toBeVisible();
  await expect(page.getByRole("navigation")).toHaveCount(0);
  await expect(page.getByRole("radio")).toHaveCount(0);
  await expect(page.getByRole("contentinfo")).toContainText(credit);
  await expect(page.getByRole("contentinfo")).not.toContainText("Versión de la API");
  await page.getByRole("link", { name: "Volver al inicio" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByRole("navigation")).toHaveCount(0);
});

test("Sistema sigue al dispositivo en acceso y 404", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByRole("radio", { name: "Sistema" })).toBeChecked();
  const background = () => page.evaluate<string>("getComputedStyle(document.body).backgroundColor");
  for (const path of ["/login", "/ruta-inexistente"]) {
    await page.emulateMedia({ colorScheme: "light" });
    await page.goto(path);
    await expect(page.getByRole("heading").first()).toBeVisible();
    const light = await background();
    await page.emulateMedia({ colorScheme: "dark" });
    await expect.poll(background).not.toBe(light);
    await page.emulateMedia({ colorScheme: "light" });
    await expect.poll(background).toBe(light);
  }
});
