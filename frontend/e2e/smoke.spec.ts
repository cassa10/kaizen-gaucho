import { expect, test } from "@playwright/test";

test("sin sesión, la home pide el login y el login muestra el nombre y la versión de la API", async ({
  page,
}) => {
  const health = page.waitForResponse((response) => response.url().endsWith("/api/v1/health"));
  await page.goto("/");

  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByRole("heading", { name: "Kaizen Gaucho" })).toBeVisible();
  // La versión sale de la misma respuesta que lee la app: no se fija en el test.
  const { version } = (await (await health).json()) as { version: string };
  expect(version).toMatch(/\S/);
  await expect(page.getByText(`Versión de la API: ${version}`, { exact: true })).toBeVisible();
});
