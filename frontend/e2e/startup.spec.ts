/// <reference lib="dom" />
import { expect, test, type Locator, type Page } from "@playwright/test";

/** La máscara tiene que decodificar: un data URI roto no se nota en el CSS, solo al cargar la imagen. */
async function expectLogoDecodes(mark: Locator) {
  const width = await mark.evaluate(async (el) => {
    const css = getComputedStyle(el).maskImage;
    const img = new Image();
    img.src = /url\("(.*)"\)/.exec(css)?.[1] ?? "";
    await img.decode();
    return img.naturalWidth;
  });
  expect(width).toBeGreaterThan(0);
}

/** Retiene el módulo de entrada hasta release(): mientras, se ve la carga inicial del index.html. */
async function holdEntry(page: Page) {
  // El módulo tiene una URL distinta con Vite dev y con el build de producción.
  const entry = /\/(?:src\/main\.tsx|assets\/index-[^/]+\.js)(?:\?.*)?$/;
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(entry, async (route) => {
    await held;
    await route.continue();
  });
  return { entry, release };
}

test("muestra la carga inicial mientras espera el JS y la reemplaza por el login", async ({
  page,
}) => {
  const { entry, release } = await holdEntry(page);

  // Con tema oscuro: el fondo de la carga sale del token y no del blanco por defecto del navegador.
  await page.emulateMedia({ colorScheme: "dark" });

  const loading = page.getByRole("status").filter({ hasText: "Cargando Kaizen Gaucho…" });
  const bootMark = page.locator(".boot .brand-mark");
  const email = page.getByLabel("Email");
  try {
    await Promise.all([page.waitForRequest(entry), page.goto("/login", { waitUntil: "commit" })]);
    await expect(loading).toBeVisible();
    // Solo para lectores de pantalla: el texto no se ve (visually-hidden de tokens.css).
    await expect(loading).toHaveCSS("clip-path", "inset(50%)");
    await expect(bootMark).toBeVisible();
    expect((await bootMark.boundingBox())?.width ?? 0).toBeGreaterThan(0);
    await expect(bootMark).not.toHaveCSS("mask-image", "none");
    await expectLogoDecodes(bootMark);
    // Es --color-bg en tema oscuro (#081e19).
    await expect(page.locator("body")).toHaveCSS("background-color", "rgb(8, 30, 25)");
    await expect(email).toHaveCount(0);
  } finally {
    release();
  }

  await expect(email).toBeVisible();
  await expect(loading).toHaveCount(0);
  const loginMark = page.locator(".login-header .brand-mark");
  await expect(loginMark).toBeVisible();
  expect((await loginMark.boundingBox())?.width ?? 0).toBeGreaterThan(0);
  await expect(loginMark).not.toHaveCSS("mask-image", "none");
  await expectLogoDecodes(loginMark);
});

// El tema elegido a mano gana al del sistema desde el primer pintado: lo aplica theme-boot.js, no el módulo.
for (const { saved, system, background } of [
  { saved: "dark", system: "light", background: "rgb(8, 30, 25)" },
  { saved: "light", system: "dark", background: "rgb(250, 247, 242)" },
] as const) {
  test(`con el tema guardado ${saved} y el sistema en ${system}, la carga usa el guardado`, async ({
    page,
  }) => {
    await page.addInitScript((theme) => {
      localStorage.setItem("kaizen.theme", theme);
    }, saved);
    await page.emulateMedia({ colorScheme: system });
    const { entry, release } = await holdEntry(page);
    try {
      await Promise.all([page.waitForRequest(entry), page.goto("/login", { waitUntil: "commit" })]);
      await expect(page.locator("html")).toHaveAttribute("data-theme", saved);
      // Es --color-bg del tema guardado.
      await expect(page.locator("body")).toHaveCSS("background-color", background);
    } finally {
      release();
    }
  });
}

test("con el almacenamiento bloqueado, la carga no tira errores y sigue el tema del sistema", async ({
  page,
}) => {
  const errors: Error[] = [];
  page.on("pageerror", (error) => errors.push(error));
  await page.addInitScript(() => {
    Storage.prototype.getItem = () => {
      throw new Error("almacenamiento bloqueado");
    };
  });
  await page.emulateMedia({ colorScheme: "dark" });
  const { entry, release } = await holdEntry(page);
  try {
    await Promise.all([page.waitForRequest(entry), page.goto("/login", { waitUntil: "commit" })]);
    await expect(page.locator("body")).toHaveCSS("background-color", "rgb(8, 30, 25)");
    await expect(page.locator("html")).not.toHaveAttribute("data-theme");
    expect(errors).toEqual([]);
  } finally {
    release();
  }
});

// Credenciales solo por variables de entorno: nunca en el repo.
const loginEmail = process.env.E2E_EMAIL ?? "";
const loginPassword = process.env.E2E_PASSWORD ?? "";

test("con sesión, la marca de la barra lateral se ve y su máscara decodifica", async ({ page }) => {
  test.skip(!process.env.CI && (!loginEmail || !loginPassword), "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(loginEmail);
  await page.getByLabel("Contraseña").fill(loginPassword);
  await page.getByRole("button", { name: "Entrar" }).click();
  await expect(page.getByRole("heading", { name: "Inbox" })).toBeVisible();

  // En escritorio (el viewport por defecto de Desktop Chrome) la barra lateral trae la marca.
  const sidebarBrand = page.locator(".app-sidebar .app-brand");
  const sidebarMark = sidebarBrand.locator(".brand-mark");
  await expect(sidebarMark).toBeVisible();
  expect((await sidebarMark.boundingBox())?.width ?? 0).toBeGreaterThan(0);
  await expect(sidebarMark).not.toHaveCSS("mask-image", "none");
  await expectLogoDecodes(sidebarMark);
  await expect(sidebarBrand).toHaveCSS("display", "flex");
});
