import { dragTouch } from "./dragTouch";
import { test, expect, type Locator, type Page } from "@playwright/test";

const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";

test.use({ hasTouch: true });

const DAY_MS = 86_400_000;

// Día de la cuenta dentro de `days` días: la zona sale de /me, no del navegador.
function dayInZone(zone: string, days: number): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: zone }).format(Date.now() + days * DAY_MS);
}

// Centra el punto medio entre el asa y el destino: la barra inferior del móvil tapa el borde de abajo y ahí el tablero se desplaza solo mientras se arrastra.
async function centerDrag(page: Page, grip: Locator, destination: Locator) {
  const from = await grip.boundingBox();
  const to = await destination.boundingBox();
  if (!from || !to) throw new Error("El asa y el destino tienen que estar visibles");
  const middle = (from.y + from.height / 2 + to.y + to.height / 2) / 2;
  const innerHeight = await page.evaluate<number>("innerHeight");
  await page.evaluate(
    `window.scrollBy({ top: ${String(middle - innerHeight / 2)}, behavior: "instant" })`,
  );
}

test("Kanban: arrastrar con touch, mover con teclado, delegar a futuro y reactivar en móvil", async ({
  page,
}) => {
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  const title = `Revisar presupuesto ${String(Date.now())}`;
  // Los E2E corren en paralelo con la misma cuenta: las tarjetas de otros tests separan las columnas y el arrastre no entra en la pantalla. El tablero muestra solo la de este test; los cambios van a la API real.
  await page.route(/\/api\/v1\/kanban(\?|$)/, async (route) => {
    const response = await route.fetch();
    if (!response.ok()) return route.fulfill({ response });
    const board = (await response.json()) as { groups: { actions: { title: string }[] }[] };
    for (const group of board.groups) {
      group.actions = group.actions.filter((action) => action.title === title);
    }
    await route.fulfill({ response, json: board });
  });
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").fill(title);
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").press("Enter");
  const row = page.getByRole("button", { name: new RegExp(title) });
  await row.click();
  const decision = page.getByRole("region", { name: "¿Qué hacemos con esto?" });
  await decision.getByRole("button", { name: "Próxima acción" }).click();
  await decision.getByLabel("Contexto").selectOption({ label: "Roca" });
  await decision.getByLabel("Segmento").selectOption({ index: 1 });
  await decision.getByRole("button", { name: "Guardar" }).click();
  await expect(row).toHaveCount(0);
  await page.getByRole("link", { name: "Kanban" }).click();

  const next = page.getByRole("button", { name: "Contexto siguiente" });
  const prev = page.getByRole("button", { name: "Contexto anterior" });
  await page.setViewportSize({ width: 1240, height: 900 });
  await expect(page.getByText(/Contextos 1–4 de /)).toBeVisible();
  await expect(prev).toBeDisabled();
  await next.press("Enter");
  await expect(page.getByText(/Contextos 2–5 de /)).toBeVisible();
  await prev.click();
  await expect(prev).toBeDisabled();
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect(next).toBeHidden();
  await page.setViewportSize({ width: 1240, height: 900 });

  const more = page.getByRole("button", { name: `Acciones de "${title}"` });
  const card = page.getByRole("listitem").filter({ has: more });
  const rock = page.getByRole("region", { name: "Roca", exact: true });
  const batch = page.getByRole("region", { name: "Menos de 10 min", exact: true });
  await page.setViewportSize({ width: 390, height: 844 });

  await expect(batch.getByRole("button", { name: "Menos de 10 min" })).toHaveAttribute(
    "aria-expanded",
    "false",
  );
  await centerDrag(page, card.locator(".kanban-grip"), batch.getByRole("heading"));
  await dragTouch(page, card.locator(".kanban-grip"), batch, batch.getByRole("heading"), true);
  await expect(rock.getByText(title)).toBeVisible();
  await centerDrag(page, card.locator(".kanban-grip"), batch.getByRole("heading"));
  await dragTouch(page, card.locator(".kanban-grip"), batch, batch.getByRole("heading"));
  await expect(batch.getByText(title)).toBeVisible();
  await expect(card).toBeFocused();
  await page.setViewportSize({ width: 1240, height: 900 });
  await expect(prev).toBeVisible();
  // Al cambiar el ancho el tablero se reacomoda: reintentar hasta ver entera la cabecera de Roca.
  await expect(async () => {
    if (await prev.isEnabled()) await prev.click();
    await expect(rock.getByRole("heading")).toBeInViewport({ ratio: 1, timeout: 1_000 });
  }).toPass({ timeout: 10_000 });
  await centerDrag(page, card.locator(".kanban-grip"), rock.getByRole("heading"));
  await dragTouch(page, card.locator(".kanban-grip"), rock, rock.getByRole("heading"));
  await expect(rock.getByText(title)).toBeVisible();
  await expect(card).toBeFocused();
  const move = page.getByRole("button", { name: /Mover a columna/ });
  await more.press("Enter");
  await page.keyboard.press("Tab");
  // "Editar" es el primer botón del menú; "Mover a columna" es el segundo.
  await expect(page.getByRole("button", { name: `Editar "${title}"` })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(move).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(more).toBeFocused();
  // La marca visible refleja la fecha, aunque una acción pueda estar en ambos planes.
  const marked = page.getByRole("listitem").filter({ has: more }).locator(".kanban-day");
  for (const [day, label] of [
    ["hoy", "Para hoy"],
    ["mañana", "Para mañana"],
    ["mañana", ""],
    ["hoy", "Para hoy"],
    ["hoy", ""],
  ] as const) {
    await more.click();
    await page.getByRole("button", { name: `Para ${day} "${title}"` }).click();
    if (label) await expect(marked).toHaveText(label);
    else await expect(marked).toHaveCount(0);
  }
  await more.press("Enter");
  await move.press("Enter");
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Delegar" }).press("Enter");
  await dialog.getByLabel("Persona a quien delegás").fill("Ana");
  await dialog.getByLabel("Fecha de seguimiento").fill("2099-04-18");
  await dialog.getByRole("button", { name: "Delegar" }).click();
  await expect(card).toBeFocused();
  await expect(card).toContainText("Ana");
  await expect(card).toContainText("2099");

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(next).toBeHidden();
  const section = page.getByRole("button", { name: "Algún día/Tal vez", exact: true });
  await expect(section).toHaveAttribute("aria-expanded", "false");
  await more.click();
  await expect(page.getByRole("button", { name: /Para hoy|Para mañana/ })).toHaveCount(0);
  await page.getByRole("button", { name: /Pasar a Algún día/ }).click();
  await expect(more).toHaveCount(0);
  await section.click();
  await page.getByRole("button", { name: `Reactivar "${title}"` }).click();
  await expect(more).toBeVisible();
  await expect(page.getByRole("button", { name: "Delegar", exact: true })).toHaveAttribute(
    "aria-expanded",
    "true",
  );

  await expect(page.getByRole("button", { name: "Roca", exact: true })).toHaveAttribute(
    "aria-expanded",
    "true",
  );
  // Un refresco del tablero puede seguir en vuelo al terminar.
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

test("Edición: cambiar título y fecha de una tarea desde el Kanban y el título de un recordatorio", async ({
  page,
}) => {
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  // Títulos únicos por corrida: la cuenta se comparte entre tests.
  const stamp = String(Date.now());
  const action = `Revisar agenda ${stamp}`;
  const actionEdited = `Revisar agenda editada ${stamp}`;
  const reminder = `Llamar al banco ${stamp}`;
  const reminderEdited = `Llamar al banco editado ${stamp}`;
  const row = (title: string) => page.getByRole("button", { name: new RegExp(title) });
  const decision = page.getByRole("region", { name: "¿Qué hacemos con esto?" });
  const dialog = page.getByRole("dialog");

  const me = page.waitForResponse((response) => response.url().endsWith("/api/v1/me"));
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  const zone = ((await (await me).json()) as { timezone: string }).timezone;
  // Una semana adelante: no pega con el límite del plan diario.
  const date = dayInZone(zone, 7);

  // Datos propios: una próxima acción y un recordatorio, capturados y procesados en el Inbox.
  const field = page.getByPlaceholder("¿Qué tenés en la cabeza?");
  for (const title of [action, reminder]) {
    await field.fill(title);
    await field.press("Enter");
    await expect(row(title)).toBeVisible();
  }
  await row(action).click();
  await decision.getByRole("button", { name: "Próxima acción" }).click();
  await decision.getByLabel("Contexto").selectOption({ label: "Roca" });
  await decision.getByLabel("Segmento").selectOption({ index: 1 });
  await decision.getByRole("button", { name: "Guardar" }).click();
  await expect(row(action)).toHaveCount(0);
  await row(reminder).click();
  await decision.getByRole("button", { name: "Recordatorio" }).click();
  await decision.getByLabel("Contexto").selectOption({ label: "Roca" });
  await decision.getByLabel("Segmento").selectOption({ index: 1 });
  await decision.getByLabel("Fecha").fill(date);
  await decision.getByLabel("Hora", { exact: true }).fill("10:30");
  await decision.getByRole("button", { name: "Guardar" }).click();
  await expect(row(reminder)).toHaveCount(0);

  // Kanban: editar título y fecha de la tarea desde su panel.
  await page.getByRole("link", { name: "Kanban" }).click();
  await page.getByRole("button", { name: `Acciones de "${action}"` }).click();
  await page.getByRole("button", { name: `Editar "${action}"` }).click();
  await dialog.getByLabel("Título").fill(actionEdited);
  await dialog.getByLabel("Fecha").fill(date);
  await dialog.getByRole("button", { name: "Guardar" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("button", { name: `Acciones de "${actionEdited}"` })).toBeFocused();
  await page.reload();
  await page.getByRole("button", { name: `Acciones de "${actionEdited}"` }).click();
  await page.getByRole("button", { name: `Editar "${actionEdited}"` }).click();
  await expect(dialog.getByLabel("Título")).toHaveValue(actionEdited);
  await expect(dialog.getByLabel("Fecha")).toHaveValue(date);

  // Un error de guardado enfoca Reintentar. Cuando sale bien, se cierran ambos diálogos.
  const editEndpoint = /\/api\/v1\/next-actions\/[^/]+$/;
  await page.route(editEndpoint, (route) => {
    if (route.request().method() !== "PUT") return route.fallback();
    return route.fulfill({
      status: 500,
      contentType: "application/problem+json",
      json: { status: 500, code: "internal-error", title: "Error interno" },
    });
  });
  await dialog.getByLabel("Descripción").fill("Revisar el calendario");
  await dialog.getByRole("button", { name: "Guardar" }).click();
  const error = page.getByRole("alertdialog", { name: "No pudimos guardar los cambios" });
  const retry = error.getByRole("button", { name: "Reintentar" });
  await expect(retry).toBeFocused();
  await page.unroute(editEndpoint);
  await retry.click();
  await expect(error).toBeHidden();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("heading", { level: 1, name: "Kanban" })).toBeFocused();

  // Recordatorios: editar el título desde su pantalla.
  await page.goto("/recordatorios");
  await page.getByRole("button", { name: `Editar "${reminder}"` }).click();
  await dialog.getByLabel("Título").fill(reminderEdited);
  await dialog.getByRole("button", { name: "Guardar" }).click();
  await expect(dialog).toBeHidden();
  await page.reload();
  await expect(page.getByText(reminderEdited, { exact: true })).toBeVisible();
});

test("Edición: una pestaña desactualizada no quita la fecha guardada desde otra", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  const title = `Coordinar entrega ${String(Date.now())}`;
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();

  const capture = page.getByPlaceholder("¿Qué tenés en la cabeza?");
  await capture.fill(title);
  await capture.press("Enter");
  const row = page.getByRole("button", { name: new RegExp(title) });
  await row.click();
  const decision = page.getByRole("region", { name: "¿Qué hacemos con esto?" });
  await decision.getByRole("button", { name: "Próxima acción" }).click();
  await decision.getByLabel("Contexto").selectOption({ label: "Roca" });
  await decision.getByLabel("Segmento").selectOption({ index: 1 });
  await decision.getByRole("button", { name: "Guardar" }).click();
  await expect(row).toHaveCount(0);
  await page.getByRole("link", { name: "Kanban" }).click();
  await page.getByRole("button", { name: `Acciones de "${title}"` }).click();
  await page.getByRole("button", { name: `Editar "${title}"` }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Título").fill(`${title} editada`);

  const other = await context.newPage();
  await other.goto("/kanban");
  const more = other.getByRole("button", { name: `Acciones de "${title}"` });
  await more.click();
  await other.getByRole("button", { name: `Para hoy "${title}"` }).click();
  const card = other.getByRole("listitem").filter({ has: more });
  await expect(card.locator(".kanban-day")).toHaveText("Para hoy");

  const saved = page.waitForResponse(
    (response) =>
      response.request().method() === "PUT" && /\/next-actions\/[^/]+$/.test(response.url()),
  );
  await dialog.getByRole("button", { name: "Guardar" }).click();
  const response = await saved;
  expect(response.status(), await response.text()).toBe(409);
  await expect(dialog.getByRole("alert")).toHaveText(/Cerrá el panel y volvé a abrirlo/);
  await expect(dialog.getByLabel("Título")).toHaveValue(`${title} editada`);
  await expect(dialog.getByRole("button", { name: "Guardar" })).toBeDisabled();
  await other.reload();
  await expect(card.locator(".kanban-day")).toHaveText("Para hoy");
  await dialog.getByRole("button", { name: "Cancelar" }).click();
  await page.getByRole("button", { name: `Acciones de "${title}"` }).click();
  await page.getByRole("button", { name: `Editar "${title}"` }).click();
  await expect(dialog.getByLabel("Fecha")).not.toHaveValue("");
  await dialog.getByLabel("Fecha").fill("");
  await dialog.getByRole("button", { name: "Guardar" }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.getByRole("listitem").filter({ hasText: title }).locator(".kanban-day"),
  ).toHaveCount(0);
});
