import { expect, test, type Page } from "@playwright/test";

const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");

async function signIn(page: Page, path: string) {
  await page.goto(path);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
}

// Guardamos los valores actuales para no cambiar los datos de la cuenta compartida.
test("al cambiar un paso desaparece la confirmación de la revisión", async ({ page }) => {
  await signIn(page, "/revision");
  const notice = page.getByText("Revisión guardada.", { exact: true });
  await page.getByRole("button", { name: "Guardar revisión" }).click();
  await expect(notice).toBeVisible();

  await page.getByRole("checkbox", { name: "Inbox vacío" }).click();
  await expect(notice).toBeHidden();
});

test("al editar el historial desaparece la confirmación de preferencias", async ({ page }) => {
  await signIn(page, "/configuracion");
  const form = page.getByRole("region", { name: "Preferencias" });
  const notice = form.getByText("Preferencias guardadas.", { exact: true });
  await form.getByRole("button", { name: "Guardar", exact: true }).click();
  await expect(notice).toBeVisible();

  const history = form.getByLabel("Semanas de historial");
  await history.fill((await history.inputValue()) === "6" ? "7" : "6");
  await expect(notice).toBeHidden();
});
