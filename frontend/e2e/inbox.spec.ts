import { test, expect, type Locator, type Page } from "@playwright/test";

// Credenciales solo por variables de entorno: nunca en el repo.
const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
const hasCredentials = email !== "" && password !== "";
// En CI no se saltea: sin credenciales el flujo del Inbox tiene que fallar.
if (!hasCredentials && process.env.CI) {
  throw new Error("Faltan E2E_EMAIL o E2E_PASSWORD: en CI el E2E del Inbox no se saltea.");
}

const DAY_MS = 86_400_000;

async function signIn(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await expect(page.getByRole("heading", { name: "Inbox" })).toBeVisible();
}

// La zona es la de la cuenta (/me), no la del navegador: el test la lee de la misma respuesta que usa la app.
async function signInWithZone(page: Page): Promise<string> {
  const me = page.waitForResponse((response) => response.url().endsWith("/api/v1/me"));
  await signIn(page);
  const profile = (await (await me).json()) as { timezone: string };
  return profile.timezone;
}

// Offset de la zona según Intl con longOffset ("GMT-03:00"): otra vía que la del código bajo test.
function offsetFor(zone: string, date: string, time: string): string {
  const name = new Intl.DateTimeFormat("en-US", { timeZone: zone, timeZoneName: "longOffset" })
    .formatToParts(new Date(`${date}T${time}:00Z`))
    .find((part) => part.type === "timeZoneName")?.value;
  return name === undefined || name === "GMT" ? "+00:00" : name.slice(3);
}

// Una semana adelante: el offset de esa fecha es el vigente, sin cambio de horario de por medio.
function nextWeek(): string {
  return new Date(Date.now() + 7 * DAY_MS).toISOString().slice(0, 10);
}

function row(page: Page, title: string) {
  return page.getByRole("button", { name: new RegExp(title) });
}

function decisionOf(page: Page) {
  return page.getByRole("region", { name: "¿Qué hacemos con esto?" });
}

// El segmento es obligatorio con próxima acción, proyecto y recordatorio. La opción 0 es el placeholder.
async function pickSegment(decision: Locator) {
  const segment = decision.getByRole("combobox", { name: "Segmento" });
  await expect(segment.locator("option").nth(1)).toBeAttached();
  await segment.selectOption({ index: 1 });
}

async function capture(page: Page, title: string) {
  const form = page.getByRole("form", { name: "Capturar" });
  await form.getByPlaceholder("¿Qué tenés en la cabeza?").fill(title);
  await form.getByRole("button", { name: "Guardar" }).click();
  await expect(row(page, title)).toBeVisible();
}

// Body de cada POST /process. request.postData() de Playwright sale null: authFetch clona el Request.
// Con route el body se lee bien, y route.continue() deja pasar la request sin cambios.
async function captureProcessBodies(page: Page): Promise<unknown[]> {
  const bodies: unknown[] = [];
  await page.route("**/process", async (route) => {
    bodies.push(route.request().postDataJSON());
    await route.continue();
  });
  return bodies;
}

test.describe("inbox", () => {
  test.skip(!hasCredentials, "Faltan E2E_EMAIL o E2E_PASSWORD: se saltea el flujo del Inbox.");
  // Cada test loguea. En serie, el límite de login no ve intentos simultáneos (ratelimit.go).
  test.describe.configure({ mode: "serial" });

  test("perder el 201 y reintentar recupera la captura sin duplicarla", async ({ page }) => {
    await signIn(page);
    const title = `Respuesta perdida ${String(Date.now())}`;
    const keys: (string | undefined)[] = [];
    const ids: string[] = [];
    await page.route("**/api/v1/inbox-items", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      keys.push(route.request().headers()["idempotency-key"]);
      // El servidor ya confirmó la escritura cuando se corta la respuesta al navegador.
      const response = await route.fetch();
      expect(response.status()).toBe(201);
      const item = (await response.json()) as { id: string };
      ids.push(item.id);
      if (ids.length === 1) return route.abort("failed");
      return route.fulfill({ response });
    });
    const form = page.getByRole("form", { name: "Capturar" });
    const input = form.getByPlaceholder("¿Qué tenés en la cabeza?");
    const save = form.getByRole("button", { name: "Guardar" });
    await input.fill(title);
    await save.click();
    await page.getByRole("alertdialog").getByRole("button", { name: "Reintentar" }).click();
    await expect(input).toHaveValue("");
    await expect(row(page, title)).toHaveCount(1);
    expect(ids).toEqual([ids[0], ids[0]]);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);

    // Otro envío explícito del mismo texto sí es una creación nueva.
    await input.fill(title);
    await save.click();
    await expect(row(page, title)).toHaveCount(2);
    expect(keys[2]).not.toBe(keys[0]);
    expect(ids[2]).not.toBe(ids[0]);
  });

  test("capturar y procesar dos ítems: hecho ahora y próxima acción", async ({ page }) => {
    // Títulos únicos por corrida: la base de e2e se comparte entre tests.
    const stamp = String(Date.now());
    const first = `Llamar al contador ${stamp}`;
    const second = `Comprar cargador ${stamp}`;
    await signIn(page);

    const capture = page.getByRole("form", { name: "Capturar" });
    const field = capture.getByPlaceholder("¿Qué tenés en la cabeza?");
    const decision = page.getByRole("region", { name: "¿Qué hacemos con esto?" });
    const row = (title: string) => page.getByRole("button", { name: new RegExp(title) });

    // Captura con el botón Guardar: el campo se limpia y vuelve el foco.
    await field.fill(first);
    await capture.getByRole("button", { name: "Guardar" }).click();
    await expect(row(first)).toBeVisible();
    await expect(field).toHaveValue("");
    await expect(field).toBeFocused();

    // Hecho ahora: no crea nada y el ítem sale del Inbox.
    await row(first).click();
    await expect(decision).toContainText(first);
    await decision.getByRole("button", { name: "Hecho ahora" }).click();
    await decision.getByRole("button", { name: "Guardar" }).click();
    await expect(row(first)).toHaveCount(0);

    // Captura con Enter y próxima acción con contexto.
    await field.fill(second);
    await field.press("Enter");
    await expect(row(second)).toBeVisible();
    await row(second).click();
    await decision.getByRole("button", { name: "Próxima acción" }).click();
    await decision.getByLabel("Contexto").selectOption({ label: "Compu" });
    await pickSegment(decision);
    await decision.getByRole("button", { name: "Guardar" }).click();
    await expect(row(second)).toHaveCount(0);

    await expect(row(first)).toHaveCount(0);
  });

  test("recordatorio: la hora va con el offset de la zona de la cuenta", async ({ page }) => {
    const title = `Pagar expensas ${String(Date.now())}`;
    const zone = await signInWithZone(page);
    await capture(page, title);
    await row(page, title).click();
    const decision = decisionOf(page);
    const date = nextWeek();

    await decision.getByRole("button", { name: "Recordatorio" }).click();
    await decision.getByLabel("Contexto").click();
    await expect(decision.getByRole("option", { name: "Delegar" })).toBeDisabled();
    await decision.getByRole("option", { name: "Compu" }).click();
    await pickSegment(decision);
    await decision.getByLabel("Fecha").fill(date);
    // exact: "Avisar (horas antes)" también contiene "hora".
    await decision.getByLabel("Hora", { exact: true }).fill("10:30");
    await expect(decision).toContainText(`Hora de ${zone}`);

    const bodies = await captureProcessBodies(page);
    await decision.getByRole("button", { name: "Guardar" }).click();
    await expect(row(page, title)).toHaveCount(0);
    expect(bodies).toMatchObject([
      {
        outcome: "reminder",
        reminder_at: `${date}T10:30:00${offsetFor(zone, date, "10:30")}`,
        warn_before_hours: 24,
      },
    ]);
  });

  test("proyecto: se crea como Activo y como Bolsa", async ({ page }) => {
    const stamp = String(Date.now());
    const active = `Armar la web ${stamp}`;
    const future = `Aprender Rust ${stamp}`;
    await signIn(page);
    await capture(page, active);
    await capture(page, future);
    const decision = decisionOf(page);

    const bodies = await captureProcessBodies(page);
    for (const [title, label] of [
      [active, "Activo"],
      [future, "Bolsa"],
    ] as const) {
      await row(page, title).click();
      await decision.getByRole("button", { name: "Crear proyecto" }).click();
      await decision.getByRole("radio", { name: label }).check();
      await pickSegment(decision);
      await decision.getByRole("button", { name: "Guardar" }).click();
      await expect(row(page, title)).toHaveCount(0);
    }
    expect(bodies).toMatchObject([
      { outcome: "project", project_status: "active" },
      { outcome: "project", project_status: "future" },
    ]);
  });

  test("leer después y nota: aparecen en Aprendizaje con su enlace", async ({ page }) => {
    const stamp = String(Date.now());
    const url = `https://example.com/${stamp}`;
    const reading = `Leer lectura ${stamp} ${url}`;
    const note = `Anotar idea ${stamp}`;
    await signIn(page);
    await capture(page, reading);
    await capture(page, note);
    const decision = decisionOf(page);
    const listItem = (text: string) => page.getByRole("listitem").filter({ hasText: text });
    const dialog = page.getByRole("dialog");

    await row(page, reading).click();
    await decision.getByRole("button", { name: "Leer después" }).click();
    await expect(decision.getByLabel("Enlace (opcional)")).toHaveValue(url);
    await decision.getByRole("button", { name: "Guardar" }).click();
    await expect(row(page, reading)).toHaveCount(0);
    await row(page, note).click();
    await decision.getByRole("button", { name: "Nota", exact: true }).click();
    await decision.getByRole("button", { name: "Guardar" }).click();
    await expect(row(page, note)).toHaveCount(0);

    await page.goto("/aprendizaje/para-leer");
    await page.getByRole("button", { name: /^Sin empezar \d+$/ }).click();
    await expect(
      listItem(reading).getByRole("link", { name: "example.com (se abre en otra pestaña)" }),
    ).toHaveAttribute("href", url);
    await page.getByRole("button", { name: `Eliminar «${reading}»` }).click();
    await page.getByRole("button", { name: "Eliminar lectura", exact: true }).click();
    await expect(dialog).toHaveCount(0);

    await page.goto("/aprendizaje/notas");
    await expect(listItem(note)).toContainText("Sin clasificar");
    await page.getByRole("button", { name: `Eliminar «${note}»` }).click();
    await page.getByRole("button", { name: "Eliminar nota", exact: true }).click();
    await expect(dialog).toHaveCount(0);
  });

  test("descartar: pide confirmación, Cancelar no manda nada y Descartar sí", async ({ page }) => {
    const title = `Mirar una serie ${String(Date.now())}`;
    await signIn(page);
    await capture(page, title);
    await row(page, title).click();
    const decision = decisionOf(page);

    await decision.getByRole("button", { name: "Descartar" }).click();
    await decision.getByRole("button", { name: "Guardar" }).click();
    const question = decision.getByRole("group", { name: "¿Descartar este ítem?" });
    await question.getByRole("button", { name: "Cancelar" }).click();
    await expect(question).toHaveCount(0);
    await expect(row(page, title)).toBeVisible();

    await decision.getByRole("button", { name: "Guardar" }).click();
    await question.getByRole("button", { name: "Descartar" }).click();
    await expect(row(page, title)).toHaveCount(0);
  });

  test("409: reprocesar un ítem ya procesado en otra pestaña muestra el aviso", async ({
    page,
    context,
  }) => {
    const title = `Revisar contrato ${String(Date.now())}`;
    await signIn(page);
    await capture(page, title);
    await row(page, title).click();

    // Otra pestaña de la misma sesión procesa el ítem. Esta pestaña sigue mostrándolo en el panel.
    const other = await context.newPage();
    await other.goto("/");
    await expect(other.getByRole("heading", { name: "Inbox" })).toBeVisible();
    await row(other, title).click();
    await decisionOf(other).getByRole("button", { name: "Hecho ahora" }).click();
    await decisionOf(other).getByRole("button", { name: "Guardar" }).click();
    await expect(row(other, title)).toHaveCount(0);

    const decision = decisionOf(page);
    await decision.getByRole("button", { name: "Hecho ahora" }).click();
    await decision.getByRole("button", { name: "Guardar" }).click();
    await expect(decision.getByRole("alert")).toHaveText("Este ítem ya se procesó.");
    await other.close();
  });

  test.describe("en móvil", () => {
    test.use({ viewport: { width: 390, height: 844 } });

    test("el signo más queda centrado en el botón de captura", async ({ page }) => {
      await signIn(page);
      const button = page.getByRole("button", { name: "Capturar", exact: true });
      const box = await button.boundingBox();
      const plus = await button.locator("svg path").boundingBox();
      if (!box || !plus) throw new Error("No se ve el botón de captura o su ícono");
      expect(plus.x + plus.width / 2).toBeCloseTo(box.x + box.width / 2, 1);
      expect(plus.y + plus.height / 2).toBeCloseTo(box.y + box.height / 2, 1);
      await button.click();
      await expect(page.getByPlaceholder("¿Qué tenés en la cabeza?")).toBeFocused();
    });

    test("procesar reemplaza la lista y permite volver sin perder el ítem", async ({ page }) => {
      const title = `Revisar agenda ${String(Date.now())}`;
      await signIn(page);
      await capture(page, title);
      const item = row(page, title);
      await item.click();
      const decision = decisionOf(page);
      await expect(decision).toContainText(title);
      await expect(item).toBeHidden();
      await expect(page.getByRole("form", { name: "Capturar" })).toBeVisible();
      await decision.getByRole("button", { name: "Próxima acción" }).click();
      const context = decision.getByLabel("Contexto");
      await context.selectOption({ label: "Compu" });
      await context.click();
      await expect(
        context.getByRole("option", { name: "Roca" }).locator(".context-badge"),
      ).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(context.locator("button .context-badge")).toHaveText("Compu");
      await page.keyboard.press("Escape");
      await expect(item).toBeFocused();

      await item.press("Enter");
      await expect(decision.getByRole("button", { name: "Guardar decisión" })).toBeDisabled();
      await decision.getByRole("button", { name: "Volver a la lista" }).click();
      await expect(item).toBeFocused();
      await item.click();
      await decision.getByRole("button", { name: "Hecho ahora" }).click();
      await decision.getByRole("button", { name: "Guardar decisión" }).click();
      await expect(page.getByRole("heading", { name: "Inbox" })).toBeFocused();
      await expect(item).toHaveCount(0);
    });
  });
});
