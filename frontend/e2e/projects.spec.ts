import { test, expect } from "@playwright/test";
import { dragTouch } from "./dragTouch";

test.use({ hasTouch: true, viewport: { width: 390, height: 844 } });
test("Bolsa: cancelar, ordenar con el dedo y recargar", async ({ page }) => {
  const email = process.env.E2E_EMAIL ?? "";
  const password = process.env.E2E_PASSWORD ?? "";
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();
  await page.goto("/proyectos");
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  const prefix = String(Date.now());
  for (const title of ["Estudio", "Huerta"]) {
    await button("+ Nuevo proyecto").click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Título", { exact: true }).fill(title + prefix);
    await dialog.getByLabel("Segmento").selectOption({ index: 1 });
    await dialog.getByLabel("Bolsa").check();
    await button("Crear proyecto").click();
    await expect(dialog).toHaveCount(0);
  }
  const rows = page.locator("[data-project-id]").filter({ hasText: prefix });
  await expect(rows).toHaveCount(2);
  const titles = await rows.getByRole("link").allTextContents();
  const move = (cancel: boolean) =>
    dragTouch(
      page,
      rows.nth(1).locator(".projects-grip"),
      rows.first(),
      rows.first().getByRole("link"),
      cancel,
    );
  await move(true);
  await expect(rows.getByRole("link")).toHaveText(titles);
  // Otro worker con la misma cuenta (inbox.spec) puede sumar un proyecto a la Bolsa en el medio.
  // Ese 422 es correcto (RN-44): la app vuelve atrás y refresca la Bolsa, así que se repite el gesto.
  await expect(async () => {
    await expect(rows.getByRole("link")).toHaveText(titles);
    const saved = page.waitForResponse(
      (r) => r.url().endsWith("/projects/future-order") && r.request().method() === "PUT",
    );
    await move(false);
    expect((await saved).status()).toBe(204);
  }).toPass({ timeout: 30_000 });
  await expect(rows.getByRole("link")).toHaveText(titles.reverse());
  await page.reload();
  await button("Bolsa").click();
  await expect(rows.getByRole("link")).toHaveText(titles);
});

test("Proyectos: crear, editar, recargar, eliminar y la acción sigue en el tablero", async ({
  page,
}) => {
  const email = process.env.E2E_EMAIL ?? "";
  const password = process.env.E2E_PASSWORD ?? "";
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  // El nombre único aísla el test de lo que ya tenga la cuenta.
  const stamp = String(Date.now());
  const project = `Proyecto E2E ${stamp}`;
  const renamed = `Proyecto editado ${stamp}`;
  const action = `Acción E2E ${stamp}`;
  const exact = (name: string) => page.getByRole("button", { name, exact: true });
  const dialog = page.getByRole("dialog");

  await page.goto("/proyectos");
  await exact("+ Nuevo proyecto").click();
  await dialog.getByLabel("Título", { exact: true }).fill(project);
  await dialog.getByLabel("Segmento").selectOption({ index: 1 });
  await exact("Crear proyecto").click();
  await expect(dialog).toHaveCount(0);

  await page.getByRole("link", { name: project, exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: project })).toBeVisible();
  await exact("+ Agregar acción").click();
  await page.getByLabel("Título de la acción", { exact: true }).fill(action);
  await page.getByLabel("Contexto", { exact: true }).selectOption({ index: 1 });
  await exact("Agregar").click();
  await expect(page.getByRole("checkbox", { name: action })).toBeVisible();

  await exact("Editar proyecto").click();
  await dialog.getByLabel("Título", { exact: true }).fill(renamed);
  await dialog.getByLabel("Descripción (opcional)").fill("Descripción E2E");
  await exact("Guardar cambios").click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 1, name: renamed })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: renamed })).toBeVisible();

  await exact("Eliminar proyecto").click();
  await dialog.getByRole("button", { name: "Eliminar", exact: true }).click();
  await expect(page).toHaveURL(/\/proyectos$/);
  await expect(page.getByRole("heading", { level: 1, name: "Proyectos" })).toBeFocused();
  // La lista ya cargó: sin esto, la ausencia pasaría también con la pantalla a medio cargar.
  await expect(exact("+ Nuevo proyecto")).toBeVisible();
  await expect(page.locator(".projects [aria-busy=true]")).toHaveCount(0);
  await expect(page.getByRole("link", { name: renamed, exact: true })).toHaveCount(0);

  // La acción no se borra: queda sin proyecto y sigue en el tablero.
  await page.goto("/kanban");
  await expect(page.getByText(action, { exact: true })).toBeVisible();
});

test("Proyectos: el filtro activo muestra su indicador de estado", async ({ page }) => {
  const email = process.env.E2E_EMAIL ?? "";
  const password = process.env.E2E_PASSWORD ?? "";
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  await page.goto("/proyectos");
  const filter = page.getByRole("button", { name: "Solo sin próxima acción", exact: true });
  await filter.click();
  await expect(filter).toHaveAttribute("aria-pressed", "true");
  // Un gradiente inválido se descarta en silencio: el indicador desaparece sin error visible.
  const image = await filter.evaluate((el) => getComputedStyle(el, "::before").backgroundImage);
  expect(image).not.toBe("none");
});
