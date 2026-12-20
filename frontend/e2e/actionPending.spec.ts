import { expect, test, type Locator, type Page } from "@playwright/test";

const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
const slowText = "Está tardando más de lo normal. Seguimos intentando.";
test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");

async function signIn(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();
}

async function withHeldWrite(page: Page, path: string, method: string, check: () => Promise<void>) {
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(path, async (route) => {
    if (route.request().method() !== method) return route.fallback();
    await held;
    await route.continue();
  });
  try {
    await check();
  } finally {
    release();
    await page.unrouteAll({ behavior: "wait" });
  }
}

async function expectPending(scope: Locator, control: Locator) {
  await expect(control).toBeDisabled();
  await expect(scope.locator(".spinner")).toBeVisible();
  await expect(scope.getByText(slowText, { exact: true })).toBeHidden();
  await expect(scope.getByRole("status").filter({ hasText: slowText })).toBeVisible();
}

async function addAction(page: Page, title: string, context: string) {
  const input = page.getByPlaceholder("¿Qué tenés en la cabeza?");
  await input.fill(title);
  await input.press("Enter");
  const row = page.getByRole("button", { name: new RegExp(title) });
  await row.click();
  const decision = page.getByRole("region", { name: "¿Qué hacemos con esto?" });
  await decision.getByRole("button", { name: "Próxima acción" }).click();
  await decision.getByLabel("Contexto").selectOption({ label: context });
  await decision.getByLabel("Segmento").selectOption({ index: 1 });
  await decision.getByRole("button", { name: "Guardar" }).click();
  await expect(row).toHaveCount(0);
}

test("Kanban muestra la espera en el lote, al mover y al cambiar Algún día", async ({ page }) => {
  test.setTimeout(60_000);
  await signIn(page);
  const stamp = String(Date.now());
  const first = `Preparar café ${stamp}`;
  const second = `Anotar gastos ${stamp}`;
  const moving = `Revisar presupuesto ${stamp}`;
  await addAction(page, first, "Menos de 10 min");
  await addAction(page, second, "Menos de 10 min");
  await addAction(page, moving, "Roca");
  await page.getByRole("link", { name: "Kanban" }).click();

  const batch = page.getByRole("region", { name: "Menos de 10 min", exact: true });
  const rock = page.getByRole("region", { name: "Roca", exact: true });
  await expect(rock).toBeVisible();
  for (const column of [batch, rock]) {
    const toggle = column.getByRole("button", { expanded: false });
    if (await toggle.count()) await toggle.click();
  }
  const firstCheck = batch.getByRole("checkbox", { name: first });
  const secondCheck = batch.getByRole("checkbox", { name: second });
  await firstCheck.check();
  await secondCheck.check();
  const done = page.getByRole("button", { name: "Marcar como hechas", exact: true });
  await withHeldWrite(page, "**/api/v1/next-actions/batch-done", "POST", async () => {
    await done.click();
    await expectPending(page.locator(".kanban-batch"), done);
  });
  await expect(done).toHaveCount(0);
  await expect(firstCheck).toHaveCount(0);
  await expect(secondCheck).toHaveCount(0);

  const actions = page.getByRole("button", { name: `Acciones de "${moving}"` });
  const card = page.getByRole("listitem").filter({ has: actions });
  await actions.click();
  await page.getByRole("button", { name: `Mover a columna… "${moving}"` }).click();
  await withHeldWrite(page, "**/api/v1/next-actions/*", "PATCH", async () => {
    await page.getByRole("dialog").getByRole("button", { name: "Menos de 10 min" }).click();
    await expectPending(card, actions);
  });
  await expect(batch.getByText(moving)).toBeVisible();
  await expect(actions).toBeEnabled();
  await expect(card.locator(".spinner")).toHaveCount(0);
  await expect(card.getByText(slowText)).toHaveCount(0);

  await actions.click();
  await withHeldWrite(page, "**/api/v1/next-actions/*", "PATCH", async () => {
    await page.getByRole("button", { name: `Pasar a Algún día/Tal vez "${moving}"` }).click();
    await expectPending(card, actions);
  });
  await expect(actions).toHaveCount(0);
  await page.getByRole("button", { name: "Algún día/Tal vez", exact: true }).click();
  const reactivate = page.getByRole("button", { name: `Reactivar "${moving}"` });
  const parked = page.getByRole("listitem").filter({ has: reactivate });
  await withHeldWrite(page, "**/api/v1/next-actions/*", "PATCH", async () => {
    await reactivate.click();
    await expectPending(parked, reactivate);
  });
  await expect(reactivate).toHaveCount(0);
  await expect(batch.getByText(moving)).toBeVisible();
  await expect(page.getByText(slowText)).toHaveCount(0);
});

test("cerrar un proyecto con acciones abiertas muestra la espera en el diálogo", async ({
  page,
}) => {
  await signIn(page);
  await page.goto("/proyectos");
  const title = `Organizar el taller ${String(Date.now())}`;
  const dialog = page.getByRole("dialog");
  const close = dialog.getByRole("button", { name: "Cerrar proyecto", exact: true });
  await page.getByRole("button", { name: "+ Nuevo proyecto", exact: true }).click();
  await dialog.getByLabel("Título", { exact: true }).fill(title);
  await dialog.getByLabel("Segmento").selectOption({ index: 1 });
  await dialog.getByRole("button", { name: "Crear proyecto", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await page.getByRole("link", { name: title, exact: true }).click();
  await page.getByRole("button", { name: "+ Agregar acción", exact: true }).click();
  await page.getByLabel("Título de la acción").fill("Ordenar las herramientas");
  await page.getByLabel("Contexto").selectOption({ label: "Roca" });
  await page.getByRole("button", { name: "Agregar", exact: true }).click();
  await expect(page.getByText("Ordenar las herramientas", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Cerrar proyecto", exact: true }).click();
  await page.getByRole("button", { name: "Completar", exact: true }).click();
  await expect(dialog).toContainText("Este proyecto tiene 1 acción abierta.");
  await withHeldWrite(page, "**/api/v1/projects/*", "PATCH", async () => {
    await close.click();
    await expectPending(dialog, close);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeVisible();
  });
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Cerrar proyecto", exact: true })).toHaveCount(0);
});

test("eliminar un objetivo muestra la espera en el diálogo", async ({ page }) => {
  await signIn(page);
  const area = `Aprendizaje ${String(Date.now())}`;
  const title = "Aprender cerámica";
  const dialog = page.getByRole("dialog");
  await page.goto("/planificacion/areas");
  await page.getByRole("button", { name: /^(Nueva área|Crear mi primera área)$/ }).click();
  await dialog.getByLabel("Nombre").fill(area);
  await dialog.getByRole("button", { name: "Crear área", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await page.goto("/planificacion/objetivos");
  await page.getByLabel("Filtrar por área").selectOption({ label: area });
  await page.getByRole("button", { name: "Crear mi primer objetivo" }).click();
  await dialog.getByLabel("¿Qué querés lograr?").fill(title);
  await dialog.getByRole("button", { name: "Crear objetivo", exact: true }).click();
  await expect(dialog).toHaveCount(0);

  await page.getByRole("button", { name: `Eliminar objetivo · ${title}` }).click();
  const remove = dialog.getByRole("button", { name: "Eliminar objetivo", exact: true });
  await withHeldWrite(page, "**/api/v1/goals/*", "DELETE", async () => {
    await remove.click();
    await expectPending(dialog, remove);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeVisible();
  });
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("heading", { name: title, exact: true })).toHaveCount(0);
});
