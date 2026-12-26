import { expect, test, type Page } from "@playwright/test";

const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");

async function signIn(page: Page) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await expect(page.getByRole("button", { name: "Esta semana" })).toBeVisible();
}

test.beforeEach(async ({ page }) => {
  await page.goto("/revision");
  await signIn(page);
});

test("los borradores se descartan al recargar y al cerrar sesión", async ({ page }) => {
  const step = page.getByRole("checkbox", { name: "Inbox vacío" });
  const saved = await step.isChecked();
  await step.setChecked(!saved);
  await page.reload();
  await expect(step).toBeChecked({ checked: saved });

  await step.setChecked(!saved);
  await page.getByRole("button", { name: "Cerrar sesión" }).click();
  await signIn(page);
  await expect(step).toBeChecked({ checked: saved });
});

test.describe("Revisión semanal en móvil", () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 844 } });

  test("conserva cada borrador al alternar semanas y volver desde Inbox sin guardar", async ({
    page,
  }) => {
    // Sin notas, la pantalla de Notas no muestra los filtros: la lista simulada no depende de los datos de la cuenta.
    await page.route("**/api/v1/notes", (route) =>
      route.fulfill({
        json: {
          notes: [
            {
              id: "00000000-0000-7000-8000-000000000001",
              title: "Huerta en balcón",
              url: "",
              author: "",
              comment: "",
              rating: null,
              place: { type: "unfiled", id: null, name: null },
              pending: false,
            },
          ],
        },
      }),
    );
    await page.reload();
    const writes: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "PUT" && request.url().includes("/weekly-reviews/")) {
        writes.push(request.url());
      }
    });
    const step = page.getByRole("checkbox", { name: "Inbox vacío" });
    const title = page.getByLabel("Meta 1", { exact: true });
    const next = page.getByRole("button", { name: "Próxima semana" });

    async function editGoal(name: string) {
      if ((await title.count()) === 0) {
        await page.getByRole("button", { name: "Agregar meta" }).tap();
      }
      await title.fill(name);
    }

    const checked = await step.isChecked();
    await step.tap();
    await editGoal("Informe");
    await next.tap();
    await editGoal("Archivo");
    await page.getByRole("link", { name: "Ver Inbox" }).tap();
    await expect(page.getByPlaceholder("¿Qué tenés en la cabeza?")).toBeVisible();
    await page.goBack();

    await expect(next).toHaveAttribute("aria-pressed", "true");
    await expect(title).toHaveValue("Archivo");
    await page.getByRole("button", { name: "Esta semana" }).tap();
    await expect(step).toBeChecked({ checked: !checked });
    await expect(title).toHaveValue("Informe");
    expect(writes).toEqual([]);

    await page.getByRole("checkbox", { name: "Notas sin lugar" }).tap();
    await page.getByRole("link", { name: "Ver notas sin clasificar" }).tap();
    await expect(page.getByRole("button", { name: "Sin clasificar 1" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
  });
});

test("va a cada sección ya ubicada y vuelve con el botón, que sigue al recargar", async ({
  page,
}) => {
  const back = page.getByRole("link", { name: "Volver a Revisión semanal" });
  await page.getByRole("button", { name: "Próxima semana" }).click();
  const step = page.getByRole("checkbox", { name: "Proyectos En Pausa revisados" });
  const checked = await step.isChecked();
  await step.setChecked(!checked);

  await page.getByRole("link", { name: "Ver proyectos En Pausa" }).click();
  await expect(page.getByRole("button", { name: "En Pausa" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await back.click();
  await expect(page.getByRole("button", { name: "Próxima semana" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(step).toBeChecked({ checked: !checked });
  await expect(page.getByRole("link", { name: "Ver proyectos En Pausa" })).toBeFocused();

  await page.getByRole("link", { name: "Ver proyectos activos" }).click();
  await expect(page.getByRole("button", { name: "Solo sin próxima acción" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await page.reload();
  await expect(back).toBeVisible();
  await page.getByRole("button", { name: "Ocultar el botón de volver" }).click();
  await expect(back).toBeHidden();
  await page.reload();
  await expect(page.getByRole("button", { name: "Solo sin próxima acción" })).toBeVisible();
  await expect(back).toBeHidden();

  await page.getByRole("link", { name: "Revisión semanal" }).click();
  await page.getByRole("link", { name: "Ver Inbox" }).click();
  await expect(back).toBeVisible();
  await page.getByRole("link", { name: "Hoy", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Hoy", level: 1 })).toBeVisible();
  await expect(back).toBeHidden();
});

test("elige una tarea para una meta y la conserva al alternar semanas sin guardar", async ({
  page,
}) => {
  // Acción simulada: no depende de los datos de la cuenta.
  await page.route("**/api/v1/kanban?*", (route) =>
    route.fulfill({
      json: {
        groups: [
          {
            context: { id: "00000000-0000-7000-8000-000000000001", name: "PC" },
            actions: [
              {
                id: "00000000-0000-7000-8000-000000000002",
                title: "Renovar el dominio",
                project_id: null,
                done: false,
                is_reminder: false,
              },
            ],
          },
        ],
      },
    }),
  );
  await page.getByRole("button", { name: "Próxima semana" }).click();
  // Con una revisión ya guardada puede haber metas: se usa la primera.
  const choose = page.getByRole("button", { name: "Elegir tareas de la meta 1" });
  if ((await choose.count()) === 0) {
    await page.getByRole("button", { name: "Agregar meta" }).click();
  }
  await choose.click();
  const dialog = page.getByRole("dialog", { name: "Tareas de la meta" });
  await dialog.getByRole("checkbox", { name: /Renovar el dominio/ }).check();
  await dialog.getByRole("button", { name: "Listo" }).click();
  await expect(choose).toBeFocused();
  const count = page.getByText("0 / 1", { exact: true });
  await expect(count).toBeVisible();

  await page.getByRole("button", { name: "Esta semana" }).click();
  await page.getByRole("button", { name: "Próxima semana" }).click();
  await expect(count).toBeVisible();
});
