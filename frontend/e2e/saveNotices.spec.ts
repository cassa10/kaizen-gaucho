import { expect, test, type Page } from "@playwright/test";

const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
// Estos tests guardan preferencias de la misma cuenta: van en orden y no en paralelo, para que un Guardar no pise al otro. "default" no salta el resto si uno falla.
test.describe.configure({ mode: "default" });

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

test("la revisión mensual se guarda, sobrevive a la recarga y no toca la semanal", async ({
  page,
}) => {
  await signIn(page, "/configuracion");
  const form = page.getByRole("region", { name: "Preferencias" });
  const weekly = form.getByRole("group", { name: "Revisión semanal" });
  const monthly = form.getByRole("group", { name: "Revisión mensual" });
  const weeklyDay = weekly.getByLabel("Día", { exact: true });
  const weeklyTime = weekly.getByLabel("Hora", { exact: true });
  const day = monthly.getByLabel("Día", { exact: true });
  const time = monthly.getByLabel("Hora", { exact: true });
  const notice = form.getByText("Preferencias guardadas.", { exact: true });
  const save = form.getByRole("button", { name: "Guardar", exact: true });

  // La cuenta es compartida: se anota lo que tiene para comparar la semanal y dejar la mensual como estaba.
  const weeklyBefore = [await weeklyDay.inputValue(), await weeklyTime.inputValue()];
  const monthlyBefore = [await day.inputValue(), await time.inputValue()];

  try {
    await day.selectOption({ label: "Último sábado" });
    await time.fill("10:00");
    await save.click();
    await expect(notice).toBeVisible();

    await page.reload();
    await expect(day).toHaveValue("last_weekday:6");
    await expect(day.locator("option:checked")).toHaveText("Último sábado");
    await expect(time).toHaveValue("10:00");
    await expect(weeklyDay).toHaveValue(weeklyBefore[0] ?? "");
    await expect(weeklyTime).toHaveValue(weeklyBefore[1] ?? "");
  } finally {
    await day.selectOption(monthlyBefore[0] ?? "");
    await time.fill(monthlyBefore[1] ?? "");
    await save.click();
    await expect(notice).toBeVisible();
  }
});
