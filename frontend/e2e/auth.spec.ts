import { request, test, expect, type BrowserContext, type Page } from "@playwright/test";

// Credenciales solo por variables de entorno: nunca en el repo.
const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
const hasCredentials = email !== "" && password !== "";
// En CI no se saltea: sin credenciales el flujo de sesión tiene que fallar.
if (!hasCredentials && process.env.CI) {
  throw new Error("Faltan E2E_EMAIL o E2E_PASSWORD: en CI el E2E de sesión no se saltea.");
}

async function signIn(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  const login = page.waitForResponse((response) => response.url().endsWith("/api/v1/auth/login"));
  const me = page.waitForResponse((response) => response.url().endsWith("/api/v1/me"));
  await page.getByRole("button", { name: "Entrar" }).click();
  const loginHeaders = (await login).headers();
  // Quién entró sale de /me, la misma respuesta que lee la home: no se fija en el test.
  const profile = (await (await me).json()) as { email: string; display_name: string };
  expect(profile.email.toLowerCase()).toBe(email.toLowerCase());
  await expect(page.getByText(`Hola, ${profile.display_name}.`)).toBeVisible();
  return { loginHeaders, displayName: profile.display_name };
}

async function refreshCookie(context: BrowserContext) {
  const cookie = (await context.cookies()).find((item) => item.name === "kaizen_refresh");
  if (!cookie) throw new Error("No hay cookie kaizen_refresh");
  return cookie;
}

// Nombre del módulo en Vite dev y en el build de producción.
const planningModule =
  /\/(?:src\/features\/planning\/PlanningPage\.tsx|assets\/PlanningPage-[^/]+\.js)(?:\?.*)?$/;

test.describe("sesión privada", () => {
  test.skip(!hasCredentials, "Faltan E2E_EMAIL o E2E_PASSWORD: se saltean los flujos de sesión.");

  test("un acceso fallido devuelve el foco y permite reintentar con teclado", async ({ page }) => {
    await page.goto("/login");
    const username = page.getByLabel("Email");
    const secret = page.getByLabel("Contraseña", { exact: true });
    await username.fill("inexistente@example.test");
    await secret.fill("incorrecta");
    await secret.press("Enter");
    await expect(page.getByRole("alert")).toContainText("No pudimos entrar");
    await expect(username).toBeFocused();
    await username.fill(email);
    await page.keyboard.press("Tab");
    await expect(secret).toBeFocused();
    await secret.fill(password);
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL("/");
  });

  test("Planificación requiere sesión y conserva el destino al ingresar", async ({ page }) => {
    const requested: string[] = [];
    page.on("request", (request) => {
      if (planningModule.test(request.url())) requested.push(request.url());
    });
    await page.goto("/planificacion");
    await expect(page).toHaveURL("/login");
    await expect(page.getByLabel("Email")).toBeVisible();
    expect(requested).toHaveLength(0);
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Contraseña").fill(password);
    await page.getByRole("button", { name: "Entrar" }).click();
    await expect(page).toHaveURL("/planificacion");
    await expect(page.getByRole("heading", { name: "Planificación" })).toBeFocused();
    expect(requested.length).toBeGreaterThan(0);
    await expect(page.getByRole("link", { name: "Planificación" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    await expect(page.getByRole("link", { name: "Revisión semanal" })).toHaveCount(1);
    await page.getByRole("link", { name: /^Inbox/ }).click();
    await page.getByRole("link", { name: "Planificación" }).press("Enter");
    await expect(page.getByRole("heading", { name: "Planificación" })).toBeFocused();
    await expect(page.getByRole("heading", { level: 2 })).toHaveText([
      "Visión anual",
      "Áreas",
      "Objetivos",
      "Revisión mensual",
    ]);
  });

  test("si el módulo de una ruta falla, el menú queda visible y se puede recargar", async ({
    page,
  }) => {
    await signIn(page);
    await page.route(planningModule, (route) => route.abort());
    await page.getByRole("link", { name: "Planificación" }).click();
    const error = page.getByRole("alert").filter({
      hasText: "No pudimos cargar esta pantalla. Recargá la página para volver a intentar.",
    });
    await expect(error).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Principal" })).toBeVisible();
    await page.unroute(planningModule);

    await error.getByRole("button", { name: "Recargar la página" }).click();
    await expect(page).toHaveURL("/planificacion");
    await expect(page.getByRole("heading", { name: "Planificación" })).toBeVisible();
    await expect(error).toHaveCount(0);
  });

  test("Visión anual desde Planificación conserva la navegación mobile", async ({ page }) => {
    await signIn(page);
    await page.setViewportSize({ width: 412, height: 900 });
    await page.goto("/planificacion");
    await page.getByRole("link", { name: "Visión anual" }).click();
    await expect(page).toHaveURL("/planificacion/vision-anual");
    await expect(page.getByRole("heading", { name: "Visión anual" })).toBeFocused();
    await expect(page.getByRole("button", { name: "Más" })).toHaveAttribute(
      "aria-current",
      "location",
    );
    await expect(page.getByRole("button", { name: /^(Guardar|Editar) visión$/ })).toBeVisible();
    await page.getByRole("link", { name: "Planificación" }).click();
    await expect(page).toHaveURL("/planificacion");
  });

  test("Planificación desde Más conserva la captura y permite volver con Atrás", async ({
    page,
  }) => {
    await signIn(page);
    await page.setViewportSize({ width: 412, height: 900 });
    const more = page.getByRole("button", { name: "Más" });
    const capture = page.getByRole("button", { name: "Capturar", exact: true });
    await expect(capture).toBeVisible();
    // Al achicar la ventana, el CSS móvil aplica antes que React cambie a la barra móvil: medir antes lee la de escritorio. Más solo existe en la móvil.
    await expect(more).toBeVisible();
    const position = await capture.boundingBox();
    await more.press("Enter");
    await expect(page.getByRole("heading", { name: "Más" })).toBeFocused();
    await page.keyboard.press("Tab");
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Planificación" })).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("heading", { name: "Planificación" })).toBeFocused();
    await expect(more).toHaveAttribute("aria-expanded", "false");
    await expect(more).toHaveAttribute("aria-current", "location");
    expect(await capture.boundingBox()).toEqual(position);
    await capture.press("Enter");
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(capture).toBeFocused();
    await page.goBack();
    await expect(page.getByRole("heading", { name: "Inbox", exact: true })).toBeVisible();
    await expect(more).not.toHaveAttribute("aria-current", "location");
  });

  test("con sesión, volver desde el 404 lleva al Inbox", async ({ page }) => {
    await signIn(page);
    await page.goto("/ruta-inexistente");
    await expect(page.getByRole("contentinfo")).toBeVisible();
    await page.getByRole("link", { name: "Volver al inicio" }).click();
    await expect(page).toHaveURL("/");
    await expect(page.getByRole("heading", { name: "Inbox", exact: true })).toBeVisible();
    await expect(page.getByRole("contentinfo")).toHaveCount(0);
    // Va en este test y no en uno propio: cada login de más cuenta para el límite de la API.
    await page.getByRole("link", { name: "Guía Kaizen" }).click();
    await expect(page).toHaveURL("/guia");
    await expect(page.getByRole("heading", { level: 1, name: "Guía Kaizen Gaucho" })).toBeFocused();
  });

  test("login, recarga con refresh silencioso y logout", async ({ page, context }) => {
    const { loginHeaders, displayName } = await signIn(page);
    expect(loginHeaders["cache-control"]).toContain("no-store");
    expect(await refreshCookie(context)).toMatchObject({
      httpOnly: true,
      secure: true,
      sameSite: "Strict",
      path: "/api/v1/auth",
    });

    const refresh = page.waitForResponse((response) =>
      response.url().endsWith("/api/v1/auth/refresh"),
    );
    await page.reload();
    expect((await refresh).headers()["cache-control"]).toContain("no-store");
    await expect(page.getByText(`Hola, ${displayName}.`)).toBeVisible();

    // Respuesta perdida: el servidor rotó, pero el navegador se queda con la cookie anterior (ADR-0026).
    const lost = await refreshCookie(context);
    await page.reload();
    await expect(page.getByText(`Hola, ${displayName}.`)).toBeVisible();
    await context.addCookies([lost]);
    await page.reload();
    await expect(page.getByText(`Hola, ${displayName}.`)).toBeVisible();

    await page.getByRole("button", { name: "Cerrar sesión" }).click();
    await expect(page).toHaveURL(/\/login$/);

    await page.reload();
    await expect(page).toHaveURL(/\/login$/);
    await expect(page.getByLabel("Email")).toBeVisible();
  });

  test("Sistema sigue al dispositivo y la elección manual sobrevive a la recarga en móvil", async ({
    page,
  }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await signIn(page);
    const body = page.locator("body");
    const background = () =>
      page.evaluate<string>("getComputedStyle(document.body).backgroundColor");
    const light = await background();
    await page.emulateMedia({ colorScheme: "dark" });
    await expect.poll(background).not.toBe(light);
    const dark = await background();
    await page.getByRole("link", { name: "Configuración" }).click();
    const header = page.locator("header");
    await page.getByText("Claro", { exact: true }).click();
    await expect(header.getByRole("radio", { name: "Claro" })).toBeChecked();
    await expect(body).toHaveCSS("background-color", light);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.reload();
    await expect(header.getByRole("radio", { name: "Claro" })).toBeChecked();
    await expect(body).toHaveCSS("background-color", light);
    await header.getByRole("radio", { name: "Sistema" }).check();
    await expect(body).toHaveCSS("background-color", dark);
    await page.getByRole("button", { name: "Más" }).click();
    await page.getByRole("link", { name: "Proyectos" }).click();
    await expect(page).toHaveURL(/\/proyectos$/);
    await expect(page.getByRole("button", { name: "Más" })).toHaveAttribute(
      "aria-expanded",
      "false",
    );
  });

  test("reusar un refresh rotado revoca la familia", async ({ page, context }) => {
    test.setTimeout(45_000);
    // Login por API: el contexto recibe la cookie sin pasar por la pantalla. El login por UI ya lo cubre el test anterior.
    const login = await page.request.post("/api/v1/auth/login", {
      headers: { "Content-Type": "application/json" },
      data: { email, password },
    });
    expect(login.status()).toBe(200);
    const origin = new URL(login.url()).origin;
    const oldCookie = (await refreshCookie(context)).value;

    // La propia pestaña rota la cookie: el valor viejo queda revocado.
    const rotated = await page.request.post("/api/v1/auth/refresh", {
      headers: { "Content-Type": "application/json" },
      data: {},
    });
    expect(rotated.status()).toBe(200);
    expect(rotated.headers()["cache-control"]).toContain("no-store");
    const currentCookie = (await refreshCookie(context)).value;
    expect(currentCookie).not.toBe(oldCookie);

    // El reuso cuenta recién pasada la ventana de gracia de 10 s (ADR-0026).
    await page.waitForTimeout(11_000);

    // Un contexto nuevo (otro cliente) reenvía la cookie vieja, y después la vigente.
    const attacker = await request.newContext({ baseURL: origin });
    try {
      const replay = await attacker.post("/api/v1/auth/refresh", {
        headers: { Cookie: `kaizen_refresh=${oldCookie}`, "Content-Type": "application/json" },
        data: {},
      });
      expect(replay.status()).toBe(401);

      const current = await attacker.post("/api/v1/auth/refresh", {
        headers: { Cookie: `kaizen_refresh=${currentCookie}`, "Content-Type": "application/json" },
        data: {},
      });
      expect(current.status()).toBe(401);
    } finally {
      await attacker.dispose();
    }

    // La familia está revocada: al arrancar, la app no logra renovar y manda al login.
    await page.goto("/");
    await expect(page).toHaveURL(/\/login$/);
  });
});
