import { expect, test } from "@playwright/test";

// Credenciales solo por variables de entorno: nunca en el repo.
const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
const hasCredentials = email !== "" && password !== "";
// En CI no se saltea: sin credenciales el flujo de Recursos tiene que fallar.
if (!hasCredentials && process.env.CI) {
  throw new Error("Faltan E2E_EMAIL o E2E_PASSWORD: en CI el E2E de Recursos no se saltea.");
}

test("Aprendizaje: crear, editar, archivar, reactivar y eliminar un recurso", async ({ page }) => {
  test.skip(!hasCredentials, "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  // El nombre único aísla el test de los recursos que ya tenga la cuenta.
  const stamp = String(Date.now());
  const name = `Recurso E2E ${stamp}`;
  const edited = `${name} editado`;
  const button = (label: string | RegExp, exact = false) =>
    page.getByRole("button", { name: label, exact });
  const dialog = page.getByRole("dialog");
  const card = (title: string) => page.getByRole("link", { name: new RegExp(title) });

  await page.goto("/aprendizaje");
  await expect(page).toHaveURL(/\/aprendizaje\/para-leer$/);
  await page.getByRole("link", { name: "Recursos", exact: true }).click();
  await expect(page).toHaveURL(/\/aprendizaje\/recursos$/);
  await button("Nuevo recurso").click();
  await dialog.getByLabel("Nombre").fill(name);
  await dialog.getByLabel("Descripción (opcional)").fill("Para probar el alta");
  await button("Crear recurso").click();
  await expect(dialog).toHaveCount(0);
  await card(name).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

  await button("Editar", true).click();
  await dialog.getByLabel("Nombre").fill(edited);
  await button("Guardar cambios").click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 1, name: edited })).toBeVisible();

  await button("Más acciones").click();
  await button("Archivar recurso").click();
  await page.getByRole("link", { name: "Recursos", exact: true }).click();
  await expect(page).toHaveURL(/\/aprendizaje\/recursos$/);
  const row = page.getByRole("listitem").filter({ hasText: edited });
  await row.getByRole("button", { name: "Volver a activar" }).click();
  await expect(row.getByRole("button", { name: "Volver a activar" })).toHaveCount(0);
  await expect(card(edited)).toBeVisible();

  await card(edited).click();
  await button("Más acciones").click();
  await button("Eliminar recurso").click();
  await expect(dialog.getByRole("heading", { name: `¿Eliminar «${edited}»?` })).toBeVisible();
  await dialog.getByRole("button", { name: "Eliminar recurso", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page).toHaveURL(/\/aprendizaje\/recursos$/);
  await expect(card(name)).toHaveCount(0);
});
