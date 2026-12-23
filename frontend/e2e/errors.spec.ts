import { expect, test, type Page, type Route } from "@playwright/test";

test.describe.configure({ mode: "default" });

const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";

const problem = (status: number, code: string) => ({
  status,
  contentType: "application/problem+json",
  body: JSON.stringify({ type: "about:blank", title: "Problem", status, code }),
});

async function signIn(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await expect(page).toHaveURL("/");
}

const errorView = (page: Page) => page.getByRole("alert").filter({ hasText: "Algo no salió bien" });

// Los PUT nunca llegan al servidor (fallan los primeros `failures` y el resto "guarda"): estos tests no tocan la cuenta compartida.
async function failSaves(page: Page, failures: number) {
  let saves = 0;
  await page.route("**/api/v1/settings", async (route: Route) => {
    if (route.request().method() !== "PUT") return route.fallback();
    saves += 1;
    if (saves <= failures) return route.fulfill(problem(500, "internal-error"));
    return route.fulfill({ json: route.request().postDataJSON() as unknown });
  });
  return () => saves;
}

test("el 429 del login se muestra como aviso amarillo", async ({ page }) => {
  await page.route("**/api/v1/auth/login", (route) =>
    route.fulfill({ ...problem(429, "rate-limited"), headers: { "Retry-After": "900" } }),
  );
  await page.goto("/login");
  await page.getByLabel("Email").fill("alguien@example.test");
  await page.getByLabel("Contraseña", { exact: true }).fill("no-importa");
  await page.getByRole("button", { name: "Entrar" }).click();

  const warning = page.getByRole("alert").filter({ hasText: "varios intentos" });
  await expect(warning).toBeVisible();
  await expect(warning).toHaveClass(/notice/);
});

test("un 5xx al entrar abre el diálogo de error y Reintentar repite el envío", async ({ page }) => {
  // Nunca llega al servidor: el primero falla con 5xx y el segundo con 429, para ver el pase del diálogo al aviso amarillo.
  let attempts = 0;
  await page.route("**/api/v1/auth/login", (route) => {
    attempts += 1;
    return route.fulfill(
      attempts === 1 ? problem(500, "internal-error") : problem(429, "rate-limited"),
    );
  });
  await page.goto("/login");
  await page.getByLabel("Email").fill("alguien@example.test");
  await page.getByLabel("Contraseña", { exact: true }).fill("no-importa");
  await page.getByRole("button", { name: "Entrar" }).click();

  const dialog = page.getByRole("alertdialog", { name: "No pudimos entrar" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("Algo falló al procesar el pedido");
  await dialog.getByRole("button", { name: "Reintentar" }).click();

  await expect(dialog).toBeHidden();
  expect(attempts).toBe(2);
  const warning = page.getByRole("alert").filter({ hasText: "varios intentos" });
  await expect(warning).toBeVisible();
  await expect(warning).toHaveClass(/notice/);
});

test("sin servidor al arrancar, /login muestra el formulario con el aviso y Reintentar recupera", async ({
  page,
}) => {
  // El refresh del arranque falla con 503 y nunca llega al servidor: no gasta el límite de login.
  const refresh = "**/api/v1/auth/refresh";
  await page.route(refresh, (route) => route.fulfill(problem(503, "service-unavailable")));
  await page.goto("/login");

  const notice = page.getByRole("alert").filter({ hasText: "No pudimos conectar con el servidor" });
  await expect(notice).toBeVisible();
  await expect(notice).toHaveClass(/notice/);
  await page.getByLabel("Email").fill("alguien@example.test");

  await page.unroute(refresh);
  await notice.getByRole("button", { name: "Reintentar" }).click();

  // Sin cookie de refresh el servidor responde 401: el aviso se va, sigue el formulario y lo escrito se conserva.
  await expect(notice).toBeHidden();
  await expect(page.getByLabel("Email")).toHaveValue("alguien@example.test");
  await expect(page).toHaveURL(/\/login$/);
});

test.describe("con sesión", () => {
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");

  test("un 5xx al guardar abre el diálogo de error, Cerrar lo deja y Reintentar guarda", async ({
    page,
  }) => {
    await signIn(page);
    await page.goto("/configuracion");
    const saves = await failSaves(page, 2);
    const form = page.getByRole("region", { name: "Preferencias" });
    const history = form.getByLabel("Semanas de historial");
    const save = form.getByRole("button", { name: "Guardar", exact: true });
    const dialog = page.getByRole("alertdialog", { name: "No pudimos guardar los cambios" });
    const typed = (await history.inputValue()) === "9" ? "8" : "9";
    await history.fill(typed);

    await save.click();
    await expect(dialog).toBeVisible();
    await expect(dialog).toContainText("Algo falló al procesar el pedido");
    await expect(dialog.getByRole("button", { name: "Reintentar" })).toBeFocused();
    // Es modal: lo de atrás queda inerte hasta cerrarlo.
    await expect(page.locator("dialog:modal")).toHaveCount(1);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(save).toBeFocused();
    await expect(history).toHaveValue(typed);
    await expect(form.getByText("Preferencias guardadas.")).toBeHidden();

    await save.click();
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: "Reintentar" }).click();
    await expect(dialog).toBeHidden();
    await expect(form.getByText("Preferencias guardadas.", { exact: true })).toBeVisible();
    expect(saves()).toBe(3);
  });

  test("una acción lenta bloquea solo su formulario, muestra el anillo y avisa que está tardando", async ({
    page,
  }) => {
    await signIn(page);
    await page.goto("/configuracion");
    await page.route("**/api/v1/settings", async (route) => {
      if (route.request().method() !== "PUT") return route.fallback();
      await new Promise((resolve) => setTimeout(resolve, 4500));
      return route.fulfill({ json: route.request().postDataJSON() as unknown });
    });
    const form = page.getByRole("region", { name: "Preferencias" });
    const save = form.getByRole("button", { name: "Guardar", exact: true });

    await save.click();
    const saving = form.getByRole("button", { name: "Guardando…" });
    await expect(saving).toBeDisabled();
    await expect(saving).toHaveAttribute("aria-busy", "true");
    // Solo el formulario queda bloqueado: no hay forma de mandar dos veces y el resto de la app sigue a mano.
    await expect(form.getByLabel("Semanas de historial")).toBeDisabled();
    await expect(page.locator("dialog:modal")).toHaveCount(0);

    // El anillo espera su umbral para no parpadear, y solo gira si el usuario no pidió menos movimiento.
    const ring = saving.locator(".spinner");
    await expect(ring).toBeVisible();
    const animation = () =>
      page.evaluate<string>("getComputedStyle(document.querySelector('.spinner')).animationName");
    expect(await animation()).toBe("spinner-turn");
    await page.emulateMedia({ reducedMotion: "reduce" });
    expect(await animation()).toBe("none");

    // El aviso sale a los 3 s y el servidor responde a los 4,5 s: la espera del expect cubre toda esa ventana.
    await expect(
      form.getByText("Está tardando más de lo normal. Seguimos intentando."),
    ).toBeVisible({ timeout: 7000 });
    await expect(form.getByText("Preferencias guardadas.", { exact: true })).toBeVisible({
      timeout: 7000,
    });
    await expect(form.getByText("Está tardando más de lo normal")).toBeHidden();
  });

  test("si la vista se rompe, muestra Algo no salió bien dentro del marco y se sigue navegando", async ({
    page,
  }) => {
    // Sin items, la lista del Inbox se rompe al renderizar; el marco de la app solo usa count.
    await page.route("**/api/v1/inbox-items", (route) =>
      route.request().method() === "GET" ? route.fulfill({ json: { count: 1 } }) : route.fallback(),
    );
    await signIn(page);

    await expect(page.getByRole("heading", { name: "Algo no salió bien" })).toBeVisible();
    await expect(errorView(page).getByRole("button", { name: "Reintentar" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Volver al inicio" })).toBeVisible();
    const nav = page.getByRole("navigation", { name: "Principal" });
    await expect(nav).toBeVisible();

    await nav.getByRole("link", { name: "Hoy" }).click();
    await expect(page).toHaveURL(/\/hoy$/);
    await expect(page.getByRole("heading", { name: "Hoy", level: 1 })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Algo no salió bien" })).toBeHidden();
  });

  test("Reintentar de la vista rota descarta la caché envenenada y vuelve a pedir los datos", async ({
    page,
  }) => {
    const poisoned = "**/api/v1/inbox-items";
    await page.route(poisoned, (route) =>
      route.request().method() === "GET" ? route.fulfill({ json: { count: 1 } }) : route.fallback(),
    );
    await signIn(page);
    await expect(page.getByRole("heading", { name: "Algo no salió bien" })).toBeVisible();

    // El servidor vuelve a responder bien: sin descartar la caché, Reintentar re-renderizaría con la lista rota y fallaría igual.
    await page.unroute(poisoned);
    await errorView(page).getByRole("button", { name: "Reintentar" }).click();

    await expect(page.getByRole("heading", { name: "Algo no salió bien" })).toBeHidden();
    await expect(page.getByRole("heading", { name: "Inbox", level: 1 })).toBeVisible();
    await expect(page.getByRole("form", { name: "Capturar" })).toBeVisible();
  });

  test("una carga que falla con 5xx abre Algo no salió bien y Reintentar la recupera", async ({
    page,
  }) => {
    await signIn(page);
    const projects = /\/api\/v1\/projects(\?.*)?$/;
    await page.route(projects, (route) =>
      route.request().method() === "GET"
        ? route.fulfill(problem(500, "internal-error"))
        : route.fallback(),
    );

    await page.getByRole("link", { name: "Proyectos" }).click();

    // Un 5xx se reintenta dos veces, con 1 s y 2 s de espera (unos 3 s), antes de rendirse: nunca queda una pantalla en blanco.
    await expect(page.getByRole("heading", { name: "Algo no salió bien" })).toBeVisible({
      timeout: 10_000,
    });
    await expect(page.getByRole("navigation", { name: "Principal" })).toBeVisible();

    await page.unroute(projects);
    await errorView(page).getByRole("button", { name: "Reintentar" }).click();

    await expect(page.getByRole("heading", { name: "Algo no salió bien" })).toBeHidden();
    await expect(page.getByRole("button", { name: "Activos" })).toBeVisible();
  });

  test("si coinciden el aviso de conexión y el error de carga, solo se puede reintentar la pantalla", async ({
    page,
  }) => {
    await signIn(page);
    const nav = page.getByRole("navigation", { name: "Principal" });
    const inboxLink = nav.getByRole("link", { name: /^Inbox \d+$/ });
    await expect(inboxLink).toBeVisible();
    await nav.getByRole("link", { name: "Hoy" }).click();
    await expect(page.getByRole("heading", { name: "Hoy", level: 1 })).toBeVisible();

    // Al vencer la vigencia, volver al Inbox lo vuelve a pedir sin perder el conteo del marco.
    await page.clock.setFixedTime(Date.now() + 30_000);
    // La lista (en el Inbox) y el contador del menú (en el resto de las pantallas).
    const inbox = /\/api\/v1\/inbox-items(\/count)?$/;
    const projects = /\/api\/v1\/projects(\?.*)?$/;
    await page.route(inbox, (route) => route.fulfill(problem(500, "internal-error")));
    await inboxLink.click();

    const notice = page.getByRole("status").filter({ hasText: "No pudimos actualizar los datos" });
    const retry = page.getByRole("button", { name: "Reintentar", exact: true });
    await expect(notice.getByRole("button", { name: "Reintentar" })).toBeVisible({
      timeout: 10_000,
    });

    await page.route(projects, (route) => route.fulfill(problem(500, "internal-error")));
    await nav.getByRole("link", { name: "Proyectos" }).click();
    await expect(errorView(page)).toBeVisible({ timeout: 10_000 });
    await expect(notice).toBeVisible();
    await expect(retry).toHaveCount(1);

    await page.setViewportSize({ width: 390, height: 844 });
    await expect(notice).toBeVisible();
    await expect(retry).toHaveCount(1);
    await expect(errorView(page).getByRole("button", { name: "Reintentar" })).toBeVisible();

    await page.unroute(inbox);
    await page.unroute(projects);
    await retry.click();
    await expect(page).toHaveURL("/proyectos");
    await expect(page.getByRole("button", { name: "Activos" })).toBeVisible();
    await expect(notice).toBeHidden();
  });

  test("al cargar una lista se ve el esqueleto, sin anillo, y después el contenido", async ({
    page,
  }) => {
    await signIn(page);
    await page.route(/\/api\/v1\/projects(\?.*)?$/, async (route) => {
      if (route.request().method() !== "GET") return route.fallback();
      await new Promise((resolve) => setTimeout(resolve, 1500));
      return route.fallback();
    });

    await page.getByRole("link", { name: "Proyectos" }).click();

    await expect(page.getByText("Cargando tus proyectos…")).toBeAttached();
    await expect(page.locator(".skeleton-list")).toBeVisible();
    await expect(page.locator(".spinner")).toHaveCount(0);
    await expect(page.locator(".skeleton-list")).toBeHidden({ timeout: 10_000 });
    await expect(page.getByRole("button", { name: "Activos" })).toBeVisible();
  });

  test("una captura confirmada que no responde vence y se recupera sin duplicar", async ({
    page,
  }) => {
    await signIn(page);
    const title = `Demora ${String(Date.now())}`;
    const ids: string[] = [];
    const keys: (string | undefined)[] = [];
    await page.route("**/api/v1/inbox-items", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      keys.push(route.request().headers()["idempotency-key"]);
      const response = await route.fetch();
      expect(response.status()).toBe(201);
      ids.push(((await response.json()) as { id: string }).id);
      // La base confirmó el alta, pero el navegador nunca recibe el primer 201.
      if (ids.length === 1) return;
      await route.fulfill({ response });
    });
    const form = page.getByRole("form", { name: "Capturar" });
    const input = form.getByPlaceholder("¿Qué tenés en la cabeza?");
    await input.fill(title);
    await form.getByRole("button", { name: "Guardar" }).click();
    await expect(input).toBeDisabled();
    const dialog = page.getByRole("alertdialog");
    await expect(dialog).toContainText("No pudimos confirmar", { timeout: 11_000 });
    expect(keys).toHaveLength(1);
    await expect(input).toHaveValue(title);
    await dialog.getByRole("button", { name: "Reintentar" }).click();
    await expect(dialog).toBeHidden();
    await expect(input).toBeEnabled();
    await expect(input).toHaveValue("");
    await expect(page.getByRole("button", { name: new RegExp(title) })).toHaveCount(1);
    expect(keys[0]).toBeTruthy();
    expect(keys).toEqual([keys[0], keys[0]]);
    expect(ids).toEqual([ids[0], ids[0]]);
  });

  test("un 5xx al capturar abre el diálogo, Reintentar muestra Reintentando… y deja el ítem capturado", async ({
    page,
  }) => {
    await signIn(page);
    let posts = 0;
    // Los POST nunca llegan al servidor: el primero falla, el segundo tarda y "guarda"; la cuenta compartida no cambia.
    await page.route("**/api/v1/inbox-items", async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      posts += 1;
      if (posts === 1) return route.fulfill(problem(500, "internal-error"));
      await new Promise((resolve) => setTimeout(resolve, 1500));
      return route.fulfill({
        status: 201,
        json: {
          id: "11111111-1111-4111-8111-111111111111",
          title: "Captura de prueba",
          created_at: new Date().toISOString(),
        },
      });
    });
    const form = page.getByRole("form", { name: "Capturar" });
    const input = form.getByPlaceholder("¿Qué tenés en la cabeza?");
    await input.fill("Captura de prueba");

    await form.getByRole("button", { name: "Guardar" }).click();

    const dialog = page.getByRole("alertdialog", { name: "No pudimos agregar al Inbox" });
    await expect(dialog).toBeVisible();
    await expect(dialog).toContainText("Algo falló al procesar el pedido");
    await expect(input).toHaveValue("Captura de prueba");
    const close = dialog.getByRole("button", { name: "Cerrar" });
    const position = await close.boundingBox();

    await dialog.getByRole("button", { name: "Reintentar" }).click();
    // Mientras reintenta, el diálogo sigue abierto y bloqueado: no hay un segundo toque ni un cierre accidental.
    const retrying = dialog.getByRole("button", { name: "Reintentando…" });
    await expect(retrying).toBeVisible();
    await expect(retrying).toBeDisabled();
    await expect(dialog.getByRole("status")).toHaveText("Reintentando…");
    await expect(close).toBeDisabled();
    await expect(retrying.locator(".spinner")).toBeVisible();
    await expect(page.locator(".spinner:visible")).toHaveCount(1);
    expect(await close.boundingBox()).toEqual(position);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeVisible();

    await expect(dialog).toBeHidden({ timeout: 10_000 });
    await expect(input).toHaveValue("");
    expect(posts).toBe(2);
  });

  test("sin conexión avisa en amarillo y el aviso se va al volver la red", async ({
    context,
    page,
  }) => {
    await signIn(page);
    const notice = page.getByText("Sin conexión a internet.");

    await expect(page.getByRole("heading", { name: "Inbox", level: 1 })).toBeVisible();
    await context.setOffline(true);
    await expect(notice).toBeVisible();
    await expect(
      page.getByRole("status").locator(".notice", { hasText: "Sin conexión" }),
    ).toBeVisible();

    await context.setOffline(false);
    await expect(notice).toBeHidden();
  });

  test("guardar sin conexión abre el diálogo de error y no deja el formulario bloqueado", async ({
    context,
    page,
  }) => {
    await signIn(page);
    await page.goto("/configuracion");
    const form = page.getByRole("region", { name: "Preferencias" });
    const save = form.getByRole("button", { name: "Guardar", exact: true });
    await expect(save).toBeEnabled();

    await context.setOffline(true);
    await save.click();

    // TanStack pausa por defecto las mutaciones sin red: acá el pedido corre, falla y el diálogo lo cuenta.
    const dialog = page.getByRole("alertdialog", { name: "No pudimos guardar los cambios" });
    await expect(dialog).toContainText("No pudimos conectarnos.");
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(save).toBeEnabled();
    await context.setOffline(false);
  });

  test("si la sesión vence, el login lo avisa en vez de redirigir en silencio", async ({
    page,
  }) => {
    await signIn(page);
    // Ni el pedido ni la renovación pasan: es lo que ve el cliente cuando la sesión ya no vale.
    await page.route("**/api/v1/auth/refresh", (route) =>
      route.fulfill(problem(401, "invalid-token")),
    );
    await page.route(/\/api\/v1\/projects(\?.*)?$/, (route) =>
      route.fulfill(problem(401, "invalid-token")),
    );

    await page.getByRole("link", { name: "Proyectos" }).click();

    await expect(page).toHaveURL(/\/login$/);
    const notice = page.getByRole("status").filter({ hasText: "Tu sesión venció" });
    await expect(notice).toBeVisible();
    await expect(notice).toHaveClass(/notice/);
  });
});
