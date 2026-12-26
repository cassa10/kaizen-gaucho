import { test, expect } from "@playwright/test";

// Credenciales solo por variables de entorno: nunca en el repo.
const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
const hasCredentials = email !== "" && password !== "";
// En CI no se saltea: sin credenciales el flujo de Hoy tiene que fallar.
if (!hasCredentials && process.env.CI) {
  throw new Error("Faltan E2E_EMAIL o E2E_PASSWORD: en CI el E2E de Hoy no se saltea.");
}

test.describe("hoy", () => {
  test.skip(!hasCredentials, "Faltan E2E_EMAIL o E2E_PASSWORD: se saltea el flujo de Hoy.");

  test("el ritual se abre con teclado y conserva el avance por fecha", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Contraseña").fill(password);
    await page.getByRole("button", { name: "Entrar" }).click();
    await page.getByRole("link", { name: "Hoy" }).click();

    const ritual = page.getByRole("button", { name: "Ritual de la mañana" });
    const plan = page.getByRole("region", { name: "Plan del día" });
    const today = plan.getByRole("button", { name: "Hoy", exact: true });
    const tomorrow = plan.getByRole("button", { name: "Mañana", exact: true });
    const step = page.getByRole("checkbox", { name: /procesar el inbox/i });
    await expect(ritual).toHaveAttribute("aria-expanded", "false");
    await expect(step).toBeHidden();
    await ritual.focus();
    await ritual.press("Enter");
    await expect(ritual).toHaveAttribute("aria-expanded", "true");
    await page.keyboard.press("Tab");
    await expect(page.getByRole("checkbox").first()).toBeFocused();
    const todayChecked = await step.isChecked();

    await tomorrow.click();
    await expect(ritual).toHaveAttribute("aria-expanded", "false");
    await ritual.click();
    await expect(step).toBeEnabled();
    const tomorrowChecked = await step.isChecked();
    await step.click();
    await expect(step).toBeChecked({ checked: !tomorrowChecked });
    await expect(step).toBeEnabled();

    await today.click();
    await ritual.click();
    await expect(step).toBeChecked({ checked: todayChecked });

    await page.reload();
    await tomorrow.click();
    await expect(ritual).toHaveAttribute("aria-expanded", "false");
    await ritual.click();
    await expect(step).toBeChecked({ checked: !tomorrowChecked });
    await step.click();
    await expect(step).toBeChecked({ checked: tomorrowChecked });
    await expect(step).toBeEnabled();
  });

  test("procesar una nota como Delegar la muestra en Recordatorios / En Espera sin recargar", async ({
    page,
  }) => {
    const title = `Pedir presupuesto ${String(Date.now())}`;
    await page.goto("/login");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Contraseña").fill(password);
    await page.getByRole("button", { name: "Entrar" }).click();
    await expect(page.getByRole("heading", { name: "Inbox" })).toBeVisible();

    // Hoy se visita antes: queda en la caché, y la espera nueva tiene que aparecer al volver.
    await page.getByRole("link", { name: "Hoy" }).click();
    await expect(page.getByRole("heading", { name: "Hoy" })).toBeVisible();
    await page.getByRole("link", { name: /^Inbox/ }).click();

    const form = page.getByRole("form", { name: "Capturar" });
    await form.getByPlaceholder("¿Qué tenés en la cabeza?").fill(title);
    await form.getByRole("button", { name: "Guardar" }).click();
    await page.getByRole("button", { name: new RegExp(title) }).click();

    const decision = page.getByRole("region", { name: "¿Qué hacemos con esto?" });
    await decision.getByRole("button", { name: "Próxima acción" }).click();
    await decision.getByLabel("Contexto").selectOption({ label: "Delegar" });
    const segment = decision.getByRole("combobox", { name: "Segmento" });
    await expect(segment.locator("option").nth(1)).toBeAttached();
    await segment.selectOption({ index: 1 });
    await decision.getByLabel("Persona a quien delegás").fill("Ana");
    await decision.getByLabel("Fecha de seguimiento").fill("2020-01-15");
    await decision.getByRole("button", { name: "Guardar" }).click();
    await expect(page.getByRole("button", { name: new RegExp(title) })).toHaveCount(0);

    // Seguimiento vencido: Recordatorios / En Espera lista las delegadas con fecha de hoy o anterior (RN-38). Navegación dentro de la app, sin page.goto ni reload.
    await page.getByRole("link", { name: "Hoy" }).click();
    const waiting = page.getByRole("region", { name: "Recordatorios / En Espera" });
    await expect(waiting).toContainText(title);
    await expect(waiting).toContainText("Delegado a Ana");
  });

  test("las metas de la semana despliegan sus tareas y las vacías llevan a la Revisión", async ({
    page,
  }) => {
    // Metas simuladas: no pisa la revisión de la cuenta ni deja acciones creadas.
    const goal = { progress: 0, area_ids: [], goal_ids: [] };
    // Sin espacios: a 320 px tiene que cortarse y no desbordar.
    const long = "Palabralarga".repeat(15);
    const action = {
      id: "00000000-0000-7000-8000-000000000002",
      title: "Renovar el dominio",
      project_title: long,
      done: true,
    };
    await page.route("**/api/v1/weekly-reviews?*", (route) =>
      route.fulfill({
        json: {
          current_week_start: "2026-01-05",
          next_week_start: "2026-01-12",
          reviews: [
            {
              week_start: "2026-01-05",
              checklist: {},
              goals: [
                {
                  ...goal,
                  id: "00000000-0000-7000-8000-000000000001",
                  title: "Renovar el sitio",
                  actions: [action],
                  actions_done: 1,
                  actions_total: 1,
                },
                {
                  ...goal,
                  id: "00000000-0000-7000-8000-000000000003",
                  title: "Volver a entrenar",
                  actions: [],
                  actions_done: 0,
                  actions_total: 0,
                },
                {
                  ...goal,
                  id: "00000000-0000-7000-8000-000000000004",
                  title: long,
                  actions: [{ ...action, title: long }],
                  actions_done: 1,
                  actions_total: 1,
                },
              ],
            },
          ],
        },
      }),
    );
    await page.setViewportSize({ width: 320, height: 640 });
    await page.goto("/hoy");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Contraseña").fill(password);
    await page.getByRole("button", { name: "Entrar" }).click();

    const goals = page.getByRole("region", { name: "Metas de la semana" });
    const toggle = goals.getByRole("button", { name: /Renovar el sitio.*1 de 1 tarea hecha/ });
    const task = goals.getByText("Renovar el dominio");
    await expect(task).toBeHidden();
    await toggle.focus();
    await toggle.press("Enter");
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    await expect(task).toBeVisible();
    await goals.getByRole("button", { name: new RegExp(long) }).click();
    await expect(goals.getByRole("listitem").getByText(long).last()).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);

    await goals.getByRole("link", { name: "Elegir tareas · Volver a entrenar" }).click();
    await expect(page.getByRole("heading", { name: "Revisión semanal", level: 1 })).toBeVisible();
  });
});
