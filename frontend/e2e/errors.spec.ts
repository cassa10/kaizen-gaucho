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
    await expect(dialog).toContainText("El servidor no respondió");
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
      await new Promise((resolve) => setTimeout(resolve, 8000));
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

    // El aviso sale a los 5 s y el servidor responde a los 8 s: la espera del expect cubre toda esa ventana.
    await expect(
      form.getByText("Está tardando más de lo normal. Seguimos intentando."),
    ).toBeVisible({ timeout: 7000 });
    await expect(form.getByText("Preferencias guardadas.", { exact: true })).toBeVisible();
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
    await expect(page.getByRole("button", { name: "Reintentar" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Volver al inicio" })).toBeVisible();
    const nav = page.getByRole("navigation", { name: "Principal" });
    await expect(nav).toBeVisible();

    await nav.getByRole("link", { name: "Hoy" }).click();
    await expect(page).toHaveURL(/\/hoy$/);
    await expect(page.getByRole("heading", { name: "Hoy", level: 1 })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Algo no salió bien" })).toBeHidden();
  });

  test("sin conexión avisa en amarillo y el aviso se va al volver la red", async ({
    context,
    page,
  }) => {
    await signIn(page);
    const notice = page.getByText("Sin conexión con el servidor.");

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
    await expect(dialog).toContainText("No pudimos conectarnos con el servidor");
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
