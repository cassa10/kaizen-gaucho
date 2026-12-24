import { expect, test } from "@playwright/test";

// Credenciales solo por variables de entorno: nunca en el repo.
const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
const hasCredentials = email !== "" && password !== "";
// En CI no se saltea: sin credenciales el flujo de Para leer tiene que fallar.
if (!hasCredentials && process.env.CI) {
  throw new Error("Faltan E2E_EMAIL o E2E_PASSWORD: en CI el E2E de Para leer no se saltea.");
}

test("Aprendizaje: guardar, puntuar, filtrar y eliminar una lectura", async ({ page }) => {
  test.skip(!hasCredentials, "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  // El título único aísla el test de las lecturas que ya tenga la cuenta.
  const title = `Lectura E2E ${String(Date.now())}`;
  const button = (label: string | RegExp, exact = false) =>
    page.getByRole("button", { name: label, exact });
  const dialog = page.getByRole("dialog");
  const row = page.getByRole("listitem").filter({ hasText: title });

  await page.goto("/aprendizaje");
  await expect(page).toHaveURL(/\/aprendizaje\/para-leer$/);
  await button("Nueva lectura").click();
  await dialog.getByLabel("Título").fill(title);
  await dialog.getByLabel("Enlace (opcional)").fill("example.com");
  await button("Guardar lectura").click();
  await expect(dialog.getByRole("alert")).toHaveText(
    "El enlace tiene que empezar con http:// o https://.",
  );
  await dialog.getByLabel("Enlace (opcional)").fill("https://www.example.com/a");
  await button("Guardar lectura").click();
  await expect(dialog).toHaveCount(0);
  await expect(
    row.getByRole("link", { name: "example.com (se abre en otra pestaña)" }),
  ).toBeVisible();

  await button(`Editar «${title}»`).click();
  await dialog.getByRole("radio", { name: "Leída" }).check();
  await dialog.getByRole("radio", { name: "4 de 5" }).check();
  await button("Guardar cambios").click();
  await expect(dialog).toHaveCount(0);
  await expect(row).toContainText("4 de 5");

  await button(/^Sin empezar \d+$/).click();
  await expect(row).toHaveCount(0);
  await button(/^Leídas \d+$/).click();
  await expect(row).toHaveCount(1);

  await button(`Editar «${title}»`).click();
  await button("Quitar puntaje").click();
  await button("Guardar cambios").click();
  await expect(dialog).toHaveCount(0);
  await expect(row).toContainText("Sin puntaje");

  await button(`Editar «${title}»`).click();
  await button("Eliminar", true).click();
  await expect(dialog.getByRole("heading", { name: `¿Eliminar «${title}»?` })).toBeVisible();
  await button("Eliminar lectura", true).click();
  await expect(dialog).toHaveCount(0);
  await expect(row).toHaveCount(0);
});
