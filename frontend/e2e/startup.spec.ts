/// <reference lib="dom" />
import { expect, test, type Locator } from "@playwright/test";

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

test("muestra la carga inicial mientras espera el JS y la reemplaza por el login", async ({
  page,
}) => {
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
